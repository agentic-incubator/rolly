package core

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// Everyone in these tests is made up. The clock stands at 2026-12-18.

// patterned makes a small rolodex with history that every report has something to say about.
func patterned(t *testing.T) (*Service, context.Context, map[string]string) {
	t.Helper()
	s, ctx := newService(t)
	ids := map[string]string{}
	add := func(name, closeness, company, place string) string {
		t.Helper()
		id, _, err := s.AddContact(ctx, Owner, name)
		if err != nil {
			t.Fatal(err)
		}
		if closeness != "" {
			if _, err := s.SetMine(ctx, Owner, id, meta.FieldCloseness, closeness); err != nil {
				t.Fatal(err)
			}
		}
		fields := map[string]any{}
		if company != "" {
			fields[meta.FieldCompany] = company
		}
		if place != "" {
			fields[meta.FieldLocation] = place
		}
		if len(fields) > 0 {
			if _, err := s.SaveEdit(ctx, Owner, id, EditPatch{Fields: fields}); err != nil {
				t.Fatal(err)
			}
		}
		ids[name] = id
		return id
	}
	log := func(id, day, kind string) Interaction {
		t.Helper()
		it, _, err := s.LogInteraction(ctx, Owner, id, EntryInput{Date: day, Type: kind, Text: "made up"})
		if err != nil {
			t.Fatal(err)
		}
		return it
	}

	ada := add("Ada Example", "warm", "Example Co", "Springfield")
	log(ada, "2026-08-01", "call")
	log(ada, "2026-08-15", "email")
	log(ada, "2026-08-29", "call")

	bo := add("Bo Sample", "close", "  example   co", "Shelbyville")
	log(bo, "2026-12-10", "call")

	add("Cy Demo", "trusted", "", "Springfield")

	di := add("Di Placeholder", "acquaintance", "", "")
	log(di, "2026-01-01", "call")

	ed := add("Ed Hidden", "warm", "Example Co", "Springfield")
	if _, err := s.SetHidden(ctx, Owner, ed, true); err != nil {
		t.Fatal(err)
	}

	fay := add("Fay Imagined", "warm", "", "")
	log(fay, "2026-12-01", "helped_them")
	log(fay, "2026-12-05", "helped_them")
	ids["fay's thanks"] = log(fay, "2026-12-08", "they_helped_me").ID

	// A second record of Ada, folded into her. Its entry counts once, under Ada.
	twin := add("Ada E.", "", "", "")
	log(twin, "2026-09-12", "linkedin")
	if _, _, err := s.Merge(ctx, Owner, ada, twin); err != nil {
		t.Fatal(err)
	}
	return s, ctx, ids
}

func report(t *testing.T, s *Service, ctx context.Context, actor Actor, key string) *Report {
	t.Helper()
	r, err := s.Report(ctx, actor, key, 0, 0)
	if err != nil {
		t.Fatalf("%s: %v", key, err)
	}
	return r
}

// table is a report's rows as lines of text, for comparing.
func table(r *Report) []string {
	out := []string{}
	for _, row := range r.Rows {
		out = append(out, strings.Join(row.Cells, " | "))
	}
	return out
}

func TestGoingCold(t *testing.T) {
	s, ctx, ids := patterned(t)

	r := report(t, s, ctx, Owner, ReportCold)
	// The closest first. Bo was reached eight days ago, Di is not warm, Ed is hidden, and Fay was
	// reached ten days ago.
	same(t, "going cold", table(r), []string{
		"Cy Demo | Trusted | Nothing logged yet |  | ",
		"Ada Example | Warm | 2026-09-12 | 97 | LinkedIn",
	})
	same(t, "the columns", r.Columns, []string{"Person", "How close", "Last logged", "Days since", "Last reached by"})
	if r.Rows[1].ID != ids["Ada Example"] || r.Total != 2 || r.Today != "2026-12-18" {
		t.Errorf("the report's frame: %+v", r)
	}
	if !strings.Contains(r.About, "90 days") {
		t.Errorf("the report should say how long a while is: %s", r.About)
	}

	// "A while" is the owner's to set.
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingColdDays: "120"}); err != nil {
		t.Fatal(err)
	}
	same(t, "going cold after 120 days", table(report(t, s, ctx, Owner, ReportCold)), []string{"Cy Demo | Trusted | Nothing logged yet |  | "})
	for _, bad := range []string{"3", "soon", "99999"} {
		if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingColdDays: bad}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q should not be taken as a number of days, got %v", bad, err)
		}
	}

	// The report reads what a level means, not what it is called.
	label, off := "Good friend", false
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabCloseness, "trusted", OptionInput{Label: &label}); err != nil {
		t.Fatal(err)
	}
	same(t, "after a rename", table(report(t, s, ctx, Owner, ReportCold)), []string{"Cy Demo | Good friend | Nothing logged yet |  | "})
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabCloseness, "trusted", OptionInput{Flags: map[string]any{meta.FlagWarm: off}}); err != nil {
		t.Fatal(err)
	}
	if r := report(t, s, ctx, Owner, ReportCold); len(r.Rows) != 0 || r.Note == "" {
		t.Errorf("a level that no longer counts as warm should leave the report: %+v", r)
	}
}

