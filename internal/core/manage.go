package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// This file is what the admin screens do: add and change lists, choices, fields and views. Only the
// owner may. Every change is made to the metadata in memory, checked as a whole, and only then
// written, so the database never holds a set that does not hang together. Every change is journalled.

// Journal actions for the metadata. actMetaOption and actMetaSetting are older and live in journal.go.
const (
	actMetaList  = "meta.list"
	actMetaField = "meta.field"
	actMetaView  = "meta.view"
	actMetaFile  = "meta.import"
)

// saveMeta checks the metadata as it now stands in memory, writes it, and journals the change.
// rebuild says the change alters what is worked out for people, so everyone is worked out again.
func (w *writer) saveMeta(action, what string, before, after any, rebuild bool) error {
	if err := w.m.CheckAdmin(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := w.m.Validate(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if err := w.m.Save(w.ctx, w.tx); err != nil {
		return err
	}
	if rebuild {
		w.all = true
	}
	_, err := w.journal("", action, changeDetail{Field: what, Before: rawJSON(before), After: rawJSON(after)})
	return err
}

func cleanLabel(label string) (string, error) {
	label = pagerules.Trim(label)
	if label == "" {
		return "", fmt.Errorf("%w: it needs a name", ErrInvalid)
	}
	if len([]rune(label)) > 80 {
		return "", fmt.Errorf("%w: the name is too long. Keep it under 80 characters", ErrInvalid)
	}
	return label, nil
}

// ---------------------------------------------------------------------------------------- lists

// AddList makes a new, empty list of choices for the owner's own fields to use.
func (s *Service) AddList(ctx context.Context, actor Actor, label string) (*meta.Vocab, error) {
	var out *meta.Vocab
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("add a list"); err != nil {
			return err
		}
		label, err := cleanLabel(label)
		if err != nil {
			return err
		}
		for _, v := range w.m.Vocabs {
			if strings.EqualFold(v.Label, label) {
				return fmt.Errorf("%w: there is already a list called %q", ErrInvalid, label)
			}
		}
		key := meta.NewKey(label, func(k string) bool { return w.m.Vocabs[k] != nil })
		out = &meta.Vocab{Key: key, Label: label, Options: []meta.Option{}}
		w.m.Vocabs[key] = out
		return w.saveMeta(actMetaList, key, nil, out, false)
	})
	return out, err
}

// RenameList changes a list's name. The built-in lists can be renamed too.
func (s *Service) RenameList(ctx context.Context, actor Actor, vocab, label string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("rename a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list %q", ErrNotFound, vocab)
		}
		label, err := cleanLabel(label)
		if err != nil {
			return err
		}
		for _, other := range w.m.Vocabs {
			if other.Key != vocab && strings.EqualFold(other.Label, label) {
				return fmt.Errorf("%w: there is already a list called %q", ErrInvalid, label)
			}
		}
		if v.Label == label {
			return nil
		}
		before := v.Label
		v.Label = label
		return w.saveMeta(actMetaList, vocab, before, label, false)
	})
}

// DeleteList removes a list the owner made, once no field uses it.
func (s *Service) DeleteList(ctx context.Context, actor Actor, vocab string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("delete a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list %q", ErrNotFound, vocab)
		}
		if v.System {
			return fmt.Errorf("%w: %q is one of rolly's own lists and cannot be deleted", ErrInvalid, v.Label)
		}
		for _, f := range w.m.Fields {
			if f.VocabKey == vocab {
				return fmt.Errorf("%w: the field %q uses this list. Delete the field first", ErrInvalid, f.Label)
			}
		}
		delete(w.m.Vocabs, vocab)
		return w.saveMeta(actMetaList, vocab, v, nil, false)
	})
}

// -------------------------------------------------------------------------------------- choices

// OptionInput is a new choice, or a change to one. A nil part is left as it is. Flags holds the
// flags to change: true or false for a switch, a key for a flag that is a pick ("" clears it).
type OptionInput struct {
	Label  *string
	Short  *string
	Active *bool
	Flags  map[string]any
}

func copyOption(o meta.Option) meta.Option {
	c := o
	c.Meaning = map[string]any{}
	for k, v := range o.Meaning {
		c.Meaning[k] = v
	}
	return c
}

