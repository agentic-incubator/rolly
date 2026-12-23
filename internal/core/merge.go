package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// Merging keeps one record as the main one and folds the other into it. Nothing is deleted.
//
// Two things happen. The details (emails, links, sources and so on) are combined when the picture is
// worked out, and never stored, so they need no undoing (see fold in resolve.go). The owner's marks
// are different: history entries, the note, channels, closeness, status and photo are copied onto the
// main record here, and a receipt says exactly what was added so that an unmerge can take the same
// things out again.

// resolved reads a person's cached picture inside the transaction.
func (w *writer) resolved(id string) (*Contact, error) {
	var raw string
	err := w.tx.QueryRowContext(w.ctx, `SELECT data FROM contact_resolved WHERE contact_id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	var c Contact
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Merge folds the secondary record into the primary one and returns the receipt.
func (s *Service) Merge(ctx context.Context, actor Actor, primaryID, secondaryID string) (MergeReceipt, int64, error) {
	var rec MergeReceipt
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) (err error) {
		rec, changeID, err = w.merge(primaryID, secondaryID)
		return err
	})
	return rec, changeID, err
}

// MergeMost is how many records may be folded into one at a time.
const MergeMost = 20

// MergeMany folds several records into one, in the order given: all of them, or none. Each has its
// own receipt, so each can be unmerged on its own.
func (s *Service) MergeMany(ctx context.Context, actor Actor, primaryID string, others []string) (changes []int64, err error) {
	if len(others) == 0 || len(others) >= MergeMost {
		return nil, fmt.Errorf("%w: pick from 2 to %d people to merge", ErrInvalid, MergeMost)
	}
	err = s.write(ctx, actor, func(w *writer) error {
		for _, other := range others {
			_, change, err := w.merge(primaryID, other)
			if err != nil {
				return err
			}
			changes = append(changes, change)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changes, nil
}

func (w *writer) merge(primaryID, secondaryID string) (rec MergeReceipt, changeID int64, err error) {
	if err := w.ownerOnly("merge two people"); err != nil {
		return rec, 0, err
	}
	if primaryID == secondaryID {
		return rec, 0, fmt.Errorf("%w: a person cannot be merged into themselves", ErrInvalid)
	}
	prim, err := w.resolved(primaryID)
	if err != nil {
		return rec, 0, err
	}
	sec, err := w.resolved(secondaryID)
	if err != nil {
		return rec, 0, err
	}
	if prim.MergedInto != "" || sec.MergedInto != "" {
		return rec, 0, fmt.Errorf("%w: one of these people is already merged into someone else. Unmerge them first", ErrInvalid)
	}
	pm, err := w.mine(primaryID)
	if err != nil {
		return rec, 0, err
	}
	sm, err := w.mine(secondaryID)
	if err != nil {
		return rec, 0, err
	}
	rec = MergeReceipt{ID: secondaryID, Name: sec.Name(), At: w.now, AddedLogIDs: []string{}, ChannelsAdded: []string{},
		CloseBefore: str(pm.Fields[meta.FieldCloseness]), StatusBefore: str(pm.Fields[meta.FieldStatus])}

	// History: copy the entries the main record does not have, keeping their ids.
	taken := w.entryTaken(primaryID)
	rows, err := w.tx.QueryContext(w.ctx, `SELECT `+entryColumns+` FROM interaction WHERE contact_id = ? AND removed_at IS NULL ORDER BY logged_at, id`, secondaryID)
	if err != nil {
		return rec, 0, err
	}
	var entries []Interaction
	for rows.Next() {
		it, err := scanEntry(rows)
		if err != nil {
			_ = rows.Close()
			return rec, 0, err
		}
		entries = append(entries, it)
	}
	if err := rows.Close(); err != nil {
		return rec, 0, err
	}
	for _, it := range entries {
		used, err := taken(it.ID)
		if err != nil {
			return rec, 0, err
		}
		if used {
			continue
		}
		it.ContactID, it.From = primaryID, secondaryID
		if err := w.insertEntry(it); err != nil {
			return rec, 0, err
		}
		rec.AddedLogIDs = append(rec.AddedLogIDs, it.ID)
	}

	if note := str(sm.Fields[meta.FieldNote]); note != "" {
		have := str(pm.Fields[meta.FieldNote])
		if have != "" {
			rec.NoteAdded = "\n\n"
		}
		rec.NoteAdded += "[From " + sec.Name() + "] " + note
		pm.Fields[meta.FieldNote] = have + rec.NoteAdded
	}

	channels := append([]string(nil), list(pm.Fields[meta.FieldChannels])...)
	for _, ch := range list(sm.Fields[meta.FieldChannels]) {
		if !contains(channels, ch) {
			channels = append(channels, ch)
			rec.ChannelsAdded = append(rec.ChannelsAdded, ch)
		}
	}
	if len(channels) > 0 {
		pm.Fields[meta.FieldChannels] = channels
	}

	// The closer rating wins. A rating that is not in the list counts as "not rated".
	rank := func(key string) int { r, _ := w.m.Rank(meta.VocabCloseness, key); return r }
	if sc := str(sm.Fields[meta.FieldCloseness]); rank(sc) > rank(rec.CloseBefore) {
		pm.Fields[meta.FieldCloseness] = sc
		rec.CloseAfter = sc
	}
	// A status that was set beats one that was never set.
	unset := func(key string) bool { return key == "" || key == w.m.Default(meta.VocabStatus) }
	if ss := str(sm.Fields[meta.FieldStatus]); unset(rec.StatusBefore) && !unset(ss) {
		pm.Fields[meta.FieldStatus] = ss
		rec.StatusAfter = ss
	}
	// The photo comes across only when the main record has no photo of any kind.
	if prim.Photo == nil {
		ph, err := w.photoRow(photoMine, secondaryID)
		if err != nil {
			return rec, 0, err
		}
		if ph != nil {
			if err := w.putPhoto(photoMine, primaryID, *ph); err != nil {
				return rec, 0, err
			}
			rec.PhotoAdded = true
		}
	}

	if err := w.putLayer(primaryID, layerMine, pm); err != nil {
		return rec, 0, err
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return rec, 0, err
	}
	if _, err := w.tx.ExecContext(w.ctx, `INSERT INTO merge (primary_id, secondary_id, merged_at, receipt) VALUES (?, ?, ?, ?)`, primaryID, secondaryID, w.now, string(raw)); err != nil {
		return rec, 0, err
	}
	if _, err := w.tx.ExecContext(w.ctx, `UPDATE contact SET merged_into = ? WHERE id = ?`, primaryID, secondaryID); err != nil {
		return rec, 0, err
	}
	w.touched[secondaryID] = true
	changeID, err = w.journal(primaryID, actMerge, changeDetail{Other: secondaryID, Receipt: &rec})
	return rec, changeID, err
}

// Unmerge brings a merged-away record back and takes out what the merge added to the main record.
func (s *Service) Unmerge(ctx context.Context, actor Actor, primaryID, secondaryID string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("unmerge two people"); err != nil {
			return err
		}
		rec, err := w.unmerge(primaryID, secondaryID)
		if err != nil {
			return err
		}
		changeID, err = w.journal(primaryID, actUnmerge, changeDetail{Other: secondaryID, Receipt: &rec})
		return err
	})
	return changeID, err
}

// unmerge follows the page's rule: a value is put back only if it is still what the merge set it to.
// If the owner has changed it since, their newer value stays.
func (w *writer) unmerge(primaryID, secondaryID string) (MergeReceipt, error) {
	var rec MergeReceipt
	var raw string
	err := w.tx.QueryRowContext(w.ctx, `SELECT receipt FROM merge WHERE primary_id = ? AND secondary_id = ?`, primaryID, secondaryID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		// Imported data can say "merged into" with no receipt on the main record. There is then
		// nothing to take out of the main record; the other one is simply set free.
		sec, err := w.contact(secondaryID)
		if err != nil {
			return rec, err
		}
		if sec.mergedInto != primaryID {
			return rec, fmt.Errorf("%w: %q is not merged into %q", ErrNotFound, secondaryID, primaryID)
		}
		if _, err := w.tx.ExecContext(w.ctx, `UPDATE contact SET merged_into = NULL WHERE id = ?`, secondaryID); err != nil {
			return rec, err
		}
		w.touched[primaryID], w.touched[secondaryID] = true, true
		return MergeReceipt{ID: secondaryID, AddedLogIDs: []string{}, ChannelsAdded: []string{}}, nil
	}
	if err != nil {
		return rec, err
	}
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return rec, err
	}
	pm, err := w.mine(primaryID)
	if err != nil {
		return rec, err
	}
	for _, id := range rec.AddedLogIDs {
		if _, err := w.tx.ExecContext(w.ctx, `DELETE FROM interaction WHERE contact_id = ? AND id = ?`, primaryID, id); err != nil {
			return rec, err
		}
	}
	if note := str(pm.Fields[meta.FieldNote]); rec.NoteAdded != "" && strings.HasSuffix(note, rec.NoteAdded) {
		setOrClear(pm.Fields, meta.FieldNote, strings.TrimSuffix(note, rec.NoteAdded))
	}
	if len(rec.ChannelsAdded) > 0 {
		var keep []string
		for _, ch := range list(pm.Fields[meta.FieldChannels]) {
			if !contains(rec.ChannelsAdded, ch) {
				keep = append(keep, ch)
			}
		}
		if len(keep) == 0 {
			delete(pm.Fields, meta.FieldChannels)
		} else {
			pm.Fields[meta.FieldChannels] = keep
		}
	}
	if rec.CloseAfter != "" && str(pm.Fields[meta.FieldCloseness]) == rec.CloseAfter {
		setOrClear(pm.Fields, meta.FieldCloseness, rec.CloseBefore)
	}
	if rec.StatusAfter != "" && str(pm.Fields[meta.FieldStatus]) == rec.StatusAfter {
		setOrClear(pm.Fields, meta.FieldStatus, rec.StatusBefore)
	}
	if rec.PhotoAdded {
		if err := w.dropPhoto(photoMine, primaryID); err != nil {
			return rec, err
		}
	}
	if len(pm.Fields) == 0 {
		err = w.dropLayer(primaryID, layerMine)
	} else {
		err = w.putLayer(primaryID, layerMine, pm)
	}
	if err != nil {
		return rec, err
	}
	if _, err := w.tx.ExecContext(w.ctx, `DELETE FROM merge WHERE primary_id = ? AND secondary_id = ?`, primaryID, secondaryID); err != nil {
		return rec, err
	}
	if _, err := w.tx.ExecContext(w.ctx, `UPDATE contact SET merged_into = NULL WHERE id = ?`, secondaryID); err != nil {
		return rec, err
	}
	w.touched[secondaryID] = true
	return rec, nil
}

func setOrClear(fields map[string]any, key, value string) {
	if value == "" {
		delete(fields, key)
	} else {
		fields[key] = value
	}
}
