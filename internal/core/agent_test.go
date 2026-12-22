package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// Everyone in these tests is made up.

func agentNames(t *testing.T, s *Service, ctx context.Context, actor Actor, q AgentQuery) []string {
	t.Helper()
	res, err := s.AgentSearch(ctx, actor, q)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range res.People {
		names = append(names, str(p.Fields[meta.FieldName]))
	}
	return names
}

// asJSON is everything an answer would put on the wire.
func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func holdBack(t *testing.T, s *Service, ctx context.Context, field string) {
	t.Helper()
	none := meta.AccessNone
	if _, err := s.UpdateField(ctx, Owner, field, FieldInput{AgentAccess: &none}); err != nil {
		t.Fatal(err)
	}
}

func TestAnAgentSeesOnlyWhatItMay(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)

	// Cy is hidden and staff, and Ada B. was merged into Ada: neither is ever listed.
	all := agentNames(t, s, ctx, agent, AgentQuery{IncludeStaff: true})
	for _, gone := range []string{"Cy Staff", "Ada B. Example"} {
		if contains(all, gone) {
			t.Errorf("%s should not be shown to an agent: %v", gone, all)
		}
	}
	if !contains(all, "Ada Example") || !contains(all, "Bo Sample") {
		t.Fatalf("the list an agent sees: %v", all)
	}
	if _, err := s.AgentContact(ctx, agent, "c3"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hidden person should not be found, got %v", err)
	}
	if _, _, err := s.LogInteraction(ctx, agent, "c3", EntryInput{Text: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an agent should not be able to write to a hidden person, got %v", err)
	}
	if _, err := s.AppendNote(ctx, agent, "c4", "x"); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "c1") {
		t.Errorf("writing to a merged-away record should point at the main one, got %v", err)
	}

	// An id that was merged away leads to the main record.
	card, err := s.AgentContact(ctx, agent, "c4")
	if err != nil || card.Person.ID != "c1" || card.AskedFor != "c4" {
		t.Fatalf("c4 should lead to c1: %+v %v", card, err)
	}
	if card.HistoryTotal != 2 || len(card.History) != 2 || card.History[0].ID != "l1" {
		t.Errorf("history: %+v", card.History)
	}
	out := asJSON(t, card)
	for _, private := range []string{"noteAdded", "merged", "photo", "invite"} {
		if strings.Contains(out, private) {
			t.Errorf("an agent's card should not carry %q: %s", private, out)
		}
	}

	// A list shows the short set of fields; one person shows every readable field.
	row, err := s.AgentSearch(ctx, agent, AgentQuery{Search: "ada"})
	if err != nil || len(row.People) != 1 {
		t.Fatalf("searching for ada: %+v %v", row, err)
	}
	if _, has := row.People[0].Fields[meta.FieldNote]; has {
		t.Error("a list should not carry the notes")
	}
	if got := str(card.Person.Fields[meta.FieldNote]); !strings.HasPrefix(got, "Likes tea") {
		t.Errorf("one person should carry the notes, got %q", got)
	}
}

