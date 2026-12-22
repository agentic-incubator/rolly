package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// The kinds of change the journal records.
const (
	actMineSet       = "mine.set"
	actEditSave      = "edit.save"
	actEditRestore   = "edit.restore"
	actContactAdd    = "contact.add"
	actContactHide   = "contact.hide"
	actHistoryAdd    = "interaction.add"
	actHistoryUpdate = "interaction.update"
	actHistoryRemove = "interaction.remove"
	actMerge         = "merge"
	actUnmerge       = "unmerge"
	actPhotoSet      = "photo.set"
	actPhotoRemove   = "photo.remove"
	actImport        = "import"
	actMetaOption    = "meta.option"
	actMetaSetting   = "meta.setting"
	actUndo          = "undo"
)

// Change is one row of the journal.
type Change struct {
	ID        int64           `json:"id"`
	At        int64           `json:"at"`
	ActorKind string          `json:"actor_kind"`
	ActorName string          `json:"actor_name,omitempty"`
	TokenID   string          `json:"token_id,omitempty"`
	ContactID string          `json:"contact_id,omitempty"`
	Action    string          `json:"action"`
	Detail    json.RawMessage `json:"detail"`
	Undoes    int64           `json:"undoes,omitempty"`
	UndoneBy  int64           `json:"undone_by,omitempty"`
}

// changeDetail is what a journal row keeps about a change: enough to show it and to take it back.
type changeDetail struct {
	Field          string          `json:"field,omitempty"`
	Before         json.RawMessage `json:"before,omitempty"`
	After          json.RawMessage `json:"after,omitempty"`
	ChannelsBefore *[]string       `json:"channels_before,omitempty"`
	ChannelsAfter  *[]string       `json:"channels_after,omitempty"`
	Other          string          `json:"other,omitempty"` // merge: the contact that was folded in
	Receipt        *MergeReceipt   `json:"receipt,omitempty"`
	Undid          string          `json:"undid,omitempty"` // undo: the kind of change that was taken back
	Summary        any             `json:"summary,omitempty"`
}

// rawJSON writes a value as JSON for a journal row.
func rawJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`null`)
	}
	return b
}

// journal writes one row and returns its id.
func (w *writer) journal(contactID, action string, d changeDetail) (int64, error) {
	return w.journalUndo(contactID, action, d, 0)
}

func (w *writer) journalUndo(contactID, action string, d changeDetail, undoes int64) (int64, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return 0, err
	}
	var ref any
	if undoes != 0 {
		ref = undoes
	}
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO change (at, actor_kind, actor_name, token_id, contact_id, action, detail, undoes) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		w.now, w.actor.Kind, w.actor.Name, w.actor.TokenID, contactID, action, string(raw), ref)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const changeColumns = `id, at, actor_kind, actor_name, token_id, contact_id, action, detail, coalesce(undoes, 0), coalesce(undone_by, 0)`

func scanChange(row interface{ Scan(...any) error }) (Change, error) {
	var c Change
	var detail string
	err := row.Scan(&c.ID, &c.At, &c.ActorKind, &c.ActorName, &c.TokenID, &c.ContactID, &c.Action, &detail, &c.Undoes, &c.UndoneBy)
	c.Detail = json.RawMessage(detail)
	return c, err
}

