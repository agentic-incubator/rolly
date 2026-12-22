package core

import (
	"errors"
	"slices"
	"testing"
)

func TestHunterFillsGapsOnlyAndCanBeTakenAway(t *testing.T) {
	s, ctx := newService(t)
	id, _, err := s.AddContact(ctx, Owner, "Pat Example")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveEdit(ctx, Owner, id, EditPatch{Fields: map[string]any{"company": "Example Works"}}); err != nil {
		t.Fatal(err)
	}
	card := func() *Contact {
		t.Helper()
		c, err := s.Card(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return c.Contact
	}
	added, err := s.AddEnrichment(ctx, Owner, id, Enrichment{
		Fields:  map[string]any{"role": "Baker", "company": "Other Ltd", "emails": []any{"Pat@Example.com"}, "phones": []any{"+1 555 0100"}},
		Waiting: map[string]any{"location": "Leeds"},
		Lookup:  Lookup{Date: "2030-01-02", Kind: "email_finder", Score: 95, Email: "found"},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := card()
	if c.Str("role") != "Baker" || c.Str("company") != "Example Works" || !slices.Equal(c.List("emails"), []string{"pat@example.com"}) || c.Str("location") != "" {
		t.Errorf("filled %v", c.Fields)
	}
	if c.Str("evidence") != "" || len(c.List("evidence")) != 1 {
		t.Errorf("a person added by hand lost that: %v", c.Fields["evidence"])
	}
	want := []HunterSays{{"company", "Other Ltd"}, {"location", "Leeds"}}
	if c.Hunter == nil || !slices.Equal(c.Hunter.Says, want) || !slices.Equal(c.Hunter.Filled, []string{"emails", "role", "phones"}) {
		t.Fatalf("got %+v", c.Hunter)
	}

	// Saving the edit form as it stands does not turn Hunter's answers into the owner's edits.
	form := map[string]any{"name": "Pat Example", "role": "Baker", "company": "Example Works", "emails": []any{"pat@example.com"}, "phones": []any{"+1 555 0100"}}
	if _, err := s.SaveEdit(ctx, Owner, id, EditPatch{Fields: form}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcceptEnrichment(ctx, Owner, id, HunterSays{"location", "Leeds"}); err != nil {
		t.Fatal(err)
	}
	removed, err := s.RemoveEnrichment(ctx, Owner, id)
	if err != nil {
		t.Fatal(err)
	}
	c = card()
	if c.Hunter != nil || c.Str("role") != "" || len(c.List("emails")) != 0 || len(c.List("phones")) != 0 {
		t.Errorf("left behind: %v", c.Fields)
	}
	if c.Str("location") != "Leeds" || c.Str("company") != "Example Works" {
		t.Errorf("the owner's own went too: %v", c.Fields)
	}
	if _, err := s.Undo(ctx, Owner, removed); err != nil || card().Str("role") != "Baker" {
		t.Errorf("undoing the removal: %v", err)
	}
	// A box the owner empties stays empty.
	form = map[string]any{"name": "Pat Example", "role": ""}
	if _, err := s.SaveEdit(ctx, Owner, id, EditPatch{Fields: form}); err != nil {
		t.Fatal(err)
	}
	if got := card(); got.Str("role") != "" || !slices.Contains(got.Hunter.Says, HunterSays{"role", "Baker"}) {
		t.Errorf("an emptied box was filled again: %v", got.Fields)
	}
	if _, err := s.Undo(ctx, Owner, added); err != nil || card().Hunter != nil {
		t.Errorf("undoing the addition: %v", err)
	}
}

func TestHunterIsForTheOwner(t *testing.T) {
	s, ctx := newService(t)
	id, _, err := s.AddContact(ctx, Owner, "Pat Example")
	if err != nil {
		t.Fatal(err)
	}
	agent := Actor{Kind: KindAgent, Name: "helper", TokenID: "tok_1"}
	in := Enrichment{Fields: map[string]any{"role": "Baker"}}
	if _, err := s.AddEnrichment(ctx, agent, id, in); !errors.Is(err, ErrNotAllowed) {
		t.Error("an agent added it:", err)
	}
	if _, err := s.AddEnrichment(ctx, Owner, id, Enrichment{Fields: map[string]any{"name": "Other"}}); !errors.Is(err, ErrInvalid) {
		t.Error("Hunter may not set a name:", err)
	}
	change, err := s.AddEnrichment(ctx, Owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, agent, change); !errors.Is(err, ErrNotAllowed) {
		t.Error("an agent undid it:", err)
	}
	if _, err := s.RemoveEnrichment(ctx, agent, id); !errors.Is(err, ErrNotAllowed) {
		t.Error("an agent removed it:", err)
	}
}

func TestABlockOutlivesUndoingAMerge(t *testing.T) {
	s, ctx := newService(t)
	add := func(name string) string {
		id, _, err := s.AddContact(ctx, Owner, name)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := add("Pat Example"), add("Pat Sample")
	if _, _, err := s.Merge(ctx, Owner, first, second); err != nil {
		t.Fatal(err)
	}
	run, err := s.StartRun(ctx, Owner, []string{"role"}, 10, []string{first})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordLookup(ctx, Owner, run, RunItem{ContactID: first, State: ItemBlocked}, 0, "2030-01-02"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Unmerge(ctx, Owner, first, second); err != nil {
		t.Fatal(err)
	}
	memory, err := s.LookupMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if memory[second].Outcome != ItemBlocked {
		t.Errorf("the block was lost: %+v", memory)
	}
}
