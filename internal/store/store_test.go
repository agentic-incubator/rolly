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

// An upgrade changes the owner's file, so a copy is saved first, and the copy is the file as it was.
func TestAnUpgradeCopiesTheDatabaseFirst(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)

	// A version 1 database, made the way version 1 of rolly made it, holding one row.
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 2 {
		t.Skip("there is only one schema version, so there is nothing to upgrade from")
	}
	raw, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{ms[0].sql, `PRAGMA user_version = 1`, `INSERT INTO setting (key, value) VALUES ('title', 'kept')`} {
		if _, err := raw.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if v, _ := db.Version(ctx); v != SchemaVersion() {
		t.Fatalf("after Open the file is version %d, want %d", v, SchemaVersion())
	}
	from, copyPath := db.Upgraded()
	if from != 1 || copyPath == "" {
		t.Fatalf("Upgraded() = %d, %q; want 1 and the copy's path", from, copyPath)
	}
	if filepath.Dir(copyPath) != filepath.Join(dir, BackupsDir) {
		t.Errorf("the copy went to %s, want the backups folder", copyPath)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(copyPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("the copy's permissions are %v, want only the owner", info.Mode().Perm())
		}
	}
	old, err := sql.Open("sqlite", dsn(copyPath, true))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = old.Close() }()
	var v int
	var title string
	if err := old.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	if err := old.QueryRowContext(ctx, `SELECT value FROM setting WHERE key = 'title'`).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if v != 1 || title != "kept" {
		t.Errorf("the copy is version %d with title %q, want version 1 and the row that was there", v, title)
	}
	// The upgraded file has what version 2 added, and still has the row.
	if _, err := db.Reader().ExecContext(ctx, `SELECT id FROM token LIMIT 1`); err != nil {
		t.Errorf("the upgraded file has no token table: %v", err)
	}

	// Opening again upgrades nothing and copies nothing.
	_ = db.Close()
	again, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = again.Close() }()
	if from, copyPath := again.Upgraded(); from != 0 || copyPath != "" {
		t.Errorf("a second Open says it upgraded: %d, %q", from, copyPath)
	}
	entries, err := os.ReadDir(filepath.Join(dir, BackupsDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the backups folder holds %d files, want the one copy", len(entries))
	}
}

// A brand new database has nothing to lose, so no copy is made.
func TestANewDatabaseMakesNoCopy(t *testing.T) {
	dir := t.TempDir()
	db, err := Create(context.Background(), filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if from, copyPath := db.Upgraded(); from != 0 || copyPath != "" {
		t.Errorf("a new database says it was upgraded: %d, %q", from, copyPath)
	}
	if _, err := os.Stat(filepath.Join(dir, BackupsDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a new database made a backups folder: %v", err)
	}
}
