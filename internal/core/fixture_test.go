package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/pagerules"
	"github.com/agentic-incubator/rolly/internal/store"
)

// Everyone in these tests is made up.

// newService returns a rulebook on a fresh database in a temporary folder, with the starter metadata
// and a clock that moves on one second each time it is read.
func newService(t *testing.T) (*Service, context.Context) {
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
	s := New(db, photos)
	clock := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { clock = clock.Add(time.Second); return clock }
	s.Zone = time.UTC
	return s, ctx
}

func pngBytes(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < 16; i++ {
		img.Set(i%4, i/4, color.RGBA{R: shade, G: 80, B: 120, A: 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func photoURL(mime string, data []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

// The LinkedIn rows of the fixture. dee is on LinkedIn only, so the page gives her an id made from
// her profile link.
var (
	liAda = pagerules.Row{"n": "Ada Example", "u": "https://www.linkedin.com/in/ada-example/", "e": "ada.li@example.com", "c": "LinkedIn Co", "r": "Chief Example", "d": "2025-03-04", "q": "x"}
	liDee = pagerules.Row{"n": "Dee Onlylinked", "u": "https://www.linkedin.com/in/dee-onlylinked/", "c": "Solo LLC", "d": "2024-11-02", "h": "Builder of things"}
	liCy  = pagerules.Row{"n": "Cy Staff", "e": "cy@example.com"}
)

const fixtureContacts = `[
 {"id":"c1","n":"Ada Example","e":["ada@example.com"],"x":["Ada.Alt@example.org"],"c":"Example Co","r":null,"l":"Springfield",
  "k":["https://www.linkedin.com/in/ada-example/"],"d":"ada#1","s":null,"v":["Posted in the forum"],"m":[],"w":2,
  "p":[["Course One","Spring",["forum","roster"],4,"2026-01-10"]]},
 {"id":"c2","n":"Dr. Bo Sample, PhD","e":[],"x":[],"c":null,"r":"Engineer","l":"Shelbyville","k":[],"d":null,"s":null,"v":[],"m":["Bo S."],"w":3,
  "p":[["Course One","Fall",["roster"],0,null],["Course Two",null,["roster"],0,null]]},
 {"id":"c3","n":"Cy Staff","e":["cy@example.com"],"s":"Course One","w":2,"p":[["Course One",null,["roster"],0,null]]},
 {"id":"c4","n":"Ada B. Example","e":["Ada.B@example.net"],"c":null,"r":"Founder","w":1,"k":["https://example.com/ada"],"v":["Replied to a post"],
  "p":[["Course One","Spring",["chat"],9,"2026-02-01"],["Course Two","Winter",["roster"],0,null]]}
]`

// fixtureMarks is the owner's marks as the page would hold them after merging c4 into c1: c1 already
// carries what the merge added, and a receipt that says so.
func fixtureMarks(t *testing.T) string {
	t.Helper()
	marks := map[string]any{
		"c1": map[string]any{
			"status": "Replied", "channels": []string{"Email", "Call", "In person"}, "close": "Close",
			"note": "Likes tea\n\n[From Ada B. Example] Met at a meetup",
			"log": []any{
				map[string]any{"id": "l1", "date": "2026-03-01", "type": "Call", "text": "Caught up", "at": 1770000000000},
				map[string]any{"id": "l2", "date": "2026-02-02", "type": "Meetup", "text": "Coffee", "at": 1769000000000, "from": "c4"},
			},
			"merged": []any{map[string]any{"id": "c4", "name": "Ada B. Example", "at": 1771000000000, "addedLogIds": []string{"l2"},
				"noteAdded": "\n\n[From Ada B. Example] Met at a meetup", "channelsAdded": []string{"In person"},
				"closeBefore": "Warm", "closeAfter": "Close", "statusBefore": "Replied", "photoAdded": false}},
			"updatedAt": 1771000000000, "name": "Ada Example",
		},
		"c2": map[string]any{"edit": map[string]any{"n": "Bo Sample", "e": []string{"bo@example.com"}, "r": nil, "c": "Sample Inc", "k": []string{},
			"p": []any{map[string]any{"name": "Course One", "cohort": "Fall", "where": []string{"roster"}, "posts": 0, "last": nil},
				[]any{"Brand New Group", "2026", []string{"added by you"}, 0, nil}}}},
		"c4": map[string]any{"mergedInto": "c1", "note": "Met at a meetup", "close": "Close", "channels": []string{"In person"},
			"log": []any{map[string]any{"id": "l2", "date": "2026-02-02", "type": "Meetup", "text": "Coffee", "at": 1769000000000}}},
		"u1abc": map[string]any{"edit": map[string]any{"isNew": true, "n": "Eve Handmade", "e": []string{"eve@example.com"}, "p": []any{}},
			"close": "Trusted", "photo": photoURL("image/png", pngBytes(t, 10))},
		"gone9":             map[string]any{"note": "about someone who is no longer in the list"},
		pagerules.ID(liDee): map[string]any{"note": "From LinkedIn", "status": "Some New Status"},
		"c3":                map[string]any{"hidden": true},
	}
	raw, err := json.Marshal(marks)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// writeExport writes an export folder and reads it back the way the importer does.
func writeExport(t *testing.T, files map[string]string) *pagedata.Export {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exp, err := pagedata.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return exp
}

func fixtureFiles(t *testing.T) map[string]string {
	t.Helper()
	linkedin, err := json.Marshal([]any{map[string]any{"n": 0, "rows": []pagerules.Row{liAda, liDee, liCy}}})
	if err != nil {
		t.Fatal(err)
	}
	photos, err := json.Marshal([]any{map[string]any{"n": 0, "items": []any{
		map[string]string{"s": "dee-onlylinked", "u": photoURL("image/jpeg", jpegBytes(t))},
		map[string]string{"s": "u1abc", "u": photoURL("image/png", pngBytes(t, 200))},
		map[string]string{"s": "nobody", "u": "data:text/html;base64,PGI+"},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		pagedata.ContactsFile: fixtureContacts,
		pagedata.MarksFile:    fixtureMarks(t),
		pagedata.LinkedInFile: string(linkedin),
		pagedata.PhotosFile:   string(photos),
	}
}

// imported returns a rulebook with the fixture imported.
func imported(t *testing.T) (*Service, context.Context) {
	t.Helper()
	s, ctx := newService(t)
	if _, err := s.ImportPage(ctx, writeExport(t, fixtureFiles(t)), MarksFirst); err != nil {
		t.Fatal(err)
	}
	return s, ctx
}

func mustGet(t *testing.T, s *Service, ctx context.Context, id string) *Contact {
	t.Helper()
	c, err := s.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get(%s): %v", id, err)
	}
	return c
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !sameJSON(got, want) {
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		t.Errorf("%s:\n got %s\nwant %s", what, g, w)
	}
}