// applyOption makes the changes in in to the choice at index i of a list.
func applyOption(m *meta.Meta, v *meta.Vocab, i int, in OptionInput, isNew bool) error {
	rules := meta.RulesFor(v.Key)
	o := &v.Options[i]
	if in.Label != nil {
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		if m.OptionNameTaken(v.Key, label, o.Key) {
			return fmt.Errorf("%w: %q already has a choice called %q", ErrInvalid, v.Label, label)
		}
		o.Label = label
	}
	if in.Short != nil {
		if !rules.Short && pagerules.Trim(*in.Short) != "" {
			return fmt.Errorf("%w: choices in %q have no short label", ErrInvalid, v.Label)
		}
		o.Short = pagerules.Trim(*in.Short)
	}
	if o.Meaning == nil {
		o.Meaning = map[string]any{}
	}
	names := make([]string, 0, len(in.Flags))
	for name := range in.Flags {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		flag, ok := meta.FlagFor(v.Key, name)
		if !ok {
			return fmt.Errorf("%w: choices in %q have no setting called %q", ErrInvalid, v.Label, name)
		}
		if flag.Pick != "" {
			pick, isText := in.Flags[name].(string)
			if !isText {
				return fmt.Errorf("%w: %q takes one choice from another list", ErrInvalid, flag.Label)
			}
			if pick == "" {
				delete(o.Meaning, name)
				continue
			}
			if _, found := m.Option(flag.Pick, pick); !found {
				return fmt.Errorf("%w: %q is not a choice in the %s list", ErrInvalid, pick, flag.Pick)
			}
			o.Meaning[name] = pick
			continue
		}
		on, isSwitch := in.Flags[name].(bool)
		if !isSwitch {
			return fmt.Errorf("%w: %q is switched on or off", ErrInvalid, flag.Label)
		}
		switch {
		case on && flag.One: // exactly one choice carries it: move it here
			for j := range v.Options {
				delete(v.Options[j].Meaning, name)
			}
			o.Meaning[name] = true
		case on:
			o.Meaning[name] = true
		case flag.One && o.Flag(name):
			return fmt.Errorf("%w: one choice must be %q. Switch it on for another choice to move it", ErrInvalid, flag.Label)
		default:
			delete(o.Meaning, name)
		}
	}
	if in.Active != nil && *in.Active != o.Active {
		if !rules.Switch && !isNew {
			return fmt.Errorf("%w: choices in %q cannot be switched off", ErrInvalid, v.Label)
		}
		o.Active = *in.Active
	}
	if !o.Active {
		// A choice the rest of rolly leans on cannot be switched off while it holds that job.
		for _, name := range []string{meta.FlagDefault, meta.FlagInvited, meta.FlagInviteLog} {
			if o.Flag(name) {
				what := name
				if flag, ok := meta.FlagFor(v.Key, name); ok {
					what = flag.Label
				} else if name == meta.FlagDefault {
					what = "where everyone starts"
				}
				return fmt.Errorf("%w: %q is the choice marked %q, so it cannot be switched off. Move that to another choice first", ErrInvalid, o.Label, what)
			}
		}
	}
	return nil
}

// AddOption adds a choice to the end of a list.
func (s *Service) AddOption(ctx context.Context, actor Actor, vocab string, in OptionInput) (meta.Option, error) {
	var out meta.Option
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list %q", ErrNotFound, vocab)
		}
		if !meta.RulesFor(vocab).Add {
			return fmt.Errorf("%w: choices cannot be added to %q", ErrInvalid, v.Label)
		}
		if in.Label == nil {
			return fmt.Errorf("%w: a choice needs a name", ErrInvalid)
		}
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		if w.m.OptionNameTaken(vocab, label, "") {
			return fmt.Errorf("%w: %q already has a choice called %q", ErrInvalid, v.Label, label)
		}
		base := meta.Slug(label)
		if base == "" {
			base = "choice"
		}
		key := base
		for n := 2; ; n++ {
			if _, taken := w.m.Option(vocab, key); !taken && !w.m.OptionNameTaken(vocab, key, "") {
				break
			}
			key = fmt.Sprintf("%s_%d", base, n)
		}
		rank := 0
		for _, o := range v.Options {
			if o.Rank >= rank {
				rank = o.Rank + 1
			}
		}
		v.Options = append(v.Options, meta.Option{Key: key, Label: label, Rank: rank, Active: true, Meaning: map[string]any{}})
		in.Label = nil
		if err := applyOption(w.m, v, len(v.Options)-1, in, true); err != nil {
			return err
		}
		out = copyOption(v.Options[len(v.Options)-1])
		// A new choice changes nobody yet, but a flag moved onto it can.
		return w.saveMeta(actMetaOption, vocab+"/"+key, nil, out, len(in.Flags) > 0)
	})
	return out, err
}

