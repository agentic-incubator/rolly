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

// Version 3 changes no table. It gives a rolodex made by an older rolly two marks and one setting
// that the pattern reports read, and leaves alone what the owner had already decided.
func TestUpgradeToVersion3FillsInWhatTheReportsNeed(t *testing.T) {
	ctx := context.Background()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 3 {
		t.Fatal("version 3 is missing")
	}
	make2 := func(t *testing.T, extra ...string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), FileName)
		raw, err := sql.Open("sqlite", dsn(path, false))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range append([]string{ms[0].sql, ms[1].sql, `PRAGMA user_version = 2`}, extra...) {
			if _, err := raw.ExecContext(ctx, stmt); err != nil {
				t.Fatal(err)
			}
		}
		if err := raw.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	seeded := make2(t,
		`INSERT INTO vocab (key, label, system) VALUES ('interaction_type', 'Kind of interaction', 1)`,
		`INSERT INTO vocab_option (vocab_key, key, label, rank) VALUES ('interaction_type', 'helped_them', 'Gave a hand', 1)`,
		`INSERT INTO vocab_option (vocab_key, key, label, rank, meaning) VALUES ('interaction_type', 'they_helped_me', 'They helped me', 2, '{"they_helped":false,"channel":"call"}')`,
		`INSERT INTO vocab_option (vocab_key, key, label, rank) VALUES ('interaction_type', 'call', 'Call', 3)`,
		`INSERT INTO setting (key, value) VALUES ('title', 'kept')`)
	db, err := Open(ctx, seeded)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	meaning := func(key string) string {
		var m string
		if err := db.Reader().QueryRowContext(ctx, `SELECT meaning FROM vocab_option WHERE vocab_key = 'interaction_type' AND key = ?`, key).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	// The mark goes by the choice's key, so a renamed choice still gets it.
	if got := meaning("helped_them"); got != `{"you_helped":true}` {
		t.Errorf("helped_them: %s", got)
	}
	// The owner had said no, and had set something else. Both are kept.
	if got := meaning("they_helped_me"); got != `{"they_helped":false,"channel":"call"}` {
		t.Errorf("they_helped_me: %s", got)
	}
	if got := meaning("call"); got != `{}` {
		t.Errorf("call: %s", got)
	}
	var days, title string
	if err := db.Reader().QueryRowContext(ctx, `SELECT value FROM setting WHERE key = 'cold_after_days'`).Scan(&days); err != nil || days != "90" {
		t.Errorf("cold_after_days: %q, %v", days, err)
	}
	if err := db.Reader().QueryRowContext(ctx, `SELECT value FROM setting WHERE key = 'title'`).Scan(&title); err != nil || title != "kept" {
		t.Errorf("the title: %q, %v", title, err)
	}

	// A database with no settings yet gets none from the upgrade: the starter set brings them.
	empty, err := Open(ctx, make2(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = empty.Close() }()
	var n int
	if err := empty.Reader().QueryRowContext(ctx, `SELECT count(*) FROM setting`).Scan(&n); err != nil || n != 0 {
		t.Errorf("an unseeded database got %d settings from the upgrade, %v", n, err)
	}
}

// Version 4 adds the table that meaning-based search keeps its vectors in, and its two settings.
func TestUpgradeToVersion4AddsTheIndexForMeaningSearch(t *testing.T) {
	ctx := context.Background()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 4 {
		t.Fatal("version 4 is missing")
	}
	make3 := func(t *testing.T, extra ...string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), FileName)
		raw, err := sql.Open("sqlite", dsn(path, false))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range append([]string{ms[0].sql, ms[1].sql, ms[2].sql, `PRAGMA user_version = 3`}, extra...) {
			if _, err := raw.ExecContext(ctx, stmt); err != nil {
				t.Fatal(err)
			}
		}
		if err := raw.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	settings := func(db *DB) map[string]string {
		t.Helper()
		rows, err := db.Reader().QueryContext(ctx, `SELECT key, value FROM setting WHERE key LIKE 'meaning_%'`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]string{}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		return out
	}

	// A rolodex in use: the settings arrive, switched off, and one already there is left alone.
	used, err := Open(ctx, make3(t,
		`INSERT INTO setting (key, value) VALUES ('title', 'kept')`,
		`INSERT INTO setting (key, value) VALUES ('meaning_model', 'chosen-before')`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = used.Close() }()
	if got := settings(used); len(got) != 2 || got["meaning_model"] != "chosen-before" || got["meaning_url"] != "http://127.0.0.1:11434/v1" {
		t.Errorf("the settings after the upgrade: %v", got)
	}
	var n int
	if err := used.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding`).Scan(&n); err != nil || n != 0 {
		t.Errorf("the new table: %d rows, %v", n, err)
	}
	// A vector belongs to a person: one for nobody is refused.
	err = used.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO embedding (contact_id, scheme, text_hash, dims, norm, vector, made_at) VALUES ('nobody', 's', 'h', 1, 1.0, x'01', 1)`)
		return err
	})
	if err == nil {
		t.Error("a vector for nobody was stored")
	}

	// A database with no set-up yet gets none here: the starter set brings its own.
	empty, err := Open(ctx, make3(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = empty.Close() }()
	if got := settings(empty); len(got) != 0 {
		t.Errorf("settings in a database with no set-up: %v", got)
	}
}

