package core

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// What Hunter.io said about a person is one more layer under the owner's edits (ADR-006, ADR-008).
// It only fills what is empty, it is never a person's base record, and it can always be taken away.

const (
	kindHunter      = "hunter"
	actHunterAdd    = "hunter.add"
	actHunterRemove = "hunter.remove"
)

// hunterFields are the only fields Hunter may say anything about.
var hunterFields = []string{meta.FieldEmails, meta.FieldRole, meta.FieldCompany, meta.FieldLocation, meta.FieldPhones}

// Lookup is the receipt for one answer from Hunter.
type Lookup struct {
	Date  string `json:"date"`
	Kind  string `json:"kind"`            // enrichment or email_finder
	Score int    `json:"score,omitempty"` // Hunter's own, when it gives one
	Email string `json:"email,omitempty"` // found (seen on a public page) or inferred (guessed)
	Name  string `json:"name,omitempty"`  // Hunter's name for them, so the owner can judge the match
}

// Enrichment is one answer from Hunter. Fields are answers counted as sure: they fill empty boxes.
// Waiting are the others: they are shown until the owner accepts them.
type Enrichment struct {
	Fields  map[string]any
	Waiting map[string]any
	Lookup  Lookup
}

// HunterSays is something Hunter said that the person's record does not hold.
type HunterSays struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// ContactHunter is what a person's card shows about Hunter.
type ContactHunter struct {
	Lookup
	Filled []string     `json:"filled"` // the fields that hold something from Hunter
	Says   []HunterSays `json:"says"`
}

// values reads a field as a list, whether it holds one thing or several.
func values(v any) []string {
	if s := str(v); s != "" {
		return []string{s}
	}
	return list(v)
}

// layHunter fills what is still empty once the imports and the owner's edit are laid, so neither is
// ever replaced. noFill are boxes the owner emptied on purpose.
func layHunter(m *meta.Meta, p *picture, d recordData, noFill []string) {
	p.hunter = append(p.hunter, d)
	for _, key := range hunterFields {
		fd, ok := m.Field(key)
		if !ok || slices.Contains(noFill, key) || !p.filled[key] && !empty(p.fields[key]) && p.edits[key] {
			continue
		}
		if !fd.IsList() {
			if v := d.Fields[key]; empty(p.fields[key]) && !empty(v) {
				p.fields[key] = v
				p.filled[key] = true
			}
			continue
		}
		have := list(p.fields[key])
		out := append([]string(nil), have...)
		for _, item := range list(d.Fields[key]) {
			if item != "" && !listHas(fd.Type, out, item) {
				out = append(out, item)
				p.filled[key] = true
			}
		}
		if len(out) > len(have) {
			p.fields[key] = out
		}
	}
}

// hunterOf says, once everything is laid, what came from Hunter and what it says differently.
func hunterOf(p *picture) *ContactHunter {
	if len(p.hunter) == 0 {
		return nil
	}
	out := &ContactHunter{Lookup: Lookup{}, Filled: []string{}, Says: []HunterSays{}}
	if l := p.hunter[0].Lookup; l != nil {
		out.Lookup = *l
	}
	for _, key := range hunterFields {
		have := values(p.fields[key])
		for _, d := range p.hunter {
			for _, v := range values(d.Fields[key]) {
				if p.filled[key] && slices.Contains(have, v) && !slices.Contains(out.Filled, key) {
					out.Filled = append(out.Filled, key)
				}
			}
			for _, v := range append(values(d.Fields[key]), values(d.Waiting[key])...) {
				say := HunterSays{Field: key, Value: v}
				if !slices.Contains(have, v) && !slices.Contains(out.Says, say) {
					out.Says = append(out.Says, say)
				}
			}
		}
	}
	return out
}

func (w *writer) hunterValues(in map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, value := range in {
		if !slices.Contains(hunterFields, key) {
			return nil, fmt.Errorf("%w: Hunter does not fill %q", ErrInvalid, key)
		}
		fd, err := w.field(key, meta.LayerRecord)
		if err != nil {
			return nil, err
		}
		v, err := normalize(w.m, fd, value, nil)
		if err != nil {
			return nil, err
		}
		if !empty(v) {
			out[key] = v
		}
	}
	return out, nil
}

// hunterData reads what is filed for one contact, or nil.
func (w *writer) hunterData(contactID string) (*recordData, error) {
	recs, err := loadRecords(w.ctx, w.tx, []string{contactID})
	if err != nil {
		return nil, err
	}
	for _, r := range recs[contactID] {
		if r.layer == layerSource && r.kind == kindHunter {
			return &r.data, nil
		}
	}
	return nil, nil
}

