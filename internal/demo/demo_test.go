package demo_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pacphi/rolly/internal/core"
	"github.com/pacphi/rolly/internal/demo"
	"github.com/pacphi/rolly/internal/meta"
	"github.com/pacphi/rolly/internal/store"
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
	for view, want := range map[string]int{"everyone": 81, "duplicates": 4, "hidden": 1, "edited": 2, "invite_ready": 4, "invited": 1, "opted_in": 1, "warm": 6} {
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