func TestAnEntryWithNoDayCountsOnTheDayItWasLogged(t *testing.T) {
	s, ctx, ids := patterned(t)
	// Imported history can lack a day. Bo's one entry then counts on the day it was logged.
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE interaction SET happened_on = '' WHERE contact_id = ?`, ids["Bo Sample"])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingColdDays: "7"}); err != nil {
		t.Fatal(err)
	}
	for _, line := range table(report(t, s, ctx, Owner, ReportCold)) {
		if strings.HasPrefix(line, "Bo Sample") {
			t.Errorf("Bo's entry was logged today, so Bo is not going cold: %s", line)
		}
	}
	same(t, "where you talk", table(report(t, s, ctx, Owner, ReportChannels))[0], "Call | 4 | 3 | 2026-12-18")
}

func TestOutOfRhythm(t *testing.T) {
	s, ctx, _ := patterned(t)
	// Ada: every 14 days, then nothing for 97. Fay: every 4 days and 10 days since, which is under
	// a week late, so she is left alone. Nobody else has three days logged.
	r := report(t, s, ctx, Owner, ReportRhythm)
	same(t, "out of rhythm", table(r), []string{"Ada Example | 14 days | 2026-09-12 | 97 | 83 days | LinkedIn"})

	empty, ectx := newService(t)
	if r := report(t, empty, ectx, Owner, ReportRhythm); len(r.Rows) != 0 || !strings.Contains(r.Note, "no pattern") {
		t.Errorf("an empty rolodex: %+v", r)
	}
}

func TestUsualGap(t *testing.T) {
	for _, c := range []struct {
		days []string
		want int
	}{
		{nil, 0},
		{[]string{"2026-01-01"}, 0},
		{[]string{"2026-01-01", "2026-01-08"}, 7},
		// One long silence does not stretch the pattern.
		{[]string{"2026-01-01", "2026-01-08", "2026-01-15", "2026-06-01"}, 7},
		{[]string{"2026-01-01", "2026-01-04", "2026-01-08"}, 4},
		// Across the day the clocks change, a day is still a day.
		{[]string{"2026-03-07", "2026-03-08", "2026-03-09"}, 1},
	} {
		if got := usualGap(c.days); got != c.want {
			t.Errorf("usualGap(%v) = %d, want %d", c.days, got, c.want)
		}
	}
}

func TestWhereYouTalk(t *testing.T) {
	s, ctx, _ := patterned(t)
	// A merged-away record's entry counts once, under the person it was merged into.
	same(t, "where you talk", table(report(t, s, ctx, Owner, ReportChannels)), []string{
		"Call | 4 | 3 | 2026-12-10",
		"Email | 1 | 1 | 2026-08-15",
		"LinkedIn | 1 | 1 | 2026-09-12",
		"A kind that names no place | 3 | 1 | 2026-12-08",
	})
}

func TestGiveAndTake(t *testing.T) {
	s, ctx, ids := patterned(t)
	same(t, "give and take", table(report(t, s, ctx, Owner, ReportBalance)), []string{"Fay Imagined | 2 | 1 | You gave 1 more"})

	// A removed entry no longer counts.
	if _, err := s.RemoveInteraction(ctx, Owner, ids["Fay Imagined"], ids["fay's thanks"]); err != nil {
		t.Fatal(err)
	}
	same(t, "after a removal", table(report(t, s, ctx, Owner, ReportBalance)), []string{"Fay Imagined | 2 | 0 | You gave 2 more"})

	// The report reads the mark on the kind, not its name.
	label := "Lent a hand"
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabType, "helped_them", OptionInput{Label: &label}); err != nil {
		t.Fatal(err)
	}
	if got := table(report(t, s, ctx, Owner, ReportBalance)); len(got) != 1 {
		t.Errorf("a renamed kind should still count: %v", got)
	}
	for _, kind := range []string{"helped_them", "they_helped_me"} {
		flag := meta.FlagYouHelped
		if kind == "they_helped_me" {
			flag = meta.FlagTheyHelped
		}
		if _, err := s.UpdateOption(ctx, Owner, meta.VocabType, kind, OptionInput{Flags: map[string]any{flag: false}}); err != nil {
			t.Fatal(err)
		}
	}
	if r := report(t, s, ctx, Owner, ReportBalance); len(r.Rows) != 0 || !strings.Contains(r.Note, "No kind of interaction is marked") {
		t.Errorf("with no kind marked, the report should say so: %+v", r)
	}
}

func TestSharedGround(t *testing.T) {
	s, ctx, _ := patterned(t)
	// Ed is hidden, so Springfield is shared by two and the company by two. Capitals and spacing
	// do not split a group.
	same(t, "shared ground", table(report(t, s, ctx, Owner, ReportShared)), []string{
		"Company | Example Co | 2 | Ada Example, Bo Sample",
		"Place | Springfield | 2 | Ada Example, Cy Demo",
	})
}

func TestReportsForAgents(t *testing.T) {
	s, ctx, ids := patterned(t)
	agent := Agent("helper", "tok-1", true)

	// A read-only agent may read every report, and never sees a hidden person in one.
	for _, info := range Reports() {
		r := report(t, s, ctx, agent, info.Key)
		if out := asJSON(t, r); strings.Contains(out, "Ed Hidden") || strings.Contains(out, ids["Ed Hidden"]) {
			t.Errorf("%s shows a hidden person: %s", info.Key, out)
		}
	}

	// Answers are capped, and say where the next page starts.
	page, err := s.Report(ctx, agent, ReportChannels, 0, 1)
	if err != nil || len(page.Rows) != 1 || page.Total != 4 || page.NextOffset != 1 {
		t.Fatalf("the first page: %+v %v", page, err)
	}
	page, err = s.Report(ctx, agent, ReportChannels, 3, 500)
	if err != nil || len(page.Rows) != 1 || page.NextOffset != 0 {
		t.Fatalf("the last page: %+v %v", page, err)
	}
	if _, err := s.Report(ctx, agent, "everything", 0, 0); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), ReportCold) {
		t.Errorf("an unknown report should name the real ones, got %v", err)
	}

	// A report built on a field the owner holds back is refused: who is in it would give the field away.
	holdBack(t, s, ctx, meta.FieldChannels)
	if _, err := s.Report(ctx, agent, ReportChannels, 0, 0); !errors.Is(err, ErrNotAllowed) || !strings.Contains(err.Error(), "Where you've talked") {
		t.Errorf("where you talk, with channels held back: %v", err)
	}
	cold := report(t, s, ctx, agent, ReportCold)
	same(t, "going cold without channels", cold.Columns, []string{"Person", "How close", "Last logged", "Days since"})
	if strings.Contains(asJSON(t, cold), "LinkedIn") || strings.Contains(asJSON(t, report(t, s, ctx, agent, ReportRhythm)), "LinkedIn") {
		t.Error("a held-back channel shows in a report")
	}
	if len(report(t, s, ctx, Owner, ReportCold).Columns) != 5 {
		t.Error("the owner still sees every column")
	}

	holdBack(t, s, ctx, meta.FieldCloseness)
	if _, err := s.Report(ctx, agent, ReportCold, 0, 0); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("going cold, with closeness held back: %v", err)
	}
	if len(report(t, s, ctx, Owner, ReportCold).Rows) != 2 {
		t.Error("the owner still gets the report")
	}

	// Shared ground leaves out the half it may not show, and says so.
	holdBack(t, s, ctx, meta.FieldCompany)
	shared := report(t, s, ctx, agent, ReportShared)
	same(t, "shared ground without companies", table(shared), []string{"Place | Springfield | 2 | Ada Example, Cy Demo"})
	if !strings.Contains(shared.Note, "company") || strings.Contains(asJSON(t, shared), "Example Co") {
		t.Errorf("shared ground should say what it left out: %+v", shared)
	}
	holdBack(t, s, ctx, meta.FieldLocation)
	if _, err := s.Report(ctx, agent, ReportShared, 0, 0); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("shared ground, with both held back: %v", err)
	}

	// With names held back, a person is shown by their id.
	holdBack(t, s, ctx, meta.FieldName)
	if out := asJSON(t, report(t, s, ctx, agent, ReportBalance)); strings.Contains(out, "Fay Imagined") || !strings.Contains(out, ids["Fay Imagined"]) {
		t.Errorf("give and take, with names held back: %s", out)
	}
}