func TestAFieldHeldBackFromAgents(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)
	if got := agentNames(t, s, ctx, agent, AgentQuery{Search: "bo@example.com"}); len(got) != 1 {
		t.Fatalf("before: searching by email finds %v", got)
	}
	view := "By email"
	made, err := s.AddView(ctx, Owner, ViewInput{Label: &view, Filter: json.RawMessage(`{"test":"field","field":"emails","op":"contains","value":"bo@"}`)})
	if err != nil {
		t.Fatal(err)
	}

	holdBack(t, s, ctx, meta.FieldEmails)

	// Not shown, in a list or on one person.
	card, err := s.AgentContact(ctx, agent, "c2")
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.AgentSearch(ctx, agent, AgentQuery{IncludeStaff: true})
	if err != nil {
		t.Fatal(err)
	}
	if out := asJSON(t, card) + asJSON(t, res); strings.Contains(out, "@example") {
		t.Errorf("a held-back email was shown: %s", out)
	}
	// Not findable: a search that matched on it would give it away.
	if got := agentNames(t, s, ctx, agent, AgentQuery{Search: "bo@example.com"}); len(got) != 0 {
		t.Errorf("an agent found someone by a held-back email: %v", got)
	}
	if got := agentNames(t, s, ctx, agent, AgentQuery{Search: "bo sample"}); len(got) != 1 {
		t.Errorf("searching by name should still work: %v", got)
	}
	if got := agentNames(t, s, ctx, Owner, AgentQuery{Search: "bo@example.com"}); len(got) != 1 {
		t.Errorf("the owner's own search is not narrowed: %v", got)
	}
	// Not reachable through a filter, a view or the duplicate finder.
	yes := true
	if _, err := s.AgentSearch(ctx, agent, AgentQuery{HasEmail: &yes}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("filtering on a held-back field should be refused, got %v", err)
	}
	if _, err := s.AgentSearch(ctx, agent, AgentQuery{View: made.Key}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a view on a held-back field should not be offered, got %v", err)
	}
	if _, err := s.AgentSearch(ctx, agent, AgentQuery{View: "duplicates"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("the duplicates view reads emails, so it should not be offered, got %v", err)
	}
	if _, err := s.AgentDuplicates(ctx, agent, 0, 0); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("the duplicate finder reads emails, so it should be refused, got %v", err)
	}
	schema, err := s.AgentSchema(ctx, agent)
	if err != nil {
		t.Fatal(err)
	}
	if out := asJSON(t, schema); strings.Contains(out, `"emails"`) || strings.Contains(out, made.Key) || strings.Contains(out, `"hidden"`) {
		t.Errorf("the schema should not name what is held back: %s", out)
	}
	// And not writable.
	if _, err := s.SetFields(ctx, agent, "c2", map[string]any{meta.FieldEmails: []string{"x@example.com"}}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("writing a held-back field should be refused, got %v", err)
	}

	// Sorting by a held-back field would give its order away.
	holdBack(t, s, ctx, meta.FieldCompany)
	if _, err := s.AgentSearch(ctx, agent, AgentQuery{Sort: SortCompany}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("sorting by a held-back field should be refused, got %v", err)
	}
}

func TestAnswersToAgentsAreCapped(t *testing.T) {
	s, ctx := newService(t)
	agent := Agent("helper", "tok-1", false)
	var first string
	for i := 0; i < AgentMaxPageSize+10; i++ {
		id, _, err := s.AddContact(ctx, Owner, "Pat Number"+strings.Repeat("x", i))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = id
		}
		if _, _, err := s.LogInteraction(ctx, Owner, first, EntryInput{Text: "Entry", Date: "2026-01-01"}); err != nil {
			t.Fatal(err)
		}
	}
	usual, err := s.AgentSearch(ctx, agent, AgentQuery{})
	if err != nil || len(usual.People) != AgentPageSize || usual.Total != AgentMaxPageSize+10 || usual.NextOffset != AgentPageSize {
		t.Fatalf("the usual page: %d people, total %d, next %d, %v", len(usual.People), usual.Total, usual.NextOffset, err)
	}
	most, err := s.AgentSearch(ctx, agent, AgentQuery{Limit: 100000})
	if err != nil || len(most.People) != AgentMaxPageSize {
		t.Fatalf("asking for everything gives %d people, %v", len(most.People), err)
	}
	last, err := s.AgentSearch(ctx, agent, AgentQuery{Offset: most.NextOffset, Limit: 100000})
	if err != nil || len(last.People) != 10 || last.NextOffset != 0 {
		t.Fatalf("the last page: %d people, next %d, %v", len(last.People), last.NextOffset, err)
	}
	card, err := s.AgentContact(ctx, agent, first)
	if err != nil || len(card.History) != AgentHistory || card.HistoryTotal != AgentMaxPageSize+10 {
		t.Fatalf("history with one person: %d of %d, %v", len(card.History), card.HistoryTotal, err)
	}
	entries, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{Limit: 100000})
	if err != nil || len(entries.Entries) != AgentMaxPageSize || entries.NextOffset != AgentMaxPageSize {
		t.Fatalf("history for everyone: %d entries, next %d, %v", len(entries.Entries), entries.NextOffset, err)
	}
	long := strings.Repeat("é", AgentTextMax+500)
	if _, err := s.SetMine(ctx, Owner, first, meta.FieldNote, long); err != nil {
		t.Fatal(err)
	}
	card, err = s.AgentContact(ctx, agent, first)
	if err != nil {
		t.Fatal(err)
	}
	if got := str(card.Person.Fields[meta.FieldNote]); len([]rune(got)) != AgentTextMax+len([]rune(cutMark)) || !strings.HasSuffix(got, cutMark) {
		t.Errorf("a long text should be cut and marked, got %d characters", len([]rune(got)))
	}
}

