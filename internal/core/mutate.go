package core

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

const fieldChannels = meta.FieldChannels

var reDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func validDate(s string) bool {
	if !reDate.MatchString(s) {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

// normalize checks a value against a field's type and returns it in the form rolly stores: texts
// trimmed, emails in lower case, choices as keys from the field's list. An empty text comes back as
// nil, which means "clear this field".
func normalize(m *meta.Meta, fd meta.Field, value, held any) (any, error) {
	// A choice the owner has switched off is no longer offered, but a person who already has it keeps
	// it: otherwise ticking one more channel would fail because of an old one.
	stillHeld := func(key string) bool { return str(held) == key || contains(list(held), key) }
	usable := func(key string) bool {
		o, found := m.Option(fd.VocabKey, key)
		return found && (o.Active || stillHeld(key))
	}
	bad := func(want string) (any, error) {
		return nil, fmt.Errorf("%w: the field %q takes %s", ErrInvalid, fd.Key, want)
	}
	if value == nil {
		return nil, nil
	}
	switch fd.Type {
	case meta.TypeText, meta.TypeLongText:
		s, ok := value.(string)
		if !ok {
			return bad("text")
		}
		if fd.Type == meta.TypeText {
			s = pagerules.Trim(s)
		}
		if s == "" {
			return nil, nil
		}
		return s, nil
	case meta.TypeDate:
		s, ok := value.(string)
		if !ok {
			return bad("a date")
		}
		if s == "" {
			return nil, nil
		}
		if !validDate(s) {
			return bad("a date written as YYYY-MM-DD")
		}
		return s, nil
	case meta.TypeBool:
		b, ok := value.(bool)
		if !ok {
			return bad("true or false")
		}
		return b, nil
	case meta.TypeNumber:
		switch n := value.(type) {
		case float64:
			return n, nil
		case int:
			return float64(n), nil
		}
		return bad("a number")
	case meta.TypeChoice:
		s, ok := value.(string)
		if !ok {
			return bad("one choice")
		}
		if s == "" {
			return nil, nil
		}
		if !usable(s) {
			return nil, fmt.Errorf("%w: %q is not a choice in the %s list", ErrInvalid, s, fd.VocabKey)
		}
		return s, nil
	case meta.TypeMultiChoice:
		items, ok := asList(value)
		if !ok {
			return bad("a list of choices")
		}
		items = uniq(items)
		for _, s := range items {
			if !usable(s) {
				return nil, fmt.Errorf("%w: %q is not a choice in the %s list", ErrInvalid, s, fd.VocabKey)
			}
		}
		return items, nil
	case meta.TypeList, meta.TypeEmails, meta.TypeLinks:
		items, ok := asList(value)
		if !ok {
			return bad("a list")
		}
		out := make([]string, 0, len(items))
		for _, s := range items {
			s = pagerules.Trim(s)
			if fd.Type == meta.TypeEmails {
				s = pagerules.Lower(s)
			}
			if s != "" {
				out = append(out, s)
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: the field %q has an unknown type %q", ErrInvalid, fd.Key, fd.Type)
}

// asList accepts a list of texts in either of the forms Go code and JSON hand in.
func asList(v any) ([]string, bool) {
	switch t := v.(type) {
	case []string:
		return t, true
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s, ok := x.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// field looks a field up and checks that this actor may write it.
func (w *writer) field(key, layer string) (meta.Field, error) {
	fd, ok := w.m.Field(key)
	if !ok || !fd.Active {
		return fd, fmt.Errorf("%w: there is no field %q", ErrInvalid, key)
	}
	if fd.Layer != layer {
		return fd, fmt.Errorf("%w: the field %q cannot be set this way", ErrInvalid, key)
	}
	if w.actor.Kind == KindAgent && fd.AgentAccess != meta.AccessWrite {
		return fd, fmt.Errorf("%w: agents may not change the field %q", ErrNotAllowed, key)
	}
	return fd, nil
}

// SetMine sets one of the owner's marks on a person: closeness, status, channels, the note, or a
// field the owner added. A nil or empty value clears it. It returns the journal row's id, or 0 when
// the value was already that.
func (s *Service) SetMine(ctx context.Context, actor Actor, contactID, field string, value any) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		var err error
		changeID, err = w.setMine(contactID, field, value)
		return err
	})
	return changeID, err
}

func (w *writer) setMine(contactID, field string, value any) (int64, error) {
	if w.actor.Kind == KindAgent && field == meta.FieldNote {
		return 0, fmt.Errorf("%w: an agent may add to the notes, but not replace them", ErrNotAllowed)
	}
	return w.putMine(contactID, field, value)
}

// putMine sets one of the owner's marks and writes the journal row.
func (w *writer) putMine(contactID, field string, value any) (int64, error) {
	if err := w.reachable(contactID); err != nil {
		return 0, err
	}
	fd, err := w.field(field, meta.LayerMine)
	if err != nil {
		return 0, err
	}
	mine, err := w.mine(contactID)
	if err != nil {
		return 0, err
	}
	before := mine.Fields[field]
	v, err := normalize(w.m, fd, value, before)
	if err != nil {
		return 0, err
	}
	if empty(v) && fd.Type != meta.TypeNumber { // a number may be 0
		v = nil
	}
	if sameJSON(before, v) {
		return 0, nil
	}
	if v == nil {
		delete(mine.Fields, field)
	} else {
		mine.Fields[field] = v
	}
	if err := w.putLayer(contactID, layerMine, mine); err != nil {
		return 0, err
	}
	return w.journal(contactID, actMineSet, changeDetail{Field: field, Before: rawJSON(before), After: rawJSON(v)})
}

// SourceEdit is one line of the "sources" box in the edit form: a source and a cohort or detail.
type SourceEdit struct {
	Source string // a key or a label from the source list; a label the list has not seen is added
	Detail string
}

// EditPatch is a correction to a person's details. A field that is present replaces the imported
// value whole; nil clears it. Fields that are left out keep what they had.
type EditPatch struct {
	Fields  map[string]any
	Sources *[]SourceEdit // nil leaves the sources alone
}

// basePicture works out a person from their source records alone: what the imports said, before any
// edit.
func (w *writer) basePicture(contactID string) (*picture, error) {
	row, err := w.contact(contactID)
	if err != nil {
		return nil, err
	}
	recs, err := loadRecords(w.ctx, w.tx, []string{contactID})
	if err != nil {
		return nil, err
	}
	var sources []record
	for _, r := range recs[contactID] {
		if r.layer == layerSource && r.kind != kindHunter {
			sources = append(sources, r)
		}
	}
	return resolveLayers(w.m, row, sources), nil
}

// SaveEdit stores the owner's corrections to a person's details. The imported record underneath is
// not touched, so RestoreOriginal can bring it back.
func (s *Service) SaveEdit(ctx context.Context, actor Actor, contactID string, patch EditPatch) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		var err error
		changeID, err = w.saveEdit(contactID, patch)
		return err
	})
	return changeID, err
}

func (w *writer) saveEdit(contactID string, patch EditPatch) (int64, error) {
	if err := w.reachable(contactID); err != nil {
		return 0, err
	}
	base, err := w.basePicture(contactID)
	if err != nil {
		return 0, err
	}
	cur, err := w.layer(contactID, layerEdit)
	if err != nil {
		return 0, err
	}
	all, err := loadRecords(w.ctx, w.tx, []string{contactID})
	if err != nil {
		return 0, err
	}
	full := resolveLayers(w.m, base.row, all[contactID]) // what the card shows, Hunter included
	next := &recordData{Fields: map[string]any{}}
	if cur != nil {
		next.IsNew, next.Memberships, next.NoFill = cur.IsNew, cur.Memberships, slices.Clone(cur.NoFill)
		for k, v := range cur.Fields {
			next.Fields[k] = v
		}
	}
	for key, value := range patch.Fields {
		fd, err := w.field(key, meta.LayerRecord)
		if err != nil {
			return 0, err
		}
		v, err := normalize(w.m, fd, value, base.fields[key])
		if err != nil {
			return 0, err
		}
		if key == meta.FieldName && empty(v) { // a person always has a name
			v = str(base.fields[meta.FieldName])
			if v == "" {
				v = textUnnamed
			}
		}
		// The edit form sends every box. One still showing what Hunter filled is not an edit:
		// keeping it would leave Hunter's answer behind after the owner removes it.
		if full.filled[key] && sameJSON(v, full.fields[key]) {
			continue
		}
		// Emptying a box that showed something is a choice Hunter must not undo.
		next.NoFill = slices.DeleteFunc(next.NoFill, func(k string) bool { return k == key })
		if empty(v) && !empty(full.fields[key]) {
			next.NoFill = append(next.NoFill, key)
		}
		next.Fields[key] = v
	}
	if patch.Sources != nil {
		if err := w.ownerOnly("change a person's sources"); err != nil {
			return 0, err
		}
		members := make([]Membership, 0, len(*patch.Sources))
		for _, line := range *patch.Sources {
			label := pagerules.Trim(line.Source)
			if label == "" {
				continue
			}
			key, _, err := w.m.EnsureOption(w.ctx, w.tx, meta.VocabSource, label, nil)
			if err != nil {
				return 0, err
			}
			// A source the import already listed keeps where the person was seen there.
			mem := Membership{Source: key, Detail: pagerules.Trim(line.Detail), SeenIn: []string{textAddedByYouLower}}
			for _, prev := range base.members {
				if prev.Source == key {
					mem.SeenIn, mem.Posts, mem.LastSeen = prev.SeenIn, prev.Posts, prev.LastSeen
					break
				}
			}
			members = append(members, mem)
		}
		next.Memberships = &members
	}
	if sameJSON(cur, next) {
		return 0, nil
	}
	if err := w.putLayer(contactID, layerEdit, next); err != nil {
		return 0, err
	}
	return w.journal(contactID, actEditSave, changeDetail{Before: rawJSON(cur), After: rawJSON(next)})
}

// RestoreOriginal throws away the owner's corrections to an imported person and shows the imported
// record again. It does not apply to a person the owner added by hand, who has nothing underneath.
func (s *Service) RestoreOriginal(ctx context.Context, actor Actor, contactID string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("restore a person's original details"); err != nil {
			return err
		}
		if _, err := w.contact(contactID); err != nil {
			return err
		}
		cur, err := w.layer(contactID, layerEdit)
		if err != nil {
			return err
		}
		if cur == nil {
			return fmt.Errorf("%w: this person has no edits to restore", ErrInvalid)
		}
		if cur.IsNew {
			return fmt.Errorf("%w: this person was added by hand, so there is no original to restore", ErrInvalid)
		}
		if err := w.dropLayer(contactID, layerEdit); err != nil {
			return err
		}
		changeID, err = w.journal(contactID, actEditRestore, changeDetail{Before: rawJSON(cur), After: rawJSON(nil)})
		return err
	})
	return changeID, err
}