// UpdateOption changes a choice: its name, its short label, whether it is offered, and its flags.
func (s *Service) UpdateOption(ctx context.Context, actor Actor, vocab, key string, in OptionInput) (meta.Option, error) {
	var out meta.Option
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list %q", ErrNotFound, vocab)
		}
		at := -1
		for i := range v.Options {
			if v.Options[i].Key == key {
				at = i
			}
		}
		if at < 0 {
			return fmt.Errorf("%w: %q has no choice %q", ErrNotFound, v.Label, key)
		}
		before := copyOption(v.Options[at])
		if err := applyOption(w.m, v, at, in, false); err != nil {
			return err
		}
		out = copyOption(v.Options[at])
		if sameJSON(before, out) {
			return nil
		}
		// Flags and switches can change what is worked out for people (who counts as warm, who is
		// rated), so everyone is worked out again. A new name alone changes no one.
		rebuild := !sameJSON(before.Meaning, out.Meaning) || before.Active != out.Active
		return w.saveMeta(actMetaOption, vocab+"/"+key, before, out, rebuild)
	})
	return out, err
}

// DeleteOption removes a choice nobody uses. A choice in use is switched off instead: the people
// who have it keep it, and it is no longer offered.
func (s *Service) DeleteOption(ctx context.Context, actor Actor, vocab, key string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list %q", ErrNotFound, vocab)
		}
		rules := meta.RulesFor(vocab)
		if !rules.Add {
			return fmt.Errorf("%w: choices cannot be deleted from %q", ErrInvalid, v.Label)
		}
		at := -1
		for i := range v.Options {
			if v.Options[i].Key == key {
				at = i
			}
		}
		if at < 0 {
			return fmt.Errorf("%w: %q has no choice %q", ErrNotFound, v.Label, key)
		}
		gone := v.Options[at]
		for name := range gone.Meaning {
			if flag, ok := meta.FlagFor(vocab, name); (ok && flag.One) || name == meta.FlagDefault {
				return fmt.Errorf("%w: %q has a job only one choice can hold. Move it to another choice first", ErrInvalid, gone.Label)
			}
		}
		use, err := loadUsage(w.ctx, w.tx, w.m)
		if err != nil {
			return err
		}
		if n := use.Options[vocab][key]; n > 0 {
			return fmt.Errorf("%w: %q is in use (%d). Switch it off instead: it stays on the people who have it and is no longer offered", ErrInvalid, gone.Label, n)
		}
		for _, view := range w.m.Views {
			f, err := meta.ParseFilter(view.Filter)
			if err != nil {
				continue
			}
			for _, sub := range append([]meta.Filter{f}, f.Of...) {
				if fd, ok := w.m.Field(sub.Field); sub.Test == "field" && ok && fd.VocabKey == vocab && sub.Value == key {
					return fmt.Errorf("%w: the view %q looks for %q. Change or delete the view first", ErrInvalid, view.Label, gone.Label)
				}
			}
		}
		v.Options = append(v.Options[:at:at], v.Options[at+1:]...)
		return w.saveMeta(actMetaOption, vocab+"/"+key, gone, nil, false)
	})
}

// --------------------------------------------------------------------------------------- fields

// FieldInput is a new field, or a change to one. Type, Layer and List are read only when a field is
// added: they cannot change afterwards, because the values people already hold depend on them.
type FieldInput struct {
	Label       *string
	Type        string
	Layer       string
	List        string // the list a choice field picks from
	AgentAccess *string
	Searchable  *bool
	Active      *bool
	OnCard      *bool
	Exported    *bool
}

func canSearch(fieldType string) bool {
	switch fieldType {
	case meta.TypeText, meta.TypeLongText, meta.TypeList, meta.TypeEmails, meta.TypeLinks:
		return true
	}
	return false
}

