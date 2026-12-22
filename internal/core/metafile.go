package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// The set-up file holds the lists, fields, views and settings: the shape of a rolodex, with no people
// in it. The owner can save one as a copy, or carry a set-up from one rolodex to another.
//
// It is still personal: it holds the owner's source names and settings. It is named so that the
// commit guard refuses it (see .githooks/pre-commit).

// SetupFormat marks a file as a rolly set-up file.
const SetupFormat = "rolly-setup"

// SetupFilePrefix starts the name of every set-up file rolly writes.
const SetupFilePrefix = "rolly-setup-"

// SetupFile is the file's contents.
type SetupFile struct {
	Format  string     `json:"format"`
	Version int        `json:"version"`
	SavedOn string     `json:"saved_on"`
	Meta    *meta.Meta `json:"meta"`
}

// settingsThatStay are never written to the set-up file and never read from one. The remote door
// belongs to one computer and one tunnel: copying a file must not open it somewhere else. Hunter
// spends money and sends details out, so a file must not turn it on or raise its limits.
var settingsThatStay = map[string]bool{meta.SettingRemoteOn: true, meta.SettingRemoteAddress: true, meta.SettingHunterOn: true}

func init() {
	for _, n := range meta.HunterNumbers {
		settingsThatStay[n.Key] = true
	}
}

// ExportSetup writes the lists, fields, views and settings as a file. Tokens are not part of it.
func (s *Service) ExportSetup(ctx context.Context) (data []byte, fileName string, err error) {
	m, err := s.Meta(ctx)
	if err != nil {
		return nil, "", err
	}
	day := s.today()
	for key := range settingsThatStay {
		delete(m.Settings, key)
	}
	data, err = json.MarshalIndent(SetupFile{Format: SetupFormat, Version: 1, SavedOn: day, Meta: m}, "", "  ")
	if err != nil {
		return nil, "", err
	}
	return append(data, '\n'), SetupFilePrefix + day + ".json", nil
}

// SetupSummary says what reading a set-up file did.
type SetupSummary struct {
	ListsAdded   int      `json:"lists_added"`
	ChoicesAdded int      `json:"choices_added"`
	FieldsAdded  int      `json:"fields_added"`
	ViewsAdded   int      `json:"views_added"`
	Changed      int      `json:"changed"` // things that were already here and now read differently
	Settings     int      `json:"settings"`
	Skipped      []string `json:"skipped,omitempty"` // what the file held that was left out, and why
}

// ParseSetup reads and checks a set-up file without changing anything.
func ParseSetup(data []byte) (*SetupFile, error) {
	var f SetupFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: that is not a rolly set-up file (it is not JSON)", ErrInvalid)
	}
	if f.Format != SetupFormat || f.Meta == nil {
		return nil, fmt.Errorf("%w: that is not a rolly set-up file", ErrInvalid)
	}
	if f.Version != 1 {
		return nil, fmt.Errorf("%w: that set-up file was written by a newer rolly (format %d, this rolly reads 1)", ErrInvalid, f.Version)
	}
	return &f, nil
}

