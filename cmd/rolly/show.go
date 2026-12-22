package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// cmdShow prints everything rolly holds about one person: the card, in words.
func cmdShow(ctx context.Context, a *app, args []string) error {
	fs := a.flags("show")
	asJSON := fs.Bool("json", false, "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usagef("show takes one id, the code at the start of each line that `rolly find` prints")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	p, err := o.core.Get(ctx, words[0])
	if err != nil {
		return err
	}
	history, err := o.core.History(ctx, p.ID)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(map[string]any{"person": p, "history": history})
	}
	m, err := o.core.Meta(ctx)
	if err != nil {
		return err
	}
	a.out("%s  (%s)\n", p.Name(), p.ID)
	for _, f := range m.Fields {
		if f.Key == meta.FieldName || !f.Active {
			continue
		}
		if text := fieldText(m, f, p.Fields[f.Key]); text != "" {
			a.out("  %-22s %s\n", f.Label+":", text)
		}
	}
	for _, mem := range p.Memberships {
		parts := []string{m.Label(meta.VocabSource, mem.Source)}
		if mem.Detail != "" {
			parts = append(parts, mem.Detail)
		}
		if len(mem.SeenIn) > 0 {
			parts = append(parts, "seen in "+strings.Join(mem.SeenIn, ", "))
		}
		if mem.Posts > 0 {
			parts = append(parts, plural(mem.Posts, "post", "posts"))
		}
		if mem.LastSeen != "" {
			parts = append(parts, "last seen "+mem.LastSeen)
		}
		a.out("  %-22s %s\n", "Source:", strings.Join(parts, " · "))
	}
	var notes []string
	for label, on := range map[string]bool{"staff": p.Staff, "hidden by you": p.Hidden, "edited by you": p.Edited, "added by hand": p.AddedByOwner, "has a photo": p.Photo != nil} {
		if on {
			notes = append(notes, label)
		}
	}
	sort.Strings(notes)
	if len(notes) > 0 {
		a.out("  %-22s %s\n", "Also:", strings.Join(notes, ", "))
	}
	if len(p.Aliases) > 0 {
		a.out("  %-22s %s\n", "Merged in:", strings.Join(p.Aliases, ", "))
	}
	if p.MergedInto != "" {
		a.out("  %-22s %s\n", "Merged into:", p.MergedInto)
	}
	if len(history) > 0 {
		a.out("\nHistory\n")
	}
	for _, h := range history {
		a.out("  %s  %-14s %s\n", h.Date, m.Label(meta.VocabType, h.Type), h.Text)
	}
	return nil
}

// fieldText writes a field's value in words: a choice by its label, a list with commas.
func fieldText(m *meta.Meta, f meta.Field, v any) string {
	label := func(s string) string {
		if f.VocabKey != "" {
			return m.Label(f.VocabKey, s)
		}
		return s
	}
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return label(t)
	case bool:
		if t {
			return "yes"
		}
		return ""
	case []any:
		parts := make([]string, 0, len(t))
		for _, it := range t {
			parts = append(parts, label(fmt.Sprint(it)))
		}
		return strings.Join(parts, ", ")
	case []string:
		parts := make([]string, 0, len(t))
		for _, it := range t {
			parts = append(parts, label(it))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(v)
}