func applyField(m *meta.Meta, f *meta.Field, in FieldInput) error {
	if in.Label != nil {
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		if m.FieldNameTaken(label, f.Key) {
			return fmt.Errorf("%w: there is already a field called %q", ErrInvalid, label)
		}
		f.Label = label
	}
	if in.AgentAccess != nil {
		f.AgentAccess = *in.AgentAccess
	}
	// The built-in fields have fixed places on the card, in the search and in the Excel file, and the
	// rest of rolly reads them, so only their name and what agents may do with them can change.
	if f.System {
		if in.Searchable != nil && *in.Searchable != f.Searchable || in.Active != nil && *in.Active != f.Active ||
			in.OnCard != nil && *in.OnCard != f.OnCard || in.Exported != nil && *in.Exported != f.Exported {
			return fmt.Errorf("%w: %q is one of rolly's own fields. Its name and what agents may do with it can change, nothing else", ErrInvalid, f.Label)
		}
		return nil
	}
	if in.Searchable != nil {
		if *in.Searchable && !canSearch(f.Type) {
			return fmt.Errorf("%w: only text can be searched, and %q is not text", ErrInvalid, f.Label)
		}
		f.Searchable = *in.Searchable
	}
	if in.Active != nil {
		f.Active = *in.Active
	}
	if in.OnCard != nil {
		f.OnCard = *in.OnCard
	}
	if in.Exported != nil {
		f.Exported = *in.Exported
	}
	return nil
}

// AddField adds a field of the owner's own. It goes after the fields already there.
func (s *Service) AddField(ctx context.Context, actor Actor, in FieldInput) (meta.Field, error) {
	var out meta.Field
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("add a field"); err != nil {
			return err
		}
		if in.Label == nil {
			return fmt.Errorf("%w: a field needs a name", ErrInvalid)
		}
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		if w.m.FieldNameTaken(label, "") {
			return fmt.Errorf("%w: there is already a field called %q", ErrInvalid, label)
		}
		known := false
		for _, ft := range meta.FieldTypes {
			known = known || ft.Key == in.Type
		}
		if !known {
			return fmt.Errorf("%w: pick what kind of field it is", ErrInvalid)
		}
		if in.Layer != meta.LayerRecord && in.Layer != meta.LayerMine {
			return fmt.Errorf("%w: say whether the field is about the person or is your own mark", ErrInvalid)
		}
		needsList := in.Type == meta.TypeChoice || in.Type == meta.TypeMultiChoice
		if needsList && w.m.Vocabs[in.List] == nil {
			return fmt.Errorf("%w: a choice field needs a list to pick from", ErrInvalid)
		}
		if needsList && in.List == meta.VocabEvidence {
			return fmt.Errorf("%w: the evidence levels come with imported records and cannot be used by another field", ErrInvalid)
		}
		if !needsList {
			in.List = ""
		}
		rank := 0
		for _, f := range w.m.Fields {
			if f.Rank > rank {
				rank = f.Rank
			}
		}
		f := meta.Field{
			Key:   meta.NewKey(label, func(k string) bool { _, taken := w.m.Field(k); return taken }),
			Label: label, Type: in.Type, Layer: in.Layer, VocabKey: in.List,
			OnMerge: meta.DefaultMerge(in.Layer, in.Type), AgentAccess: meta.AccessRead,
			Rank: rank + 1, Active: true, OnCard: true, Exported: true,
		}
		in.Label = nil
		if err := applyField(w.m, &f, in); err != nil {
			return err
		}
		w.m.Fields = append(w.m.Fields, f)
		out = f
		return w.saveMeta(actMetaField, f.Key, nil, f, false)
	})
	return out, err
}

// UpdateField changes a field's name and switches.
func (s *Service) UpdateField(ctx context.Context, actor Actor, key string, in FieldInput) (meta.Field, error) {
	var out meta.Field
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a field"); err != nil {
			return err
		}
		at := -1
		for i := range w.m.Fields {
			if w.m.Fields[i].Key == key {
				at = i
			}
		}
		if at < 0 {
			return fmt.Errorf("%w: there is no field %q", ErrNotFound, key)
		}
		before := w.m.Fields[at]
		if err := applyField(w.m, &w.m.Fields[at], in); err != nil {
			return err
		}
		out = w.m.Fields[at]
		if before == out {
			return nil
		}
		// The search text is worked out per person, so it is remade when what is searched changes.
		rebuild := before.Searchable != out.Searchable || before.Active != out.Active
		return w.saveMeta(actMetaField, key, before, out, rebuild)
	})
	return out, err
}