// ImportSetup reads a set-up file into this rolodex. It only ever adds and updates: a list, choice,
// field or view the file does not mention is left exactly as it is. What a field is (its kind, and
// whether it is about the person or the owner's own mark) never changes; a file that disagrees is
// refused whole. Either everything is read or nothing is.
func (s *Service) ImportSetup(ctx context.Context, actor Actor, data []byte) (SetupSummary, error) {
	var sum SetupSummary
	file, err := ParseSetup(data)
	if err != nil {
		return sum, err
	}
	in := file.Meta
	err = s.write(ctx, actor, func(w *writer) error {
		sum = SetupSummary{}
		if err := w.ownerOnly("read a set-up file"); err != nil {
			return err
		}
		m := w.m
		before := rawJSON(m)
		skip := func(format string, args ...any) { sum.Skipped = append(sum.Skipped, fmt.Sprintf(format, args...)) }

		// Lists first, and every choice by name before any detail: an interaction type's channel must
		// be there before the type can point at it.
		listKeys := make([]string, 0, len(in.Vocabs))
		for k := range in.Vocabs {
			listKeys = append(listKeys, k)
		}
		sort.Strings(listKeys)
		usable := map[string]bool{}
		for _, key := range listKeys {
			src := in.Vocabs[key]
			if src == nil {
				continue
			}
			v := m.Vocabs[key]
			if v == nil {
				if !strings.HasPrefix(key, meta.CustomPrefix) {
					skip("the list %q: this rolly has no built-in list of that name", src.Label)
					continue
				}
				label, err := cleanLabel(src.Label)
				if err != nil {
					return fmt.Errorf("the list %q: %w", key, err)
				}
				v = &meta.Vocab{Key: key, Label: label}
				m.Vocabs[key] = v
				sum.ListsAdded++
			} else if label, err := cleanLabel(src.Label); err == nil && label != v.Label {
				v.Label = label
				sum.Changed++
			}
			usable[key] = true
			rules := meta.RulesFor(key)
			for _, o := range src.Options {
				if _, ok := m.Option(key, o.Key); ok {
					continue
				}
				if !rules.Add {
					skip("the choice %q: choices cannot be added to %q", o.Label, v.Label)
					continue
				}
				label, err := cleanLabel(o.Label)
				if err != nil || o.Key == "" || meta.Slug(o.Key) != o.Key {
					skip("a choice in %q that has no usable name", v.Label)
					continue
				}
				if m.OptionNameTaken(key, label, "") || m.OptionNameTaken(key, o.Key, "") {
					skip("the choice %q in %q: a choice of that name is already here", label, v.Label)
					continue
				}
				rank := 0
				for _, have := range v.Options {
					if have.Rank >= rank {
						rank = have.Rank + 1
					}
				}
				v.Options = append(v.Options, meta.Option{Key: o.Key, Label: label, Rank: rank, Active: true, Meaning: map[string]any{}})
				sum.ChoicesAdded++
			}
		}
		for _, key := range listKeys {
			if !usable[key] {
				continue
			}
			v, src := m.Vocabs[key], in.Vocabs[key]
			for _, o := range src.Options {
				at := -1
				for i := range v.Options {
					if v.Options[i].Key == o.Key {
						at = i
					}
				}
				if at < 0 {
					continue
				}
				was := copyOption(v.Options[at])
				change := OptionInput{Flags: map[string]any{}}
				if label, err := cleanLabel(o.Label); err == nil && !m.OptionNameTaken(key, label, o.Key) {
					change.Label = &label
				}
				rules := meta.RulesFor(key)
				if rules.Short {
					short := o.Short
					change.Short = &short
				}
				if rules.Switch {
					active := o.Active
					change.Active = &active
				}
				for _, flag := range rules.Flags {
					switch value := o.Meaning[flag.Name].(type) {
					case bool:
						if flag.Pick == "" && (value || !flag.One) {
							change.Flags[flag.Name] = value
						}
					case string:
						if _, ok := m.Option(flag.Pick, value); flag.Pick != "" && ok {
							change.Flags[flag.Name] = value
						}
					case nil:
						if flag.Pick != "" {
							change.Flags[flag.Name] = ""
						} else if !flag.One && flag.Name != meta.FlagNoLookup {
							// A file that says nothing never lifts "never look up".
							change.Flags[flag.Name] = false
						}
					}
				}
				if err := applyOption(m, v, at, change, false); err != nil {
					return fmt.Errorf("the choice %q in %q: %w", o.Label, v.Label, err)
				}
				if !sameJSON(was, v.Options[at]) {
					sum.Changed++
				}
			}
		}

		for _, f := range in.Fields {
			have, ok := m.Field(f.Key)
			change := FieldInput{AgentAccess: &f.AgentAccess}
			if label, err := cleanLabel(f.Label); err == nil && !m.FieldNameTaken(label, f.Key) {
				change.Label = &label
			}
			if ok {
				if have.Type != f.Type || have.Layer != f.Layer || have.VocabKey != f.VocabKey {
					return fmt.Errorf("%w: the file's field %q is a different kind of field from the one here of the same name. Nothing was changed", ErrInvalid, f.Label)
				}
				if !have.System {
					change.Searchable, change.Active, change.OnCard, change.Exported = &f.Searchable, &f.Active, &f.OnCard, &f.Exported
				}
				for i := range m.Fields {
					if m.Fields[i].Key != f.Key {
						continue
					}
					if err := applyField(m, &m.Fields[i], change); err != nil {
						return fmt.Errorf("the field %q: %w", f.Label, err)
					}
					if m.Fields[i] != have {
						sum.Changed++
					}
				}
				continue
			}
			if f.System || !strings.HasPrefix(f.Key, meta.CustomPrefix) || meta.Slug(f.Key) != f.Key {
				skip("the field %q: this rolly has no built-in field of that name", f.Label)
				continue
			}
			if change.Label == nil {
				skip("the field %q: a field of that name is already here", f.Label)
				continue
			}
			needsList := f.Type == meta.TypeChoice || f.Type == meta.TypeMultiChoice
			if needsList && (m.Vocabs[f.VocabKey] == nil || f.VocabKey == meta.VocabEvidence) {
				skip("the field %q: the list it picks from is not here", f.Label)
				continue
			}
			rank := 0
			for _, other := range m.Fields {
				if other.Rank > rank {
					rank = other.Rank
				}
			}
			nf := meta.Field{Key: f.Key, Type: f.Type, Layer: f.Layer, OnMerge: meta.DefaultMerge(f.Layer, f.Type),
				AgentAccess: meta.AccessRead, Rank: rank + 1, Active: true, OnCard: true, Exported: true}
			if needsList {
				nf.VocabKey = f.VocabKey
			}
			change.Searchable, change.Active, change.OnCard, change.Exported = &f.Searchable, &f.Active, &f.OnCard, &f.Exported
			if err := applyField(m, &nf, change); err != nil {
				return fmt.Errorf("the field %q: %w", f.Label, err)
			}
			m.Fields = append(m.Fields, nf)
			sum.FieldsAdded++
		}

		for _, v := range in.Views {
			change := ViewInput{Active: &v.Active}
			if label, err := cleanLabel(v.Label); err == nil && !m.ViewNameTaken(label, v.Key) {
				change.Label = &label
			}
			at := -1
			for i := range m.Views {
				if m.Views[i].Key == v.Key {
					at = i
				}
			}
			if at >= 0 {
				was := m.Views[at]
				if !was.System {
					change.Filter = v.Filter
				}
				if err := applyView(m, &m.Views[at], change); err != nil {
					return fmt.Errorf("the view %q: %w", v.Label, err)
				}
				if !sameJSON(was, m.Views[at]) {
					sum.Changed++
				}
				continue
			}
			if v.System || !strings.HasPrefix(v.Key, meta.CustomPrefix) || meta.Slug(v.Key) != v.Key {
				skip("the view %q: this rolly has no built-in view of that name", v.Label)
				continue
			}
			if change.Label == nil {
				skip("the view %q: a view of that name is already here", v.Label)
				continue
			}
			if err := m.ValidateFilter(v.Filter); err != nil {
				skip("the view %q: %v", v.Label, err)
				continue
			}
			nv := meta.View{Key: v.Key, Rank: len(m.Views) + 1, Active: true}
			change.Filter = v.Filter
			if err := applyView(m, &nv, change); err != nil {
				return fmt.Errorf("the view %q: %w", v.Label, err)
			}
			m.Views = append(m.Views, nv)
			sum.ViewsAdded++
		}

		names := make([]string, 0, len(in.Settings))
		for k := range in.Settings {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, key := range names {
			if settingsThatStay[key] {
				skip("the setting %q: it belongs to one computer, so it is not copied", key)
				continue
			}
			have, known := m.Settings[key]
			if !known {
				skip("the setting %q: this rolly has no setting of that name", key)
				continue
			}
			value, err := checkSetting(key, in.Settings[key])
			if err != nil {
				return fmt.Errorf("the setting %q: %w", key, err)
			}
			if value != have {
				m.Settings[key] = value
				sum.Settings++
			}
		}

		if sameJSON(before, rawJSON(m)) {
			return nil
		}
		if err := w.m.CheckAdmin(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if err := w.m.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if err := w.m.Save(w.ctx, w.tx); err != nil {
			return err
		}
		w.all = true
		_, err := w.journal("", actMetaFile, changeDetail{Summary: sum})
		return err
	})
	if err != nil {
		return SetupSummary{}, err
	}
	return sum, nil
}