// AddContact adds a person by hand and returns their id.
func (s *Service) AddContact(ctx context.Context, actor Actor, name string) (id string, changeID int64, err error) {
	err = s.write(ctx, actor, func(w *writer) error {
		id, changeID, err = w.addContact(name)
		return err
	})
	return id, changeID, err
}

func (w *writer) addContact(name string) (id string, changeID int64, err error) {
	if w.actor.Kind == KindImport {
		return "", 0, fmt.Errorf("%w: an import adds people through its own records", ErrInvalid)
	}
	name = pagerules.Trim(name)
	if name == "" {
		name = textNewContact
	}
	id, err = w.freshID("u", w.contactExists)
	if err != nil {
		return "", 0, err
	}
	if err := w.newContact(id, w.actor.Kind); err != nil {
		return "", 0, err
	}
	edit := &recordData{IsNew: true, Fields: map[string]any{meta.FieldName: name, meta.FieldEmails: []string{}}, Memberships: &[]Membership{}}
	if err := w.putLayer(id, layerEdit, edit); err != nil {
		return "", 0, err
	}
	changeID, err = w.journal(id, actContactAdd, changeDetail{After: rawJSON(edit)})
	return id, changeID, err
}

func (w *writer) setHidden(contactID string, hidden bool) error {
	_, err := w.tx.ExecContext(w.ctx, `UPDATE contact SET hidden = ? WHERE id = ?`, hidden, contactID)
	w.touched[contactID] = true
	return err
}

// SetHidden hides a person from the list, or brings them back. Nothing is deleted.
func (s *Service) SetHidden(ctx context.Context, actor Actor, contactID string, hidden bool) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("hide or unhide a person"); err != nil {
			return err
		}
		row, err := w.contact(contactID)
		if err != nil {
			return err
		}
		if row.hidden == hidden {
			return nil
		}
		if err := w.setHidden(contactID, hidden); err != nil {
			return err
		}
		changeID, err = w.journal(contactID, actContactHide, changeDetail{Before: rawJSON(row.hidden), After: rawJSON(hidden)})
		return err
	})
	return changeID, err
}
