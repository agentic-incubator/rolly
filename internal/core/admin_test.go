package core

import (
	"errors"
	"testing"

	"github.com/pacphi/rolly/internal/meta"
)

func TestOwnerSetsASourcesLabelAndASetting(t *testing.T) {
	s, ctx := imported(t)
	short := "C1"
	opt, err := s.SetOption(ctx, Owner, meta.VocabSource, "Course One", OptionChange{Short: &short, Flags: map[string]bool{meta.FlagCore: true}})
	if err != nil {
		t.Fatal(err)
	}
	if opt.ShortLabel() != "C1" || !opt.Flag(meta.FlagCore) {
		t.Errorf("after the change: %+v", opt)
	}
	m, err := s.Meta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasFlag(meta.VocabSource, opt.Key, meta.FlagCore) || m.Label(meta.VocabSource, opt.Key) != "Course One" {
		t.Errorf("the change should be in the database, and the label untouched")
	}
	// By key, switching the flag off again and leaving the short label alone.
	opt, err = s.SetOption(ctx, Owner, meta.VocabSource, opt.Key, OptionChange{Flags: map[string]bool{meta.FlagCore: false}})
	if err != nil || opt.Flag(meta.FlagCore) || opt.ShortLabel() != "C1" {
		t.Errorf("switching core off: %+v %v", opt, err)
	}

	if err := s.SetSetting(ctx, Owner, meta.SettingOwnerName, "Pat Placeholder"); err != nil {
		t.Fatal(err)
	}
	if m, _ = s.Meta(ctx); m.Setting(meta.SettingOwnerName) != "Pat Placeholder" {
		t.Errorf("owner name: %q", m.Setting(meta.SettingOwnerName))
	}

	for name, err := range map[string]error{
		"no such list":    second(s.SetOption(ctx, Owner, "nope", "x", OptionChange{})),
		"no such choice":  second(s.SetOption(ctx, Owner, meta.VocabSource, "Course Ninety", OptionChange{})),
		"no such setting": s.SetSetting(ctx, Owner, "favourite_colour", "green"),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: want not found, got %v", name, err)
		}
	}
	agent := Agent("helper", "tok1", false)
	if _, err := s.SetOption(ctx, agent, meta.VocabSource, "Course One", OptionChange{Short: &short}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent may not change a list: %v", err)
	}
	if err := s.SetSetting(ctx, agent, meta.SettingOwnerName, "x"); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent may not change a setting: %v", err)
	}

	// Each change is in the journal, and is not taken back from there.
	changes, err := s.Changes(ctx, "", 3)
	if err != nil || len(changes) != 3 || changes[0].Action != actMetaSetting || changes[1].Action != actMetaOption {
		t.Fatalf("journal: %+v %v", changes, err)
	}
	if _, err := s.Undo(ctx, Owner, changes[0].ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("undoing a setting change: %v", err)
	}
}

// A flag feeds what rolly works out for people, so changing one works everyone out again.
func TestChangingAFlagWorksEveryoneOutAgain(t *testing.T) {
	s, ctx := newService(t)
	id, _, err := s.AddContact(ctx, Owner, "Val Sample")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, id, meta.FieldCloseness, "warm"); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Get(ctx, id); p == nil || !p.Marked {
		t.Fatalf("a person rated warm counts as marked: %+v", p)
	}
	if _, err := s.SetOption(ctx, Owner, meta.VocabCloseness, "warm", OptionChange{Flags: map[string]bool{meta.FlagUnrated: true}}); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Get(ctx, id); p == nil || p.Marked {
		t.Errorf("once warm means no rating, that person is no longer marked: %+v", p)
	}
}

func second[T any](_ T, err error) error { return err }
