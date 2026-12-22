package core

import (
	"errors"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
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

func TestMovingASourceChangesTheOrderOfChipsAndTags(t *testing.T) {
	s, ctx := imported(t)
	for _, name := range []string{"Course One", "Course Two"} {
		if _, err := s.SetOption(ctx, Owner, meta.VocabSource, name, OptionChange{Flags: map[string]bool{meta.FlagCore: true}}); err != nil {
			t.Fatal(err)
		}
	}
	order := func() []string {
		m, err := s.Meta(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var labels []string
		for _, o := range m.Vocab(meta.VocabSource).Options {
			labels = append(labels, o.Label)
		}
		return labels
	}
	before := order()
	if before[0] != "LinkedIn connections" {
		t.Fatalf("the fixture's sources start with %q", before[0])
	}
	if err := s.MoveOption(ctx, Owner, meta.VocabSource, "LinkedIn connections", len(before)); err != nil {
		t.Fatal(err)
	}
	after := order()
	if after[len(after)-1] != "LinkedIn connections" || after[0] != before[1] {
		t.Fatalf("after the move the order is %q", after)
	}
	// Ada is in Course One and on LinkedIn: her tags follow the list's order.
	res, err := s.List(ctx, ListQuery{Search: "ada"})
	if err != nil || len(res.Rows) != 1 {
		t.Fatalf("List: %v, %d rows", err, len(res.Rows))
	}
	var sources []string
	for _, tag := range res.Rows[0].Tags {
		if tag.Kind == "source" {
			sources = append(sources, tag.Label)
		}
	}
	same(t, "source tags", sources, []string{"Course One", "Course Two", "LinkedIn"})

	last, _ := s.LastChangeID(ctx)
	if err := s.MoveOption(ctx, Owner, meta.VocabSource, "LinkedIn connections", len(before)); err != nil {
		t.Fatal(err)
	}
	if now, _ := s.LastChangeID(ctx); now != last {
		t.Error("a move to the same place wrote to the journal")
	}
	if err := s.MoveOption(ctx, Owner, meta.VocabSource, "LinkedIn connections", 99); !errors.Is(err, ErrInvalid) {
		t.Errorf("a place past the end: got %v, want ErrInvalid", err)
	}
	if err := s.MoveOption(ctx, Agent("bot", "t1", false), meta.VocabSource, "LinkedIn connections", 1); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent moving a choice: got %v, want ErrNotAllowed", err)
	}
}
