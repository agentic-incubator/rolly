package demo_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/demo"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
)

func filled(t *testing.T) (*core.Service, context.Context) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	photos := filepath.Join(dir, "photos")
	if err := os.Mkdir(photos, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	s := core.New(db, photos)
	if err := demo.Fill(ctx, s, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return s, ctx
}

func TestFillMakesARolodexWithEveryKindOfPerson(t *testing.T) {
	s, ctx := filled(t)
	count := func(view string) int {
		t.Helper()
		res, err := s.List(ctx, core.ListQuery{View: view, Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		return res.Total
	}
	for view, want := range map[string]int{"everyone": 81, "duplicates": 4, "hidden": 1, "edited": 2, "invite_ready": 8, "invited": 1, "opted_in": 1, "warm": 10} {
		if got := count(view); got != want {
			t.Errorf("the view %q holds %d people, want %d", view, got, want)
		}
	}
	res, err := s.List(ctx, core.ListQuery{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if res.Stats.People != 82 || res.Stats.MultiCore != 4 {
		t.Errorf("counters: %+v", res.Stats)
	}
	card, err := s.Card(ctx, "d15")
	if err != nil {
		t.Fatal(err)
	}
	if len(card.Contact.Merged) != 1 || card.Contact.Photo == nil || card.Contact.Photo.Origin != "mine" {
		t.Errorf("the merged person: %d receipts, photo %+v", len(card.Contact.Merged), card.Contact.Photo)
	}
}

// Every address in the made-up set must be at a domain reserved for examples, so nobody real can be
// in it by accident.
func TestEveryAddressIsAtAnExampleDomain(t *testing.T) {
	s, ctx := filled(t)
	book, err := s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	at := regexp.MustCompile(`[A-Za-z0-9._%+-]+@([A-Za-z0-9.-]+)`)
	site := regexp.MustCompile(`https?://([A-Za-z0-9.-]+)`)
	for _, sheet := range book.Sheets {
		for _, row := range sheet.Rows {
			for _, cell := range row {
				text, _ := cell.(string)
				for _, m := range at.FindAllStringSubmatch(text, -1) {
					if d := m[1]; d != "example.com" && d != "example.org" && d != "example.net" {
						t.Errorf("an address at %s is in the made-up set", d)
					}
				}
				for _, m := range site.FindAllStringSubmatch(text, -1) {
					if d := strings.TrimPrefix(m[1], "www."); d != "example.com" && d != "linkedin.com" {
						t.Errorf("a link to %s is in the made-up set", d)
					}
				}
			}
		}
	}
}

// The practice rolodex gives every pattern report something to show, whatever day it is made.
func TestFillGivesEveryReportSomethingToShow(t *testing.T) {
	s, ctx := filled(t)
	for _, info := range core.Reports() {
		r, err := s.Report(ctx, core.Owner, info.Key, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Rows) == 0 {
			t.Errorf("%q is empty: %s", info.Title, r.Note)
		}
	}
	lines := func(key string) string {
		t.Helper()
		r, err := s.Report(ctx, core.Owner, key, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, row := range r.Rows {
			b.WriteString(strings.Join(row.Cells, " | ") + "\n")
		}
		return b.String()
	}
	for key, want := range map[string][]string{
		core.ReportCold:    {"Finn Almond | Close | ", " | 140 | WhatsApp"},
		core.ReportRhythm:  {"Cara Almond | 14 days | ", " | 58 | 44 days | Call"},
		core.ReportBalance: {"Ines Almond | 3 | 1 | You gave 2 more", "Lux Almond | 0 | 2 | They gave 2 more"},
		core.ReportShared:  {"Company | Almond Partners | 4 | "},
	} {
		got := lines(key)
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Errorf("%s: missing %q in\n%s", key, part, got)
			}
		}
	}
	if strings.Contains(lines(core.ReportCold), "Cara Almond") {
		t.Error("Cara was reached eight weeks ago, which is not yet cold")
	}
}
