package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestOpenNeverCreatesADatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	_, err := Open(context.Background(), path)
	if !errors.Is(err, ErrNoDatabase) {
		t.Fatalf("Open on a missing file: got %v, want ErrNoDatabase", err)
	}
	if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("Open left a file behind: %v", statErr)
	}
}

func TestCreateThenOpen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	db, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := db.Version(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v != SchemaVersion() || v < 1 {
		t.Fatalf("version after Create = %d, want %d", v, SchemaVersion())
	}
	mode, err := db.JournalMode(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal mode = %q, want wal", mode)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("database file mode = %o, want 600", perm)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Create(ctx, path); !errors.Is(err, ErrExists) {
		t.Fatalf("Create over an existing file: got %v, want ErrExists", err)
	}
	again, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open after Create: %v", err)
	}
	defer again.Close()
	for _, table := range []string{"contact", "record", "interaction", "photo", "merge", "change",
		"contact_resolved", "membership", "vocab", "vocab_option", "field_def", "view_def", "setting", "import_run"} {
		var n int
		if err := again.Reader().QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
			t.Errorf("table %s: %v", table, err)
		}
	}
}

func TestOpenRefusesANewerDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	db, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "PRAGMA user_version = 999")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, path); err == nil {
		t.Fatal("Open accepted a database from a newer rolly")
	}
}

func TestTheReaderCannotWrite(t *testing.T) {
	ctx := context.Background()
	db, err := Create(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Reader().ExecContext(ctx, "INSERT INTO setting (key, value) VALUES ('a', 'b')"); err == nil {
		t.Fatal("the read-only handle accepted a write")
	}
}

func TestSnapshotIsACompleteCopy(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := Create(ctx, filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO setting (key, value) VALUES ('title', 'Test rolodex')")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "copy.db")
	if err := db.SnapshotTo(ctx, copyPath); err != nil {
		t.Fatal(err)
	}
	if err := db.SnapshotTo(ctx, copyPath); err == nil {
		t.Fatal("SnapshotTo overwrote an existing file")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("copy file mode = %o, want 600", perm)
		}
	}
	other, err := Open(ctx, copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	var got string
	if err := other.Reader().QueryRowContext(ctx, "SELECT value FROM setting WHERE key = 'title'").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "Test rolodex" {
		t.Fatalf("copy holds %q", got)
	}
}

func TestDataVersionMovesOnEveryCommit(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	d, err := Create(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	first, err := d.DataVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := d.DataVersion(ctx); again != first {
		t.Fatalf("the number moved with no change: %d then %d", first, again)
	}
	if err := d.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES ('x', 'y')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	after, err := d.DataVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after == first {
		t.Fatal("the number did not move after this rolly's own change")
	}
	// A second rolly with the same file open must move it too.
	other, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Close() }()
	if err := other.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE setting SET value = 'z' WHERE key = 'x'`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if final, _ := d.DataVersion(ctx); final == after {
		t.Fatal("the number did not move after another rolly's change")
	}
}