func TestUpgradeToVersion5AddsTheRemoteDoorSwitchedOff(t *testing.T) {
	ctx := context.Background()
	ms, err := migrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) < 5 {
		t.Fatal("version 5 is missing")
	}
	make4 := func(t *testing.T, extra ...string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), FileName)
		raw, err := sql.Open("sqlite", dsn(path, false))
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range append([]string{ms[0].sql, ms[1].sql, ms[2].sql, ms[3].sql, `PRAGMA user_version = 4`}, extra...) {
			if _, err := raw.ExecContext(ctx, stmt); err != nil {
				t.Fatal(err)
			}
		}
		if err := raw.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	settings := func(db *DB) map[string]string {
		t.Helper()
		rows, err := db.Reader().QueryContext(ctx, `SELECT key, value FROM setting WHERE key LIKE 'remote_%'`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]string{}
		for rows.Next() {
			var k, v string
			if err := rows.Scan(&k, &v); err != nil {
				t.Fatal(err)
			}
			out[k] = v
		}
		return out
	}

	// A rolodex in use: the door arrives switched off, with no address.
	used, err := Open(ctx, make4(t, `INSERT INTO setting (key, value) VALUES ('title', 'kept')`))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = used.Close() }()
	if v, err := used.Version(ctx); err != nil || v != len(ms) {
		t.Fatalf("the version after the upgrade: %d, %v", v, err)
	}
	if got := settings(used); len(got) != 2 || got["remote_on"] != "0" || got["remote_address"] != "" {
		t.Errorf("the settings after the upgrade: %v", got)
	}
	for _, table := range []string{"remote_client", "remote_grant", "remote_token"} {
		var n int
		if err := used.Reader().QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows, %v", table, n, err)
		}
	}
	// A token belongs to a connection, and a connection may only read, or read and write.
	for name, stmt := range map[string]string{
		"a token for no connection":  `INSERT INTO remote_token (hash, grant_id, kind, expires_at) VALUES ('h', 'nobody', 'access', 1)`,
		"a connection that may all":  `INSERT INTO remote_grant (id, client_id, name, site, scope, resource, created_at) VALUES ('g', 'c', 'n', 's', 'admin', 'r', 1)`,
		"a token of an unknown kind": `INSERT INTO remote_token (hash, grant_id, kind, expires_at) VALUES ('h', 'g', 'master', 1)`,
	} {
		err := used.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, stmt)
			return err
		})
		if err == nil {
			t.Errorf("%s was stored", name)
		}
	}

	// A database with no set-up yet gets none here: the starter set brings its own.
	empty, err := Open(ctx, make4(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = empty.Close() }()
	if got := settings(empty); len(got) != 0 {
		t.Errorf("settings in a database with no set-up: %v", got)
	}
}