func (w *writer) dropHunter(contactID string) error {
	_, err := w.tx.ExecContext(w.ctx, `DELETE FROM record WHERE contact_id = ? AND layer = 'source' AND source_kind = ?`, contactID, kindHunter)
	w.touched[contactID] = true
	return err
}

// AddEnrichment files what Hunter said about a person, replacing what it said before.
func (s *Service) AddEnrichment(ctx context.Context, actor Actor, contactID string, in Enrichment) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("add what Hunter said about a person"); err != nil {
			return err
		}
		if err := w.reachable(contactID); err != nil {
			return err
		}
		next := &recordData{Lookup: &in.Lookup}
		var err error
		if next.Fields, err = w.hunterValues(in.Fields); err != nil {
			return err
		}
		if next.Waiting, err = w.hunterValues(in.Waiting); err != nil {
			return err
		}
		if len(next.Fields)+len(next.Waiting) == 0 {
			return fmt.Errorf("%w: that answer holds nothing", ErrInvalid)
		}
		before, err := w.hunterData(contactID)
		if err != nil {
			return err
		}
		if _, err := w.putSource(contactID, kindHunter, contactID, next); err != nil {
			return err
		}
		changeID, err = w.journal(contactID, actHunterAdd, changeDetail{Before: rawJSON(before), After: rawJSON(next)})
		return err
	})
	return changeID, err
}

type hunterRow struct {
	ContactID string     `json:"contact_id"`
	Data      recordData `json:"data"`
}

// RemoveEnrichment takes away what Hunter said about a person, and about anyone merged into them.
// What the owner accepted is their own edit now and stays.
func (s *Service) RemoveEnrichment(ctx context.Context, actor Actor, contactID string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("remove what Hunter said about a person"); err != nil {
			return err
		}
		fam, err := loadFamily(ctx, w.tx)
		if err != nil {
			return err
		}
		var rows []hunterRow
		for _, id := range fam.order {
			if id != contactID && fam.root[id] != contactID {
				continue
			}
			d, err := w.hunterData(id)
			if err != nil {
				return err
			}
			if d == nil {
				continue
			}
			rows = append(rows, hunterRow{ContactID: id, Data: *d})
			if err := w.dropHunter(id); err != nil {
				return err
			}
		}
		if len(rows) == 0 {
			return fmt.Errorf("%w: there is nothing from Hunter on this person", ErrInvalid)
		}
		changeID, err = w.journal(contactID, actHunterRemove, changeDetail{Before: rawJSON(rows)})
		return err
	})
	return changeID, err
}

// AcceptEnrichment takes one thing Hunter said as the owner's own edit. A list gains it; a single
// box is replaced by it.
func (s *Service) AcceptEnrichment(ctx context.Context, actor Actor, contactID string, say HunterSays) (int64, error) {
	card, err := s.Card(ctx, contactID)
	if err != nil {
		return 0, err
	}
	h := card.Contact.Hunter
	if h == nil || !slices.Contains(h.Says, say) {
		return 0, fmt.Errorf("%w: Hunter no longer says that about this person", ErrConflict)
	}
	m, err := s.Meta(ctx)
	if err != nil {
		return 0, err
	}
	var value any = say.Value
	if fd, ok := m.Field(say.Field); ok && fd.IsList() {
		value = append(slices.Clone(card.Contact.List(say.Field)), say.Value)
	}
	var changeID int64
	err = s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("accept what Hunter said"); err != nil {
			return err
		}
		changeID, err = w.saveEdit(contactID, EditPatch{Fields: map[string]any{say.Field: value}})
		return err
	})
	return changeID, err
}

func (w *writer) undoHunter(c Change, d changeDetail) error {
	if err := w.ownerOnly("undo a change to what Hunter said"); err != nil {
		return err
	}
	if c.Action == actHunterRemove {
		var rows []hunterRow
		if err := json.Unmarshal(d.Before, &rows); err != nil {
			return err
		}
		for _, row := range rows {
			cur, err := w.hunterData(row.ContactID)
			if err != nil {
				return err
			}
			if cur != nil {
				return changedSince("what Hunter says about this person")
			}
			if _, err := w.contact(row.ContactID); err != nil {
				return err
			}
			if _, err := w.putSource(row.ContactID, kindHunter, row.ContactID, &row.Data); err != nil {
				return err
			}
		}
		return nil
	}
	var before, after *recordData
	_ = json.Unmarshal(d.Before, &before)
	_ = json.Unmarshal(d.After, &after)
	cur, err := w.hunterData(c.ContactID)
	if err != nil {
		return err
	}
	if !sameJSON(cur, after) {
		return changedSince("what Hunter says about this person")
	}
	if before == nil {
		return w.dropHunter(c.ContactID)
	}
	_, err = w.putSource(c.ContactID, kindHunter, c.ContactID, before)
	return err
}
