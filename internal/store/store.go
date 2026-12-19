// Package store opens rolly's SQLite database and keeps its tables up to date.
//
// The pattern is sully's (github.com/agentic-incubator/sully, MIT): one handle that writes, one that
// only reads, write-ahead mode so the web app and an agent can use the file at the same time, and a
// version number in PRAGMA user_version. One thing differs on purpose: Open never creates a database.
// Only Create does, and only `rolly init` calls it. A missing file is an error, never a fresh start.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the pure-Go SQLite driver
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// BackupsDir is the folder, beside the database, where backups go. The copy made before an upgrade
// goes there too.
const BackupsDir = "backups"

// FileName is the database's name inside the data folder.
const FileName = "rolly.db"

// ErrNoDatabase is returned by Open when the file is not there.
var ErrNoDatabase = errors.New("there is no rolly database here")

// ErrExists is returned by Create when the file is already there.
var ErrExists = errors.New("a rolly database is already here")

// DB is rolly's database.
type DB struct {
	path string
	rw   *sql.DB
	ro   *sql.DB

	watchMu sync.Mutex
	watch   *sql.Conn // one read-only connection kept for DataVersion

	upgradedFrom int    // the version the file had before this Open upgraded it; 0 when it did not
	upgradeCopy  string // the copy of the database made just before that upgrade
}

// Upgraded reports whether opening the database upgraded it. from is the version the file had, and
// copyPath is the copy rolly saved just before changing anything. from is 0 when nothing was upgraded.
func (d *DB) Upgraded() (from int, copyPath string) { return d.upgradedFrom, d.upgradeCopy }

// How long, in milliseconds, a statement waits for a lock another rolly holds before it fails.
const (
	writerWaitMS = 30000
	readerWaitMS = 5000
)

// Create makes a new, empty database at path and brings it to the current version. The folder must
// exist already. It fails if a file is already there.
func Create(ctx context.Context, path string) (*DB, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("%w: %s", ErrExists, path)
		}
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return open(ctx, path)
}

// Open opens an existing database for reading and writing, and upgrades it if this rolly is newer.
// It never creates one: a missing file is ErrNoDatabase.
func Open(ctx context.Context, path string) (*DB, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %s", ErrNoDatabase, path)
		}
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder, not a database file", path)
	}
	return open(ctx, path)
}

func open(ctx context.Context, path string) (*DB, error) {
	rw, err := sql.Open("sqlite", dsn(path, false))
	if err != nil {
		return nil, err
	}
	rw.SetMaxOpenConns(1) // one writer; SQLite allows no more
	d := &DB{path: path, rw: rw}
	if err := d.migrate(ctx); err != nil {
		_ = rw.Close()
		return nil, fmt.Errorf("prepare the database at %s: %w", path, err)
	}
	// The file holds other people's details: only the owner may read it.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = rw.Close()
		return nil, err
	}
	ro, err := sql.Open("sqlite", dsn(path, true))
	if err != nil {
		_ = rw.Close()
		return nil, err
	}
	d.ro = ro
	return d, nil
}

// Path returns the file the database lives in.
func (d *DB) Path() string { return d.path }

// Reader returns the read-only handle.
func (d *DB) Reader() *sql.DB { return d.ro }