// MoveField moves one of the owner's fields to a new place among the owner's fields (1 is the top).
// The built-in fields keep their places.
func (s *Service) MoveField(ctx context.Context, actor Actor, key string, position int) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a field"); err != nil {
			return err
		}
		var system, custom []meta.Field
		at := -1
		for _, f := range w.m.Fields {
			if f.System {
				system = append(system, f)
				continue
			}
			if f.Key == key {
				at = len(custom)
			}
			custom = append(custom, f)
		}
		if at < 0 {
			if _, ok := w.m.Field(key); ok {
				return fmt.Errorf("%w: rolly's own fields keep their places", ErrInvalid)
			}
			return fmt.Errorf("%w: there is no field %q", ErrNotFound, key)
		}
		if position < 1 || position > len(custom) {
			return fmt.Errorf("%w: the place must be between 1 and %d", ErrInvalid, len(custom))
		}
		before := keysOf(custom)
		moved := custom[at]
		rest := append(append([]meta.Field{}, custom[:at]...), custom[at+1:]...)
		custom = append(append(append([]meta.Field{}, rest[:position-1]...), moved), rest[position-1:]...)
		if sameJSON(before, keysOf(custom)) {
			return nil
		}
		w.m.Fields = append(system, custom...)
		for i := range w.m.Fields {
			w.m.Fields[i].Rank = i + 1
		}
		// The order of the searchable fields is the order search text is built in.
		return w.saveMeta(actMetaField, "order", before, keysOf(custom), true)
	})
}

func keysOf(fields []meta.Field) []string {
	out := make([]string, len(fields))
	for i, f := range fields {
		out[i] = f.Key
	}
	return out
}

// DeleteField removes a field of the owner's own that holds nothing. A field that holds values is
// switched off instead, which keeps them.
func (s *Service) DeleteField(ctx context.Context, actor Actor, key string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("delete a field"); err != nil {
			return err
		}
		at := -1
		for i := range w.m.Fields {
			if w.m.Fields[i].Key == key {
				at = i
			}
		}
		if at < 0 {
			return fmt.Errorf("%w: there is no field %q", ErrNotFound, key)
		}
		gone := w.m.Fields[at]
		if gone.System {
			return fmt.Errorf("%w: %q is one of rolly's own fields and cannot be deleted", ErrInvalid, gone.Label)
		}
		for _, view := range w.m.Views {
			if contains(meta.FieldsUsedBy(view.Filter), key) {
				return fmt.Errorf("%w: the view %q uses this field. Change or delete the view first", ErrInvalid, view.Label)
			}
		}
		use, err := loadUsage(w.ctx, w.tx, w.m)
		if err != nil {
			return err
		}
		if n := use.Fields[key]; n > 0 {
			return fmt.Errorf("%w: %d people have something in %q. Switch the field off instead: that hides it and keeps what was written", ErrInvalid, n, gone.Label)
		}
		w.m.Fields = append(w.m.Fields[:at:at], w.m.Fields[at+1:]...)
		return w.saveMeta(actMetaField, key, gone, nil, false)
	})
}

// ---------------------------------------------------------------------------------------- views

// ViewInput is a new view, or a change to one. A nil part is left as it is.
type ViewInput struct {
	Label  *string
	Filter json.RawMessage
	Active *bool
}

func applyView(m *meta.Meta, v *meta.View, in ViewInput) error {
	if in.Label != nil {
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		if m.ViewNameTaken(label, v.Key) {
			return fmt.Errorf("%w: there is already a view called %q", ErrInvalid, label)
		}
		v.Label = label
	}
	if in.Active != nil {
		v.Active = *in.Active
	}
	if in.Filter != nil {
		if v.System {
			return fmt.Errorf("%w: %q is one of rolly's own views. It can be renamed, moved or taken off the menu, and its test stays as it is", ErrInvalid, v.Label)
		}
		f, err := meta.ParseFilter(in.Filter)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		// Stored tidy: one condition is stored as itself, not as a group of one.
		if f.Test == meta.TestAllOf && len(f.Of) == 1 {
			f = f.Of[0]
		}
		raw, err := json.Marshal(f)
		if err != nil {
			return err
		}
		v.Filter = raw
	}
	return nil
}

// AddView adds a saved filter to the end of the filter menu.
func (s *Service) AddView(ctx context.Context, actor Actor, in ViewInput) (meta.View, error) {
	var out meta.View
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("add a view"); err != nil {
			return err
		}
		if in.Label == nil || in.Filter == nil {
			return fmt.Errorf("%w: a view needs a name and at least one condition", ErrInvalid)
		}
		label, err := cleanLabel(*in.Label)
		if err != nil {
			return err
		}
		v := meta.View{Key: meta.NewKey(label, func(k string) bool {
			for _, other := range w.m.Views {
				if other.Key == k {
					return true
				}
			}
			return false
		}), Rank: len(w.m.Views) + 1, Active: true}
		if err := applyView(w.m, &v, in); err != nil {
			return err
		}
		w.m.Views = append(w.m.Views, v)
		out = v
		return w.saveMeta(actMetaView, v.Key, nil, v, false)
	})
	return out, err
}

