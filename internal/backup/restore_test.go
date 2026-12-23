package backup

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeZip(t *testing.T, names ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "b.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, n := range names {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(n, "/") {
			continue // a folder entry has no content
		}
		if _, err := w.Write([]byte("made up")); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(zw.Close(), f.Close()); err != nil {
		t.Fatal(err)
	}
	return p
}

func folder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(filepath.Join(dir, "photos"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func files(t *testing.T, dir string) (n int) {
	t.Helper()
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Anything a rolly backup would not hold gets the whole file refused, and nothing is written.
func TestRestoreRefusesAFileThatIsNotABackup(t *testing.T) {
	for _, bad := range []string{"../x", "photos/../x", "photos/a/b", `photos/..\x`, "photos/.x", "photos/c:x", "/etc/x", "hunter.key", "photos/"} {
		dir := folder(t)
		if _, err := Restore(makeZip(t, "rolly.db", bad), dir); err == nil {
			t.Errorf("%q was accepted", bad)
		}
		if n := files(t, filepath.Dir(dir)); n != 0 {
			t.Errorf("%q: %d files were written", bad, n)
		}
	}
	if _, err := Restore(makeZip(t, "photos/a.png"), folder(t)); err == nil {
		t.Error("a zip with no database was accepted")
	}
	if _, err := Restore(filepath.Join(t.TempDir(), "missing.zip"), folder(t)); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestRestoreNeverOverwrites(t *testing.T) {
	good := makeZip(t, "rolly.db", "photos/a.png")
	for _, there := range []string{"rolly.db", "rolly.db-wal", "photos/old.png"} {
		dir := folder(t)
		p := filepath.Join(dir, filepath.FromSlash(there))
		if err := os.WriteFile(p, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Restore(good, dir); !errors.Is(err, ErrNotEmpty) {
			t.Errorf("%s: got %v", there, err)
		}
		if b, err := os.ReadFile(p); err != nil || string(b) != "keep" || files(t, dir) != 1 {
			t.Errorf("%s: the folder changed (%q, %v)", there, b, err)
		}
	}
	dir := folder(t)
	res, err := Restore(good, dir)
	if err != nil || res.Photos != 1 || files(t, dir) != 2 {
		t.Fatalf("a good restore: %+v %v", res, err)
	}
	res.Undo(dir)
	if files(t, dir) != 0 {
		t.Error("Undo left something behind")
	}
}