func TestHistoryForAgents(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)
	if _, _, err := s.LogInteraction(ctx, Owner, "c2", EntryInput{Text: "Lunch", Date: "2026-04-01", Type: "meetup"}); err != nil {
		t.Fatal(err)
	}
	all, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{})
	if err != nil {
		t.Fatal(err)
	}
	// c4's copy of the coffee entry belongs to a record that was merged away, so it is not counted twice.
	if all.Total != 3 || all.Entries[0].Text != "Lunch" || all.Entries[0].Name != "Bo Sample" {
		t.Fatalf("everyone's history: %+v", all)
	}
	since, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{Since: "2026-03-01", Type: "Call"})
	if err != nil || since.Total != 1 || since.Entries[0].ID != "l1" {
		t.Fatalf("calls since March: %+v %v", since, err)
	}
	one, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{ContactID: "c4"})
	if err != nil || one.Total != 2 || one.Entries[0].ContactID != "c1" {
		t.Fatalf("history asked for by a merged-away id: %+v %v", one, err)
	}
	if _, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{Since: "March"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a date that is not a date should be refused, got %v", err)
	}
	if _, err := s.AgentInteractions(ctx, agent, AgentHistoryQuery{ContactID: "c3"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a hidden person's history should not be found, got %v", err)
	}
}

func TestChangesAnAgentMakesInOneGo(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)

	// Notes are added to, never replaced.
	if _, err := s.AppendNote(ctx, agent, "c1", "  Prefers mornings  "); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, s, ctx, "c1").Str(meta.FieldNote); got != "Likes tea\n\n[From Ada B. Example] Met at a meetup\nPrefers mornings" {
		t.Errorf("the note after adding: %q", got)
	}
	if _, err := s.AppendNote(ctx, agent, "c1", "   "); !errors.Is(err, ErrInvalid) {
		t.Errorf("an empty note should be refused, got %v", err)
	}

	// Several fields at once: all or nothing.
	before := mustGet(t, s, ctx, "c2")
	_, err := s.SetFields(ctx, agent, "c2", map[string]any{meta.FieldCompany: "New Co", meta.FieldCloseness: "no such level"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("a choice that does not exist should be refused, got %v", err)
	}
	if got := mustGet(t, s, ctx, "c2"); got.Str(meta.FieldCompany) != before.Str(meta.FieldCompany) {
		t.Errorf("a refused change left something behind: company is %q", got.Str(meta.FieldCompany))
	}
	changes, err := s.SetFields(ctx, agent, "c2", map[string]any{meta.FieldCompany: "New Co", meta.FieldCloseness: "warm", meta.FieldChannels: []any{"email"}})
	if err != nil || len(changes) != 3 {
		t.Fatalf("three fields: %v %v", changes, err)
	}
	bo := mustGet(t, s, ctx, "c2")
	if bo.Str(meta.FieldCompany) != "New Co" || bo.Str(meta.FieldCloseness) != "warm" || !contains(bo.List(meta.FieldChannels), "email") {
		t.Errorf("after the change: %+v", bo.Fields)
	}
	if _, err := s.SetFields(ctx, agent, "c2", map[string]any{meta.FieldNote: "wiped"}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("replacing the notes should be refused, got %v", err)
	}
	if _, err := s.SetFields(ctx, agent, "c2", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("no fields should be refused, got %v", err)
	}

	// A new person with what is known about them. A bad field means no person either.
	counts, _ := s.Counts(ctx)
	if _, _, err := s.AddContactWith(ctx, agent, "Fay Newcomer", map[string]any{"no_such_field": "x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unknown field should be refused, got %v", err)
	}
	if after, _ := s.Counts(ctx); after.Contacts != counts.Contacts {
		t.Error("a refused add left a person behind")
	}
	if _, _, err := s.AddContactWith(ctx, agent, "  ", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("a person with no name should be refused, got %v", err)
	}
	id, made, err := s.AddContactWith(ctx, agent, "Fay Newcomer", map[string]any{meta.FieldEmails: []any{"fay@example.com"}, meta.FieldCloseness: "warm"})
	if err != nil || len(made) != 3 {
		t.Fatalf("adding Fay: %v %v", made, err)
	}
	fay := mustGet(t, s, ctx, id)
	if fay.Name() != "Fay Newcomer" || !contains(fay.List(meta.FieldEmails), "fay@example.com") || fay.Str(meta.FieldCloseness) != "warm" {
		t.Errorf("Fay: %+v", fay.Fields)
	}
}