func (w *writer) viewAt(key string) (int, error) {
	for i := range w.m.Views {
		if w.m.Views[i].Key == key {
			return i, nil
		}
	}
	return -1, fmt.Errorf("%w: there is no view %q", ErrNotFound, key)
}

// UpdateView changes a view's name, whether it is on the menu, and (for the owner's own views) its
// conditions.
func (s *Service) UpdateView(ctx context.Context, actor Actor, key string, in ViewInput) (meta.View, error) {
	var out meta.View
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a view"); err != nil {
			return err
		}
		at, err := w.viewAt(key)
		if err != nil {
			return err
		}
		before := w.m.Views[at]
		if err := applyView(w.m, &w.m.Views[at], in); err != nil {
			return err
		}
		out = w.m.Views[at]
		if sameJSON(before, out) {
			return nil
		}
		return w.saveMeta(actMetaView, key, before, out, false)
	})
	return out, err
}

// MoveView moves a view to a new place in the filter menu (1 is the top).
func (s *Service) MoveView(ctx context.Context, actor Actor, key string, position int) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a view"); err != nil {
			return err
		}
		at, err := w.viewAt(key)
		if err != nil {
			return err
		}
		if position < 1 || position > len(w.m.Views) {
			return fmt.Errorf("%w: the place must be between 1 and %d", ErrInvalid, len(w.m.Views))
		}
		order := func() []string {
			out := make([]string, len(w.m.Views))
			for i, v := range w.m.Views {
				out[i] = v.Key
			}
			return out
		}
		before := order()
		moved := w.m.Views[at]
		rest := append(append([]meta.View{}, w.m.Views[:at]...), w.m.Views[at+1:]...)
		w.m.Views = append(append(append([]meta.View{}, rest[:position-1]...), moved), rest[position-1:]...)
		for i := range w.m.Views {
			w.m.Views[i].Rank = i + 1
		}
		if sameJSON(before, order()) {
			return nil
		}
		return w.saveMeta(actMetaView, "order", before, order(), false)
	})
}

// DeleteView removes a view the owner made. rolly's own views are taken off the menu instead.
func (s *Service) DeleteView(ctx context.Context, actor Actor, key string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("delete a view"); err != nil {
			return err
		}
		at, err := w.viewAt(key)
		if err != nil {
			return err
		}
		gone := w.m.Views[at]
		if gone.System {
			return fmt.Errorf("%w: %q is one of rolly's own views. Take it off the menu instead", ErrInvalid, gone.Label)
		}
		w.m.Views = append(w.m.Views[:at:at], w.m.Views[at+1:]...)
		for i := range w.m.Views {
			w.m.Views[i].Rank = i + 1
		}
		return w.saveMeta(actMetaView, key, gone, nil, false)
	})
}

// ------------------------------------------------------------------------------------- settings

// SettingInfo describes one setting for the admin screen.
type SettingInfo struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	Long  bool   `json:"long,omitempty"` // a few lines of text
	// Default is what "Reset to defaults" puts back. Only some settings offer it.
	Default string `json:"default,omitempty"`
}

// SettingInfos are the settings, in the order the screen shows them.
var SettingInfos = []SettingInfo{
	{Key: meta.SettingTitle, Label: "Title", Hint: "The heading at the top of the rolodex and the name of the Excel file."},
	{Key: meta.SettingDescription, Label: "Description", Hint: "The line under the heading."},
	{Key: meta.SettingOwnerName, Label: "Your first name", Hint: "Signs the invite."},
	{Key: meta.SettingNewsletterName, Label: "Newsletter name", Hint: "Named in the invite."},
	{Key: meta.SettingSignupURL, Label: "Sign-up link", Hint: "Where the invite sends people. It must start with https:// or http://."},
	{Key: meta.SettingInviteTemplate, Label: "Invite wording", Hint: "The text \"Copy invite\" copies. These are filled in for each person: {first_name}, {owner_name}, {where}, {hint}, {newsletter_name}, {signup_url}.", Long: true},
	{Key: meta.SettingPageSize, Label: "People per page", Hint: "How many people the list shows before \"Show more\". Between 20 and 1000."},
	{Key: meta.SettingColdDays, Label: "Going cold after", Hint: "How many days with nothing logged before someone you rated warm or closer counts as going cold. Between 7 and 3650."},
	{Key: meta.SettingMeaningModel, Label: "Meaning search: model", Hint: "The name of an embedding model on this computer, for example nomic-embed-text. Leave it empty to keep meaning-based search off. After changing it, make the index again."},
	{Key: meta.SettingMeaningURL, Label: "Meaning search: address", Hint: "Where that model's server listens. It must be on this computer: Ollama is at http://127.0.0.1:11434/v1, LM Studio at http://127.0.0.1:1234/v1."},
}

