package intake

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
)

func setup(t *testing.T) (*store.DB, Folders) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	f := Folders{Photos: filepath.Join(dir, "photos"), Backups: filepath.Join(dir, "backups"), Imports: filepath.Join(dir, "imports")}
	for _, d := range []string{f.Photos, f.Backups} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	return db, f
}

func TestRunSavesABackupThenKeepsACopy(t *testing.T) {
	db, f := setup(t)
	now := time.Date(2026, 12, 18, 9, 30, 0, 0, time.UTC)
	ran := false
	do := func() (core.ImportSummary, error) {
		// The backup must be on disk before the import starts.
		if found, _ := filepath.Glob(filepath.Join(f.Backups, "rolly-backup-*.zip")); len(found) == 0 {
			t.Error("the import ran with no backup on disk")
		}
		ran = true
		return core.ImportSummary{Kind: "linkedin"}, nil
	}
	res, err := Run(context.Background(), db, f, now, "linkedin", do, Bytes("../../evil/Connections.csv", []byte("made up")))
	if err != nil || !ran {
		t.Fatalf("Run: %v (ran %v)", err, ran)
	}
	if res.Kept != filepath.Join(f.Imports, "20261218-093000-linkedin") {
		t.Errorf("the copy went to %s", res.Kept)
	}
	got, err := os.ReadFile(filepath.Join(res.Kept, "Connections.csv"))
	if err != nil || string(got) != "made up" {
		t.Errorf("the kept copy: %q, %v", got, err)
	}
	// A second import in the same second gets its own folder.
	res2, err := Run(context.Background(), db, f, now, "linkedin", do, Bytes("Connections.csv", []byte("again")))
	if err != nil || res2.Kept == res.Kept {
		t.Errorf("second import: kept in %s, %v", res2.Kept, err)
	}
}

func TestNothingIsImportedWithoutABackup(t *testing.T) {
	db, f := setup(t)
	// A backups folder that is not there: the backup cannot be saved.
	f.Backups = filepath.Join(f.Backups, "missing")
	ran := false
	_, err := Run(context.Background(), db, f, time.Now(), "photos", func() (core.ImportSummary, error) { ran = true; return core.ImportSummary{}, nil }, Bytes("p.json", nil))
	if err == nil || ran {
		t.Fatalf("the import ran without a backup (ran %v, err %v)", ran, err)
	}
}

func TestAFailedImportKeepsNoCopy(t *testing.T) {
	db, f := setup(t)
	boom := errors.New("not a connections file")
	res, err := Run(context.Background(), db, f, time.Now(), "linkedin", func() (core.ImportSummary, error) { return core.ImportSummary{}, boom }, Bytes("x.csv", []byte("x")))
	if !errors.Is(err, boom) || res.Kept != "" || res.Backup == "" {
		t.Fatalf("got err %v, kept %q, backup %q", err, res.Kept, res.Backup)
	}
	if entries, _ := os.ReadDir(f.Imports); len(entries) != 0 {
		t.Errorf("a failed import left %d folders in imports", len(entries))
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"Connections.csv": "Connections.csv", "../../etc/passwd": "passwd", `C:\Users\me\photos thumbs.json`: "photos thumbs.json",
		"..": "upload", "": "upload", "a/b/.hidden": "hidden", "né<w>.csv": "n__w_.csv",
	} {
		if got := SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}