func TestWhatAgentsChangedInPlainWords(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldCloseness, "trusted"); err != nil {
		t.Fatal(err)
	}
	logged, _, err := s.LogInteraction(ctx, agent, "c2", EntryInput{Text: "Talked   about\nthe launch", Date: "2026-05-05", Type: "call"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateInteraction(ctx, agent, "c2", logged.ID, EntryInput{Text: "Talked about the relaunch", Date: "2026-05-05", Type: "call"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AppendNote(ctx, agent, "c2", "Wants a demo"); err != nil {
		t.Fatal(err)
	}
	set, err := s.SetFields(ctx, agent, "c2", map[string]any{meta.FieldCloseness: "warm", meta.FieldRole: "Director"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Undo(ctx, agent, set[1]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveInteraction(ctx, agent, "c2", logged.ID); err != nil {
		t.Fatal(err)
	}
	id, _, err := s.AddContactWith(ctx, agent, "Gil Added", nil)
	if err != nil {
		t.Fatal(err)
	}

	acts, err := s.AgentActivity(ctx, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, a := range acts {
		if a.Token != "helper" || a.TokenID != "tok-1" {
			t.Errorf("activity should name the token: %+v", a)
		}
		got = append(got, a.What)
	}
	want := []string{
		"Added this person",
		`Removed the history entry: Call on 2026-05-05: "Talked about the relaunch"`,
		"Took back one of its own changes",
		`Set How close you are to "Warm". It was "Trusted"`,
		"Changed Role / headline",
		`Added to the notes: "Wants a demo"`,
		`Corrected a history entry. It now reads: Call on 2026-05-05: "Talked about the relaunch"`,
		`Logged: Call on 2026-05-05: "Talked about the launch"`,
	}
	same(t, "what agents changed, newest first", got, want)
	if acts[0].Contact != "Gil Added" || acts[0].ContactID != id || !acts[0].CanUndo {
		t.Errorf("the newest row: %+v", acts[0])
	}
	if !acts[3].Undone || acts[3].CanUndo || acts[2].CanUndo {
		t.Errorf("an undone change, and the undo itself, cannot be undone again: %+v %+v", acts[3], acts[2])
	}
	// The owner may take back what an agent did.
	if _, err := s.Undo(ctx, Owner, acts[0].ID); err != nil {
		t.Fatal(err)
	}
	older, err := s.AgentActivity(ctx, acts[1].ID, 2)
	if err != nil || len(older) != 2 || older[0].ID != acts[2].ID {
		t.Errorf("paging below a row: %+v %v", older, err)
	}
}
