package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// EntryInput is what the owner or an agent gives to log or correct a history entry.
type EntryInput struct {
	Date string // YYYY-MM-DD; empty means today
	Type string // a key in the interaction type list; empty means the list's default
	Text string // what happened
}

const entryColumns = `contact_id, id, happened_on, type_key, body, logged_at, from_contact, coalesce(removed_at, 0)`

func scanEntry(row interface{ Scan(...any) error }) (Interaction, error) {
	var it Interaction
	err := row.Scan(&it.ContactID, &it.ID, &it.Date, &it.Type, &it.Text, &it.At, &it.From, &it.RemovedAt)
	return it, err
}

// interaction reads one history entry, removed or not.
func (w *writer) interaction(contactID, id string) (Interaction, error) {
	it, err := scanEntry(w.tx.QueryRowContext(w.ctx, `SELECT `+entryColumns+` FROM interaction WHERE contact_id = ? AND id = ?`, contactID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return it, fmt.Errorf("%w: this person has no history entry %q", ErrNotFound, id)
	}
	return it, err
}

// sameEntry reports whether two entries say the same thing.
func sameEntry(a, b Interaction) bool {
	return a.Date == b.Date && a.Type == b.Type && a.Text == b.Text && a.At == b.At
}

// entry checks what was given and fills the gaps. held is the kind an entry being corrected already
// has: it may keep that kind even after the owner has switched the kind off.
func (w *writer) entry(in EntryInput, held string) (EntryInput, error) {
	in.Text = pagerules.Trim(in.Text)
	if in.Text == "" {
		return in, fmt.Errorf("%w: say what happened", ErrInvalid)
	}
	if in.Date == "" {
		in.Date = w.s.today()
	}
	if !validDate(in.Date) {
		return in, fmt.Errorf("%w: the date must be written as YYYY-MM-DD", ErrInvalid)
	}
	if in.Type == "" {
		in.Type = w.m.Default(meta.VocabType)
	}
	if o, ok := w.m.Option(meta.VocabType, in.Type); !ok || (!o.Active && in.Type != held) {
		return in, fmt.Errorf("%w: %q is not a kind of interaction", ErrInvalid, in.Type)
	}
	return in, nil
}

// addImpliedChannels switches on the channel each live history entry implies: a call means you have
// talked by call. Like the page, it only ever adds channels. It returns the channels before and
// after, or two nils when nothing changed.
func (w *writer) addImpliedChannels(contactID string) (before, after *[]string, err error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT DISTINCT type_key FROM interaction WHERE contact_id = ? AND removed_at IS NULL ORDER BY type_key`, contactID)
	if err != nil {
		return nil, nil, err
	}
	var kinds []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		kinds = append(kinds, k)
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	mine, err := w.mine(contactID)
	if err != nil {
		return nil, nil, err
	}
	had := list(mine.Fields[fieldChannels])
	now := append([]string(nil), had...)
	for _, k := range kinds {
		o, _ := w.m.Option(meta.VocabType, k)
		if ch := o.Str(meta.KeyChannel); ch != "" && !contains(now, ch) {
			if _, ok := w.m.Option(meta.VocabChannel, ch); ok {
				now = append(now, ch)
			}
		}
	}
	if len(now) == len(had) {
		return nil, nil, nil
	}
	mine.Fields[fieldChannels] = now
	if err := w.putLayer(contactID, layerMine, mine); err != nil {
		return nil, nil, err
	}
	had = append([]string{}, had...)
	return &had, &now, nil
}

func (w *writer) entryTaken(contactID string) func(string) (bool, error) {
	return func(id string) (bool, error) {
		var n int
		err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM interaction WHERE contact_id = ? AND id = ?`, contactID, id).Scan(&n)
		return n > 0, err
	}
}

func (w *writer) insertEntry(it Interaction) error {
	var removed any
	if it.RemovedAt != 0 {
		removed = it.RemovedAt
	}
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO interaction (contact_id, id, happened_on, type_key, body, logged_at, from_contact, removed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		it.ContactID, it.ID, it.Date, it.Type, it.Text, it.At, it.From, removed)
	w.touched[it.ContactID] = true
	return err
}

// logEntry adds a history entry and writes the journal row.
func (w *writer) logEntry(contactID string, in EntryInput) (Interaction, int64, error) {
	var it Interaction
	if err := w.reachable(contactID); err != nil {
		return it, 0, err
	}
	in, err := w.entry(in, "")
	if err != nil {
		return it, 0, err
	}
	id, err := w.freshID("l", w.entryTaken(contactID))
	if err != nil {
		return it, 0, err
	}
	it = Interaction{ContactID: contactID, ID: id, Date: in.Date, Type: in.Type, Text: in.Text, At: w.now}
	if err := w.insertEntry(it); err != nil {
		return it, 0, err
	}
	before, after, err := w.addImpliedChannels(contactID)
	if err != nil {
		return it, 0, err
	}
	changeID, err := w.journal(contactID, actHistoryAdd, changeDetail{After: rawJSON(it), ChannelsBefore: before, ChannelsAfter: after})
	return it, changeID, err
}

// LogInteraction adds an entry to a person's relationship history.
func (s *Service) LogInteraction(ctx context.Context, actor Actor, contactID string, in EntryInput) (Interaction, int64, error) {
	var it Interaction
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		var err error
		it, changeID, err = w.logEntry(contactID, in)
		return err
	})
	return it, changeID, err
}

