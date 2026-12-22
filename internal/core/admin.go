package core

import (
	"context"
	"fmt"
	"sort"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// OptionChange is a change to how one choice of a list looks and what it means. A nil Short leaves
// the short label alone; Flags switches named flags on (true) or off (false) and leaves the rest.
type OptionChange struct {
	Short *string
	Flags map[string]bool
}

// optionState is what the journal keeps about a choice before and after a change.
type optionState struct {
	Short   string         `json:"short"`
	Meaning map[string]any `json:"meaning"`
}

// SetOption changes the short label or the flags of one choice. Only the owner may; the full
// editing of lists comes with the admin screens. choice is the choice's key or its label.
func (s *Service) SetOption(ctx context.Context, actor Actor, vocab, choice string, ch OptionChange) (meta.Option, error) {
	var out meta.Option
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a list"); err != nil {
			return err
		}
		if w.m.Vocab(vocab) == nil {
			return fmt.Errorf("%w: there is no list called %q", ErrNotFound, vocab)
		}
		opt, ok := w.m.Option(vocab, choice)
		if !ok {
			if opt, ok = w.m.OptionByLabel(vocab, choice); !ok {
				return fmt.Errorf("%w: the list %q has no choice %q", ErrNotFound, vocab, choice)
			}
		}
		before := optionState{Short: opt.Short, Meaning: opt.Meaning}
		after := optionState{Short: opt.Short, Meaning: map[string]any{}}
		for k, v := range opt.Meaning {
			after.Meaning[k] = v
		}
		if ch.Short != nil {
			after.Short = *ch.Short
		}
		names := make([]string, 0, len(ch.Flags))
		for name := range ch.Flags {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if name == "" {
				return fmt.Errorf("%w: a flag needs a name", ErrInvalid)
			}
			if ch.Flags[name] {
				after.Meaning[name] = true
			} else {
				delete(after.Meaning, name)
			}
		}
		if before.Meaning == nil {
			before.Meaning = map[string]any{}
		}
		if sameJSON(before, after) {
			out = opt // nothing to change, so nothing is written
			return nil
		}
		if err := w.m.SetOptionMeaning(ctx, w.tx, vocab, opt.Key, after.Short, after.Meaning); err != nil {
			return err
		}
		out, _ = w.m.Option(vocab, opt.Key)
		// A flag can change what is worked out for people (whether a closeness counts as a rating, for
		// one), so everyone is worked out again.
		w.all = true
		_, err := w.journal("", actMetaOption, changeDetail{Field: vocab + "/" + opt.Key, Before: rawJSON(before), After: rawJSON(after)})
		return err
	})
	return out, err
}

// MoveOption moves one choice to a new place in its list (1 is the top). The order of the source list
// is the order the source chips and tags are shown in. Only the owner may. choice is the choice's key
// or its label.
func (s *Service) MoveOption(ctx context.Context, actor Actor, vocab, choice string, position int) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a list"); err != nil {
			return err
		}
		v := w.m.Vocabs[vocab]
		if v == nil {
			return fmt.Errorf("%w: there is no list called %q", ErrNotFound, vocab)
		}
		opt, ok := w.m.Option(vocab, choice)
		if !ok {
			if opt, ok = w.m.OptionByLabel(vocab, choice); !ok {
				return fmt.Errorf("%w: the list %q has no choice %q", ErrNotFound, vocab, choice)
			}
		}
		if !meta.RulesFor(vocab).Reorder {
			return fmt.Errorf("%w: the order of %q is fixed", ErrInvalid, v.Label)
		}
		// Closeness runs from "not rated" upwards, and the rest of rolly counts on that first place.
		if vocab == meta.VocabCloseness && len(v.Options) > 0 && v.Options[0].Flag(meta.FlagUnrated) && (opt.Key == v.Options[0].Key) != (position == 1) {
			return fmt.Errorf("%w: %q stays first in this list", ErrInvalid, v.Options[0].Label)
		}
		order := func() []string {
			keys := make([]string, len(v.Options))
			for i, o := range v.Options {
				keys[i] = o.Key
			}
			return keys
		}
		before := order()
		if err := w.m.MoveOption(ctx, w.tx, vocab, opt.Key, position); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		after := order()
		if sameJSON(before, after) {
			return nil
		}
		_, err := w.journal("", actMetaOption, changeDetail{Field: vocab, Before: rawJSON(before), After: rawJSON(after)})
		return err
	})
}

// SetSetting changes one of rolly's settings, such as the owner's name. Only the owner may. The
// setting must be one rolly knows.
func (s *Service) SetSetting(ctx context.Context, actor Actor, key, value string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a setting"); err != nil {
			return err
		}
		before, known := w.m.Settings[key]
		if !known {
			return fmt.Errorf("%w: there is no setting called %q", ErrNotFound, key)
		}
		// The same check the set-up screens use: a setting is held to its rules whichever way it
		// is changed.
		value, err := checkSetting(key, value)
		if err != nil {
			return err
		}
		door := remoteState(w.m)
		if err := w.m.SetSetting(ctx, w.tx, key, value); err != nil {
			return err
		}
		if _, err := w.journal("", actMetaSetting, changeDetail{Field: key, Before: rawJSON(before), After: rawJSON(value)}); err != nil {
			return err
		}
		return settleRemote(w, door)
	})
}