// Close closes both handles.
func (d *DB) Close() error {
	var first error
	d.watchMu.Lock()
	if d.watch != nil {
		first = d.watch.Close()
		d.watch = nil
	}
	d.watchMu.Unlock()
	for _, h := range []*sql.DB{d.ro, d.rw} {
		if h == nil {
			continue
		}
		if err := h.Close(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Write runs fn inside one write transaction. The transaction takes the write lock when it begins, so
// two rollys (the web app and an agent's server) wait for each other instead of failing.
func (d *DB) Write(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := d.rw.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// DataVersion returns a number that changes whenever anything commits a change to the database: this
// rolly, or another one that has the same file open (the web app and an agent's server share it). The
// number means nothing on its own; compare it with the last one you saw.
//
// It is SQLite's PRAGMA data_version, which is counted per connection, so one connection is kept for
// it.
func (d *DB) DataVersion(ctx context.Context) (int64, error) {
	d.watchMu.Lock()
	defer d.watchMu.Unlock()
	if d.watch == nil {
		c, err := d.ro.Conn(ctx)
		if err != nil {
			return 0, err
		}
		d.watch = c
	}
	var v int64
	if err := d.watch.QueryRowContext(ctx, "PRAGMA data_version").Scan(&v); err != nil {
		// Drop the connection so the next call starts afresh. Its numbers will differ, which
		// callers read as "something changed": the safe answer.
		_ = d.watch.Close()
		d.watch = nil
		return 0, err
	}
	return v, nil
}

// Version returns the schema version stored in the file.
func (d *DB) Version(ctx context.Context) (int, error) {
	var v int
	err := d.ro.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// JournalMode returns SQLite's journal mode for the file ("wal" when all is well).
func (d *DB) JournalMode(ctx context.Context) (string, error) {
	var m string
	err := d.rw.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&m)
	return m, err
}

// SnapshotTo writes a complete, consistent copy of the database to path, which must not exist. The
// copy is made readable by the owner only before any data is written to it.
func (d *DB) SnapshotTo(ctx context.Context, path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// VACUUM INTO accepts a file that exists and is empty.
	if _, err := d.rw.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		_ = os.Remove(path)
		return err
	}
	return os.Chmod(path, 0o600)
}

func dsn(path string, readOnly bool) string {
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	if readOnly {
		q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", readerWaitMS))
		q.Set("mode", "ro")
		q.Add("_pragma", "query_only(1)")
	} else {
		q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", writerWaitMS))
		q.Set("_txlock", "immediate")
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
		// Overwrite removed rows with zeros, so a removed note leaves no readable trace in the file.
		q.Add("_pragma", "secure_delete(1)")
	}
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + q.Encode()
}

type migration struct {
	version int
	name    string
	sql     string
}

// migrations returns the upgrade steps in order. A file is named NNNN_what.sql and brings the
// database to version NNNN.
func migrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	var out []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v < 1 {
			return nil, fmt.Errorf("migration file %q is not named NNNN_what.sql", e.Name())
		}
		body, err := fs.ReadFile(migrationFiles, filepath.ToSlash(filepath.Join("migrations", e.Name())))
		if err != nil {
			return nil, err
		}
		out = append(out, migration{version: v, name: e.Name(), sql: string(body)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].version < out[j].version })
	for i, m := range out {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %q is out of sequence: expected version %d", m.name, i+1)
		}
	}
	return out, nil
}

// SchemaVersion is the version this rolly brings a database to.
func SchemaVersion() int {
	ms, err := migrations()
	if err != nil {
		panic(err) // the files are built into the program; a bad name is a programming error
	}
	return len(ms)
}

func (d *DB) migrate(ctx context.Context) error {
	ms, err := migrations()
	if err != nil {
		return err
	}
	var v int
	if err := d.rw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > len(ms) {
		return fmt.Errorf("the database was written by a newer rolly (version %d, this rolly knows %d). Use that newer rolly, or put back a backup made by this one", v, len(ms))
	}
	// A database that already holds data is copied before it is changed. No copy, no upgrade.
	if v > 0 && v < len(ms) {
		dir := filepath.Join(filepath.Dir(d.path), BackupsDir)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("make the folder for the copy that comes before an upgrade: %w", err)
		}
		copyPath := filepath.Join(dir, fmt.Sprintf("rolly-before-upgrade-v%d-%s.db", v, time.Now().Format("20060102-150405.000")))
		if err := d.SnapshotTo(ctx, copyPath); err != nil {
			return fmt.Errorf("copy the database before upgrading it (nothing was changed): %w", err)
		}
		d.upgradedFrom, d.upgradeCopy = v, copyPath
	}
	for _, m := range ms[v:] {
		err := d.Write(ctx, func(tx *sql.Tx) error {
			// Look again under the write lock: another rolly may have upgraded the file meanwhile.
			var now int
			if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&now); err != nil {
				return err
			}
			if now >= m.version {
				return nil
			}
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version))
			return err
		})
		if err != nil {
			return fmt.Errorf("upgrade step %s: %w", m.name, err)
		}
	}
	return nil
}
