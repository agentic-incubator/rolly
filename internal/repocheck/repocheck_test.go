// Package repocheck holds one test: that this repository never tracks personal data.
//
// rolly's data folder sits beside the code by default, so the repository is one careless `git add`
// away from holding other people's details. This test asks git what it tracks and fails if anything
// looks like data. It runs with the rest of the tests, locally and in CI. It never opens the data
// folder; it only reads file names from git.
package repocheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot walks up from this package to the folder that holds go.mod.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above this package")
		}
		dir = parent
	}
}

func git(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", root, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// looksLikeData reports why a tracked path is not allowed, or "".
func looksLikeData(path string) string {
	lower := strings.ToLower(path)
	base := filepath.Base(lower)
	switch {
	case lower == ".rolly" || strings.HasPrefix(lower, ".rolly/") || strings.Contains(lower, "/.rolly/"):
		return "it is inside a data folder"
	case strings.HasSuffix(base, ".db") || strings.HasSuffix(base, ".db-wal") || strings.HasSuffix(base, ".db-shm") || strings.HasSuffix(base, ".sqlite"):
		return "it is a database file"
	case strings.HasPrefix(base, "rolly-backup-"), strings.HasPrefix(base, "rolly-setup-"), strings.HasPrefix(base, "rolly-before-upgrade-"):
		return "it is a backup"
	case base == "connections.csv" || base == "photos-thumbs.json" || base == "hunter.key":
		return "it has the name of a LinkedIn or photos export"
	case strings.HasSuffix(base, ".xlsx"):
		return "it is a spreadsheet export"
	}
	return ""
}

func TestNoPersonalDataIsTracked(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := repoRoot(t)
	if out, err := git(t, root, "rev-parse", "--show-toplevel"); err != nil {
		if strings.Contains(out, "not a git repository") {
			t.Skip("this copy of the code is not a git repository")
		}
		t.Fatalf("git: %v %s", err, out)
	}
	tracked, err := git(t, root, "ls-files", "-z")
	if err != nil {
		t.Fatalf("git ls-files: %v %s", err, tracked)
	}
	for _, path := range strings.Split(tracked, "\x00") {
		if why := looksLikeData(path); why != "" {
			t.Errorf("%s is tracked by git, and %s. Take it out with: git rm --cached %q", path, why, path)
		}
	}
	// The ignore rule itself must still be in force.
	for _, path := range []string{".rolly/rolly.db", ".rolly/photos/a.jpg", ".rolly/backups/rolly-backup-1.zip", "rolly.db", "rolly.db-wal"} {
		if out, err := git(t, root, "check-ignore", "-q", path); err != nil {
			t.Errorf("git does not ignore %s, so a commit could pick it up. Check .gitignore. %s", path, out)
		}
	}
}

func TestLooksLikeData(t *testing.T) {
	for _, path := range []string{".rolly/rolly.db", "x/.rolly/photos/a.jpg", "notes/Connections.csv", "a/rolly.db-wal", "old.sqlite", "rolly-backup-20261218-093000.zip", "notes/rolly-setup-2026-12-18.json", "out/export.xlsx", "photos-thumbs.json", "x/hunter.key"} {
		if looksLikeData(path) == "" {
			t.Errorf("%s should be caught", path)
		}
	}
	for _, path := range []string{"internal/store/store.go", "internal/pagerules/testdata/page_golden.json", "docs/adr/ADR-004-data-folder-configurable.md", ".gitignore", "internal/store/migrations/0001_init.sql", "internal/core/metafile.go", "docs/rolly-setup.md"} {
		if why := looksLikeData(path); why != "" {
			t.Errorf("%s should be allowed, but: %s", path, why)
		}
	}
}
