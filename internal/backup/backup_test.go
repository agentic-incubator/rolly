package backup

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/store"
)

func TestCreate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	photos := filepath.Join(dir, "photos")
	if err := os.Mkdir(photos, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"b.png": "second", "a.jpg": "first", ".photo-half": "not finished"} {
		if err := os.WriteFile(filepath.Join(photos, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dest := t.TempDir()
	at := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)

	first, err := Create(ctx, db, photos, dest, at)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(first.Path) != "rolly-backup-20261218-093000.zip" || first.Photos != 2 || first.Bytes == 0 {
		t.Errorf("first backup: %+v", first)
	}
	// A second backup in the same second gets a name of its own; nothing is overwritten.
	second, err := Create(ctx, db, photos, dest, at)
	if err != nil || filepath.Base(second.Path) != "rolly-backup-20261218-093000-2.zip" {
		t.Errorf("second backup: %+v %v", second, err)
	}

	zr, err := zip.OpenReader(first.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if len(names) != 3 || names[0] != store.FileName || names[1] != "photos/a.jpg" || names[2] != "photos/b.png" {
		t.Errorf("the backup should hold the database and the finished photos, in order: %v", names)
	}
	// The copy of the database inside the backup opens as a rolly database.
	raw, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 15)
	if _, err := raw.Read(head); err != nil || string(head) != "SQLite format 3" {
		t.Errorf("the database in the backup does not look like one: %q %v", head, err)
	}
	_ = raw.Close()

	for name, try := range map[string]func() (Result, error){
		"no backup folder":        func() (Result, error) { return Create(ctx, db, photos, filepath.Join(dest, "missing"), at) },
		"backup folder is a file": func() (Result, error) { return Create(ctx, db, photos, first.Path, at) },
		"no photos folder":        func() (Result, error) { return Create(ctx, db, filepath.Join(dir, "gone"), dest, at.Add(time.Hour)) },
	} {
		if _, err := try(); err == nil {
			t.Errorf("%s: Create should fail", name)
		}
	}
	left, _ := filepath.Glob(filepath.Join(dest, "*"))
	hidden, _ := filepath.Glob(filepath.Join(dest, ".*"))
	if len(left) != 2 || len(hidden) != 0 {
		t.Errorf("a failed backup should leave nothing behind: %v %v", left, hidden)
	}
}
