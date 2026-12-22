package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// The layers a record can sit in, and the kinds of source.
const (
	layerSource  = "source"
	layerEdit    = "edit"
	layerMine    = "mine"
	kindPage     = "page"     // the rolodex page's own contact list
	kindLinkedIn = "linkedin" // a LinkedIn connections file
)

// recordData is what one record says. In a source record the fields are what the import read. In the
// edit record a field that is present replaces the imported value whole, and a field set to null
// clears it. In the mine record the fields are the owner's marks.
type recordData struct {
	Fields      map[string]any    `json:"fields,omitempty"`
	Memberships *[]Membership     `json:"memberships,omitempty"` // nil means "says nothing about sources"
	IsNew       bool              `json:"is_new,omitempty"`      // edit layer: the owner added this person
	Raw         map[string]string `json:"raw,omitempty"`         // LinkedIn: the row as it was read
	NoFill      []string          `json:"no_fill,omitempty"`     // edit: boxes the owner emptied, so Hunter leaves them
	Waiting     map[string]any    `json:"waiting,omitempty"`     // Hunter: answers the owner has not accepted
	Lookup      *Lookup           `json:"lookup,omitempty"`      // Hunter: the receipt
}

type record struct {
	id        int64
	contactID string
	layer     string
	kind      string
	key       string
	data      recordData
}

// loadRecords reads the records of the given contacts, oldest first. A nil list means everyone.
func loadRecords(ctx context.Context, tx *sql.Tx, ids []string) (map[string][]record, error) {
	query := `SELECT id, contact_id, layer, source_kind, source_key, data FROM record`
	var args []any
	var only map[string]bool
	switch {
	case ids == nil:
	case len(ids) <= 500:
		in, a := inClause(ids)
		query, args = query+` WHERE contact_id IN `+in, a
	default: // too many for one statement: read everything and keep what was asked for
		only = map[string]bool{}
		for _, id := range ids {
			only[id] = true
		}
	}
	rows, err := tx.QueryContext(ctx, query+` ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]record{}
	for rows.Next() {
		var r record
		var data string
		if err := rows.Scan(&r.id, &r.contactID, &r.layer, &r.kind, &r.key, &data); err != nil {
			return nil, err
		}
		if only != nil && !only[r.contactID] {
			continue
		}
		if err := json.Unmarshal([]byte(data), &r.data); err != nil {
			return nil, fmt.Errorf("record %d of contact %s is not valid JSON: %w", r.id, r.contactID, err)
		}
		out[r.contactID] = append(out[r.contactID], r)
	}
	return out, rows.Err()
}

// layer reads a contact's edit or mine record. It returns nil when there is none.
func (w *writer) layer(contactID, layer string) (*recordData, error) {
	var data string
	err := w.tx.QueryRowContext(w.ctx, `SELECT data FROM record WHERE contact_id = ? AND layer = ? AND source_kind = '' AND source_key = ''`, contactID, layer).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d recordData
	if err := json.Unmarshal([]byte(data), &d); err != nil {
		return nil, fmt.Errorf("the %s record of contact %s is not valid JSON: %w", layer, contactID, err)
	}
	return &d, nil
}

// mine reads a contact's mine record, or an empty one. The fields map is never nil.
func (w *writer) mine(contactID string) (*recordData, error) {
	d, err := w.layer(contactID, layerMine)
	if err != nil {
		return nil, err
	}
	if d == nil {
		d = &recordData{}
	}
	if d.Fields == nil {
		d.Fields = map[string]any{}
	}
	return d, nil
}

// putLayer stores a contact's edit or mine record, replacing the one that was there.
func (w *writer) putLayer(contactID, layer string, d *recordData) error {
	return w.putLayerAt(contactID, layer, d, w.now)
}

func (w *writer) putLayerAt(contactID, layer string, d *recordData, at int64) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	_, err = w.tx.ExecContext(w.ctx, `INSERT INTO record (contact_id, layer, data, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (contact_id, layer, source_kind, source_key) DO UPDATE SET data = excluded.data, updated_at = excluded.updated_at`,
		contactID, layer, string(raw), at)
	w.touched[contactID] = true
	return err
}

// dropLayer removes a contact's edit or mine record.
func (w *writer) dropLayer(contactID, layer string) error {
	_, err := w.tx.ExecContext(w.ctx, `DELETE FROM record WHERE contact_id = ? AND layer = ? AND source_kind = '' AND source_key = ''`, contactID, layer)
	w.touched[contactID] = true
	return err
}

// putSource stores what one import said about one person. A source record is found again by its kind
// and key, so importing the same file twice updates the record instead of adding a second one. It
// stays with the contact it was first given to.
func (w *writer) putSource(contactID, kind, key string, d *recordData) (isNew bool, err error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return false, err
	}
	var id int64
	var owner string
	err = w.tx.QueryRowContext(w.ctx, `SELECT id, contact_id FROM record WHERE layer = 'source' AND source_kind = ? AND source_key = ?`, kind, key).Scan(&id, &owner)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = w.tx.ExecContext(w.ctx, `INSERT INTO record (contact_id, layer, source_kind, source_key, data, updated_at) VALUES (?, 'source', ?, ?, ?, ?)`,
			contactID, kind, key, string(raw), w.now)
		w.touched[contactID] = true
		return true, err
	case err != nil:
		return false, err
	}
	_, err = w.tx.ExecContext(w.ctx, `UPDATE record SET data = ?, updated_at = ? WHERE id = ?`, string(raw), w.now, id)
	w.touched[owner] = true
	return false, err
}