// Changes lists the journal, newest first. contactID narrows it to one person; "" means everyone.
func (s *Service) Changes(ctx context.Context, contactID string, limit int) ([]Change, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	query := `SELECT ` + changeColumns + ` FROM change`
	args := []any{}
	if contactID != "" {
		query += ` WHERE contact_id = ?`
		args = append(args, contactID)
	}
	rows, err := s.db.Reader().QueryContext(ctx, query+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		c, err := scanChange(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LastChangeID returns the id of the newest journal row, or 0. The web app watches it to learn that
// something changed elsewhere.
func (s *Service) LastChangeID(ctx context.Context) (int64, error) {
	var id int64
	err := s.db.Reader().QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM change`).Scan(&id)
	return id, err
}

// Undo takes one change back and returns the id of the journal row that records the undo.
//
// It follows the rule the page used for unmerging: a value is put back only if it is still what the
// change set it to. If something else has changed it since, Undo refuses with ErrConflict and changes
// nothing, so it can never wipe out later work. An agent may undo only its own changes.
func (s *Service) Undo(ctx context.Context, actor Actor, changeID int64) (int64, error) {
	var undoID int64
	err := s.write(ctx, actor, func(w *writer) error {
		c, err := scanChange(w.tx.QueryRowContext(ctx, `SELECT `+changeColumns+` FROM change WHERE id = ?`, changeID))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: there is no change %d", ErrNotFound, changeID)
		}
		if err != nil {
			return err
		}
		if c.UndoneBy != 0 {
			return fmt.Errorf("%w: change %d was already undone", ErrConflict, changeID)
		}
		if actor.Kind == KindAgent && (c.ActorKind != KindAgent || c.TokenID == "" || c.TokenID != actor.TokenID) {
			return fmt.Errorf("%w: an agent may undo only its own changes", ErrNotAllowed)
		}
		var d changeDetail
		if err := json.Unmarshal(c.Detail, &d); err != nil {
			return err
		}
		if err := w.undo(c, d); err != nil {
			return err
		}
		undoID, err = w.journalUndo(c.ContactID, actUndo, changeDetail{Undid: c.Action}, c.ID)
		if err != nil {
			return err
		}
		_, err = w.tx.ExecContext(ctx, `UPDATE change SET undone_by = ? WHERE id = ?`, undoID, c.ID)
		return err
	})
	return undoID, err
}

func changedSince(what string) error {
	return fmt.Errorf("%w: %s is no longer what this change left, so it was not undone", ErrConflict, what)
}

func (w *writer) undo(c Change, d changeDetail) error {
	id := c.ContactID
	switch c.Action {
	case actMineSet:
		mine, err := w.mine(id)
		if err != nil {
			return err
		}
		var before, after any
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		if !sameJSON(mine.Fields[d.Field], after) {
			return changedSince("the " + d.Field + " of this person")
		}
		if before == nil {
			delete(mine.Fields, d.Field)
		} else {
			mine.Fields[d.Field] = before
		}
		return w.putLayer(id, layerMine, mine)

	case actEditSave, actEditRestore:
		cur, err := w.layer(id, layerEdit)
		if err != nil {
			return err
		}
		var before, after *recordData
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		if !sameJSON(cur, after) {
			return changedSince("this person's details")
		}
		if before == nil {
			return w.dropLayer(id, layerEdit)
		}
		return w.putLayer(id, layerEdit, before)

	case actContactAdd:
		return w.undoAdd(id, d)

	case actHunterAdd, actHunterRemove:
		return w.undoHunter(c, d)

	case actContactHide:
		var before, after bool
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		row, err := w.contact(id)
		if err != nil {
			return err
		}
		if row.hidden != after {
			return changedSince("whether this person is hidden")
		}
		return w.setHidden(id, before)

	case actHistoryAdd:
		var it Interaction
		if err := json.Unmarshal(d.After, &it); err != nil {
			return err
		}
		cur, err := w.interaction(id, it.ID)
		if err != nil {
			return err
		}
		if cur.RemovedAt != 0 || !sameEntry(cur, it) {
			return changedSince("this history entry")
		}
		if _, err := w.tx.ExecContext(w.ctx, `UPDATE interaction SET removed_at = ? WHERE contact_id = ? AND id = ?`, w.now, id, it.ID); err != nil {
			return err
		}
		w.touched[id] = true
		return w.undoChannels(id, d)

	case actHistoryUpdate:
		var before, after Interaction
		if err := json.Unmarshal(d.Before, &before); err != nil {
			return err
		}
		if err := json.Unmarshal(d.After, &after); err != nil {
			return err
		}
		cur, err := w.interaction(id, after.ID)
		if err != nil {
			return err
		}
		if cur.RemovedAt != 0 || !sameEntry(cur, after) {
			return changedSince("this history entry")
		}
		if _, err := w.tx.ExecContext(w.ctx, `UPDATE interaction SET happened_on = ?, type_key = ?, body = ?, logged_at = ? WHERE contact_id = ? AND id = ?`,
			before.Date, before.Type, before.Text, before.At, id, before.ID); err != nil {
			return err
		}
		w.touched[id] = true
		return w.undoChannels(id, d)

	case actHistoryRemove:
		var it Interaction
		if err := json.Unmarshal(d.Before, &it); err != nil {
			return err
		}
		cur, err := w.interaction(id, it.ID)
		if err != nil {
			return err
		}
		if cur.RemovedAt == 0 {
			return changedSince("this history entry")
		}
		if _, err := w.tx.ExecContext(w.ctx, `UPDATE interaction SET removed_at = NULL WHERE contact_id = ? AND id = ?`, id, it.ID); err != nil {
			return err
		}
		w.touched[id] = true
		return nil

	case actMerge:
		if err := w.ownerOnly("unmerge two people"); err != nil {
			return err
		}
		_, err := w.unmerge(id, d.Other)
		return err

	case actPhotoSet, actPhotoRemove:
		var before, after *photoRow
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		cur, err := w.photoRow(photoMine, id)
		if err != nil {
			return err
		}
		if !sameJSON(cur, after) {
			return changedSince("this person's photo")
		}
		if before == nil {
			return w.dropPhoto(photoMine, id)
		}
		if _, err := os.Stat(w.s.PhotoPath(PhotoRef{File: before.File})); err != nil {
			return fmt.Errorf("%w: the earlier photo's file is no longer in the photos folder", ErrConflict)
		}
		return w.putPhoto(photoMine, id, *before)

	case actUnmerge:
		return fmt.Errorf("%w: to take back an unmerge, merge the two people again", ErrInvalid)
	case actImport:
		return fmt.Errorf("%w: an import cannot be undone from here. Restore the backup made just before it", ErrInvalid)
	case actMetaOption, actMetaSetting, actMetaList, actMetaField, actMetaView, actMetaFile:
		return fmt.Errorf("%w: a change to a list, a field, a view or a setting is not undone from here. Set it back the way it was in the admin screens", ErrInvalid)
	case actTokenCreate, actTokenRevoke:
		return fmt.Errorf("%w: a token is not undone from here. Revoke it, or make a new one, in the admin screens", ErrInvalid)
	case actUndo:
		return fmt.Errorf("%w: an undo cannot itself be undone. Make the change again", ErrInvalid)
	}
	return fmt.Errorf("%w: a change of kind %q cannot be undone", ErrInvalid, c.Action)
}

// undoChannels puts back the channels a history change switched on, if nothing has touched them since.
func (w *writer) undoChannels(id string, d changeDetail) error {
	if d.ChannelsBefore == nil || d.ChannelsAfter == nil {
		return nil
	}
	mine, err := w.mine(id)
	if err != nil {
		return err
	}
	if !sameJSON(list(mine.Fields[fieldChannels]), *d.ChannelsAfter) {
		return nil // the owner changed the channels since; leave them
	}
	if len(*d.ChannelsBefore) == 0 {
		delete(mine.Fields, fieldChannels)
	} else {
		mine.Fields[fieldChannels] = *d.ChannelsBefore
	}
	return w.putLayer(id, layerMine, mine)
}

// undoAdd removes a person who was added by hand, but only if nothing else has been recorded about
// them since.
func (w *writer) undoAdd(id string, d changeDetail) error {
	row, err := w.contact(id)
	if err != nil {
		return err
	}
	cur, err := w.layer(id, layerEdit)
	if err != nil {
		return err
	}
	var after *recordData
	_ = json.Unmarshal(d.After, &after)
	if !sameJSON(cur, after) || row.hidden || row.mergedInto != "" {
		return changedSince("this person")
	}
	for what, query := range map[string]string{
		"a history entry":    `SELECT count(*) FROM interaction WHERE contact_id = ?1`,
		"a mark or a note":   `SELECT count(*) FROM record WHERE contact_id = ?1 AND layer = 'mine'`,
		"facts from Hunter":  `SELECT count(*) FROM record WHERE contact_id = ?1 AND layer = 'source'`,
		"a merge":            `SELECT count(*) FROM merge WHERE primary_id = ?1 OR secondary_id = ?1`,
		"a photo":            `SELECT count(*) FROM photo WHERE origin = 'mine' AND match_key = ?1`,
		"a merged-in person": `SELECT count(*) FROM contact WHERE merged_into = ?1`,
	} {
		var n int
		if err := w.tx.QueryRowContext(w.ctx, query, id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: this person now has %s, so adding them was not undone. Hide them instead", ErrConflict, what)
		}
	}
	for _, stmt := range []string{
		`DELETE FROM record WHERE contact_id = ?`,
		`DELETE FROM membership WHERE contact_id = ?`,
		`DELETE FROM contact_resolved WHERE contact_id = ?`,
		`DELETE FROM embedding WHERE contact_id = ?`, // their place in the index for meaning-based search
		`DELETE FROM contact WHERE id = ?`,
	} {
		if _, err := w.tx.ExecContext(w.ctx, stmt, id); err != nil {
			return err
		}
	}
	delete(w.touched, id)
	return nil
}