// UpdateInteraction corrects a history entry.
func (s *Service) UpdateInteraction(ctx context.Context, actor Actor, contactID, id string, in EntryInput) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		var err error
		changeID, err = w.updateEntry(contactID, id, in)
		return err
	})
	return changeID, err
}

func (w *writer) updateEntry(contactID, id string, in EntryInput) (int64, error) {
	if err := w.reachable(contactID); err != nil {
		return 0, err
	}
	old, err := w.interaction(contactID, id)
	if err != nil {
		return 0, err
	}
	if old.RemovedAt != 0 {
		return 0, fmt.Errorf("%w: this history entry was removed", ErrNotFound)
	}
	in, err = w.entry(in, old.Type)
	if err != nil {
		return 0, err
	}
	next := old
	next.Date, next.Type, next.Text, next.At = in.Date, in.Type, in.Text, w.now
	if _, err := w.tx.ExecContext(w.ctx, `UPDATE interaction SET happened_on = ?, type_key = ?, body = ?, logged_at = ? WHERE contact_id = ? AND id = ?`,
		next.Date, next.Type, next.Text, next.At, contactID, id); err != nil {
		return 0, err
	}
	w.touched[contactID] = true
	before, after, err := w.addImpliedChannels(contactID)
	if err != nil {
		return 0, err
	}
	return w.journal(contactID, actHistoryUpdate, changeDetail{Before: rawJSON(old), After: rawJSON(next), ChannelsBefore: before, ChannelsAfter: after})
}

// EntryPatch is a correction to part of a history entry. A nil part keeps what the entry has.
type EntryPatch struct {
	Date, Type, Text *string
}

// PatchInteraction corrects the parts of a history entry that are given and keeps the rest.
func (s *Service) PatchInteraction(ctx context.Context, actor Actor, contactID, id string, patch EntryPatch) (int64, error) {
	if patch.Date == nil && patch.Type == nil && patch.Text == nil {
		return 0, fmt.Errorf("%w: say what to correct: the date, the kind or the text", ErrInvalid)
	}
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.reachable(contactID); err != nil {
			return err
		}
		old, err := w.interaction(contactID, id)
		if err != nil {
			return err
		}
		in := EntryInput{Date: old.Date, Type: old.Type, Text: old.Text}
		if patch.Date != nil {
			in.Date = *patch.Date
		}
		if patch.Type != nil {
			in.Type = *patch.Type
		}
		if patch.Text != nil {
			in.Text = *patch.Text
		}
		if in.Date == old.Date && in.Type == old.Type && pagerules.Trim(in.Text) == old.Text && old.RemovedAt == 0 {
			return nil
		}
		changeID, err = w.updateEntry(contactID, id, in)
		return err
	})
	return changeID, err
}

// RemoveInteraction takes a history entry out of the list. The row is kept, marked as removed, so
// the removal can be undone.
func (s *Service) RemoveInteraction(ctx context.Context, actor Actor, contactID, id string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.reachable(contactID); err != nil {
			return err
		}
		old, err := w.interaction(contactID, id)
		if err != nil {
			return err
		}
		if old.RemovedAt != 0 {
			return nil
		}
		if _, err := w.tx.ExecContext(ctx, `UPDATE interaction SET removed_at = ? WHERE contact_id = ? AND id = ?`, w.now, contactID, id); err != nil {
			return err
		}
		w.touched[contactID] = true
		changeID, err = w.journal(contactID, actHistoryRemove, changeDetail{Before: rawJSON(old)})
		return err
	})
	return changeID, err
}

// MarkInviteSent is the page's "I sent it" button: it sets the status to the one that means
// "invited" and logs an entry saying so. rolly sends nothing itself; this records that the owner did.
func (s *Service) MarkInviteSent(ctx context.Context, actor Actor, contactID string) (Interaction, error) {
	var it Interaction
	err := s.write(ctx, actor, func(w *writer) error {
		status, kind := "", ""
		for _, o := range w.m.Vocab(meta.VocabStatus).Options {
			if o.Active && o.Flag(meta.FlagInvited) {
				status = o.Key
				break
			}
		}
		for _, o := range w.m.Vocab(meta.VocabType).Options {
			if o.Active && o.Flag(meta.FlagInviteLog) {
				kind = o.Key
				break
			}
		}
		if status == "" || kind == "" {
			return fmt.Errorf("%w: the lists have no status that means \"invited\", or no kind of interaction to log it as. Set them in the admin screens", ErrInvalid)
		}
		if _, err := w.contact(contactID); err != nil {
			return err
		}
		mine, err := w.mine(contactID)
		if err != nil {
			return err
		}
		if before := mine.Fields[meta.FieldStatus]; before != status {
			mine.Fields[meta.FieldStatus] = status
			if err := w.putLayer(contactID, layerMine, mine); err != nil {
				return err
			}
			if _, err := w.journal(contactID, actMineSet, changeDetail{Field: meta.FieldStatus, Before: rawJSON(before), After: rawJSON(status)}); err != nil {
				return err
			}
		}
		text := "Invited to the newsletter"
		if name := w.m.Setting(meta.SettingNewsletterName); name != "" {
			text = "Invited to the " + name + " newsletter"
		}
		it, _, err = w.logEntry(contactID, EntryInput{Type: kind, Text: text})
		return err
	})
	return it, err
}

// History returns a person's live history entries, newest first: by date, then by when each was
// logged.
func (s *Service) History(ctx context.Context, contactID string) ([]Interaction, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT `+entryColumns+` FROM interaction WHERE contact_id = ? AND removed_at IS NULL ORDER BY happened_on DESC, logged_at DESC`, contactID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Interaction{}
	for rows.Next() {
		it, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