func init() {
	for _, n := range meta.HunterNumbers {
		SettingInfos = append(SettingInfos, SettingInfo{Key: n.Key, Label: n.Label, Hint: n.Hint, Default: strconv.Itoa(n.Default)})
	}
}

// checkSetting checks one setting's new value and returns it tidied.
func checkSetting(key, value string) (string, error) {
	for _, n := range meta.HunterNumbers {
		if n.Key != key {
			continue
		}
		v, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || v < n.Min || v > n.Max {
			return "", fmt.Errorf("%w: \"%s\" must be a whole number between %d and %d", ErrInvalid, n.Label, n.Min, n.Max)
		}
		return strconv.Itoa(v), nil
	}
	switch key {
	case meta.SettingInviteTemplate:
		value = strings.ReplaceAll(value, "\r\n", "\n")
		if len(value) > 4000 {
			return "", fmt.Errorf("%w: the invite wording is too long. Keep it under 4,000 characters", ErrInvalid)
		}
		return value, nil
	case meta.SettingPageSize:
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < 20 || n > 1000 {
			return "", fmt.Errorf("%w: people per page must be a whole number between 20 and 1000", ErrInvalid)
		}
		return strconv.Itoa(n), nil
	case meta.SettingColdDays:
		n, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil || n < meta.MinColdDays || n > meta.MaxColdDays {
			return "", fmt.Errorf("%w: \"going cold after\" must be a whole number of days between %d and %d", ErrInvalid, meta.MinColdDays, meta.MaxColdDays)
		}
		return strconv.Itoa(n), nil
	case meta.SettingMeaningModel:
		value = strings.TrimSpace(value)
		if len(value) > 200 || strings.ContainsAny(value, " \t\r\n|") {
			return "", fmt.Errorf("%w: a model's name is one word, like nomic-embed-text", ErrInvalid)
		}
		return value, nil
	case meta.SettingMeaningURL:
		value = strings.TrimSpace(value)
		if value == "" {
			return meta.DefaultMeaningURL, nil
		}
		if !vector.IsLocalURL(value) {
			return "", fmt.Errorf("%w: the model's address must be on this computer, like %s. Other people's details are in the text it is sent", ErrInvalid, meta.DefaultMeaningURL)
		}
		return strings.TrimRight(value, "/"), nil
	case meta.SettingRemoteOn:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "1", "on", "true", "yes":
			return "1", nil
		case "", "0", "off", "false", "no":
			return "0", nil
		}
		return "", fmt.Errorf("%w: the remote door is either on or off", ErrInvalid)
	case meta.SettingHunterOn:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "1", "on", "true", "yes":
			return "1", nil
		case "", "0", "off", "false", "no":
			return "0", nil
		}
		return "", fmt.Errorf("%w: Hunter is either on or off", ErrInvalid)
	case meta.SettingRemoteAddress:
		return checkRemoteAddress(value)
	case meta.SettingSignupURL:
		value = strings.TrimSpace(value)
		if value != "" && !strings.HasPrefix(value, "https://") && !strings.HasPrefix(value, "http://") {
			return "", fmt.Errorf("%w: the sign-up link must start with https:// or http://", ErrInvalid)
		}
	case meta.SettingTitle:
		if pagerules.Trim(value) == "" {
			return "", fmt.Errorf("%w: the rolodex needs a title", ErrInvalid)
		}
	}
	value = pagerules.Trim(value)
	if len(value) > 500 {
		return "", fmt.Errorf("%w: that is too long. Keep it under 500 characters", ErrInvalid)
	}
	return value, nil
}

// SetSettings changes several settings at once. Either all of them are stored or none.
func (s *Service) SetSettings(ctx context.Context, actor Actor, values map[string]string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a setting"); err != nil {
			return err
		}
		keys := make([]string, 0, len(values))
		for k := range values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		door := remoteState(w.m)
		for _, key := range keys {
			before, known := w.m.Settings[key]
			if !known {
				return fmt.Errorf("%w: there is no setting called %q", ErrNotFound, key)
			}
			value, err := checkSetting(key, values[key])
			if err != nil {
				return err
			}
			if value == before {
				continue
			}
			if err := w.m.SetSetting(w.ctx, w.tx, key, value); err != nil {
				return err
			}
			if _, err := w.journal("", actMetaSetting, changeDetail{Field: key, Before: rawJSON(before), After: rawJSON(value)}); err != nil {
				return err
			}
		}
		return settleRemote(w, door)
	})
}

// ---------------------------------------------------------------------------------------- usage

// Usage says how much each choice and each field is used, so the admin screen can show it and the
// rules can refuse to delete what is in use.
type Usage struct {
	// Options is list → choice → how many people have it (for kinds of interaction: how many entries).
	Options map[string]map[string]int `json:"options"`
	// Fields is field → how many people have something in it.
	Fields map[string]int `json:"fields"`
	// ListFields is list → the labels of the fields that pick from it.
	ListFields map[string][]string `json:"list_fields"`
	// FieldViews is field → the labels of the views that test it.
	FieldViews map[string][]string `json:"field_views"`
}

// Usage counts how much each choice and field is used.
func (s *Service) Usage(ctx context.Context) (*Usage, error) {
	m, err := s.Meta(ctx)
	if err != nil {
		return nil, err
	}
	return loadUsage(ctx, s.db.Reader(), m)
}

type usageQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// loadUsage reads every layer of every person, hidden and merged people included: a value nobody
// sees today can come back with an unhide, an unmerge or a restore.
func loadUsage(ctx context.Context, q usageQuerier, m *meta.Meta) (*Usage, error) {
	u := &Usage{Options: map[string]map[string]int{}, Fields: map[string]int{}, ListFields: map[string][]string{}, FieldViews: map[string][]string{}}
	listOf := map[string]string{}
	for _, f := range m.Fields {
		if f.VocabKey != "" {
			listOf[f.Key] = f.VocabKey
			u.ListFields[f.VocabKey] = append(u.ListFields[f.VocabKey], f.Label)
		}
	}
	for _, v := range m.Views {
		for _, key := range meta.FieldsUsedBy(v.Filter) {
			u.FieldViews[key] = append(u.FieldViews[key], v.Label)
		}
	}
	type pair struct{ a, b string }
	fieldSeen, optionSeen := map[pair]bool{}, map[pair]bool{}
	count := func(list, key, contact string) {
		if key == "" || optionSeen[pair{list + "\x00" + key, contact}] {
			return
		}
		optionSeen[pair{list + "\x00" + key, contact}] = true
		if u.Options[list] == nil {
			u.Options[list] = map[string]int{}
		}
		u.Options[list][key]++
	}
	rows, err := q.QueryContext(ctx, `SELECT contact_id, data FROM record`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var contact, data string
		if err := rows.Scan(&contact, &data); err != nil {
			_ = rows.Close()
			return nil, err
		}
		var d recordData
		if err := json.Unmarshal([]byte(data), &d); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("a record of contact %s is not valid JSON: %w", contact, err)
		}
		for key, v := range d.Fields {
			if v == nil || (empty(v) && !isNumber(v)) {
				continue
			}
			if !fieldSeen[pair{key, contact}] {
				fieldSeen[pair{key, contact}] = true
				u.Fields[key]++
			}
			if list := listOf[key]; list != "" {
				count(list, str(v), contact)
				for _, item := range listOfAny(v) {
					count(list, item, contact)
				}
			}
		}
		if d.Memberships != nil {
			for _, mem := range *d.Memberships {
				count(meta.VocabSource, mem.Source, contact)
			}
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// Removed history entries count too: removing one can be undone.
	rows, err = q.QueryContext(ctx, `SELECT type_key, count(*) FROM interaction GROUP BY type_key`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		if u.Options[meta.VocabType] == nil {
			u.Options[meta.VocabType] = map[string]int{}
		}
		u.Options[meta.VocabType][key] += n
	}
	return u, rows.Err()
}

func isNumber(v any) bool { _, ok := number(v); return ok }

// listOfAny reads a list value as it comes out of JSON.
func listOfAny(v any) []string {
	items, _ := asList(v)
	return items
}
