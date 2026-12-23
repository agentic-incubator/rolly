package datadir

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// testEnv is a made-up world: a home folder and a working folder, both inside the test's own
// temporary folder.
func testEnv(t *testing.T, vars map[string]string) Env {
	t.Helper()
	root := t.TempDir()
	// macOS reports its temporary folder through a symlink; git answers with the real path.
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	home, cwd := filepath.Join(root, "home"), filepath.Join(root, "work")
	for _, d := range []string{home, cwd} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return Env{Getenv: func(k string) string { return vars[k] }, Home: home, Cwd: cwd}
}

func TestResolveOrder(t *testing.T) {
	vars := map[string]string{}
	e := testEnv(t, vars)
	fromFlag, fromEnv, fromFile := filepath.Join(e.Cwd, "flag"), filepath.Join(e.Cwd, "env"), filepath.Join(e.Cwd, "file")
	for _, d := range []string{fromFlag, fromEnv, fromFile} {
		if _, err := MakeLayout(d); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Resolve(e, ""); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("with nothing set: got %v, want ErrNotConfigured", err)
	}

	if err := WriteConfig(e.ConfigPath(), Config{DataDir: fromFile}); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(e, "")
	if err != nil || got.Dir != fromFile {
		t.Fatalf("settings file: got %q, %v", got.Dir, err)
	}
	if !strings.Contains(got.From, "settings file") {
		t.Errorf("From = %q", got.From)
	}

	vars["ROLLY_DATA_DIR"] = fromEnv
	if got, err = Resolve(e, ""); err != nil || got.Dir != fromEnv {
		t.Fatalf("environment beats the settings file: got %q, %v", got.Dir, err)
	}

	// A relative flag is read from the folder rolly was started in.
	if got, err = Resolve(e, "flag"); err != nil || got.Dir != fromFlag {
		t.Fatalf("flag beats the environment: got %q, %v", got.Dir, err)
	}
}

func TestResolveFailsLoudly(t *testing.T) {
	vars := map[string]string{}
	e := testEnv(t, vars)

	_, err := Resolve(e, filepath.Join(e.Cwd, "missing"))
	if err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("a missing folder: got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(e.Cwd, "missing")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatal("Resolve created the folder")
	}

	// A relative data_dir in the settings file is refused: it would mean a different folder for
	// every program that reads it.
	path := e.ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`data_dir = ".rolly"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(e, ""); err == nil || !strings.Contains(err.Error(), "full path") {
		t.Fatalf("a relative data_dir: got %v", err)
	}
	if err := WriteConfig(path, Config{DataDir: ".rolly"}); err == nil {
		t.Fatal("WriteConfig accepted a relative path")
	}
}

func TestConfigPath(t *testing.T) {
	vars := map[string]string{}
	e := testEnv(t, vars)
	now := filepath.Join(e.Home, ".rolly", "config.toml")
	old := filepath.Join(e.Home, ".config", "rolly", "config.toml")
	check := func(when, read, save string) {
		t.Helper()
		if got := e.ConfigPath(); got != read {
			t.Errorf("%s: read %q, want %q", when, got, read)
		}
		if got := e.SavePath(); got != save {
			t.Errorf("%s: save %q, want %q", when, got, save)
		}
	}
	write := func(path string) {
		t.Helper()
		if err := WriteConfig(path, Config{DataDir: e.Cwd}); err != nil {
			t.Fatal(err)
		}
	}
	check("nothing yet", now, now)
	write(old)
	check("only the old file", old, now)
	write(now)
	check("both files", now, now)

	// The old file may sit under $XDG_CONFIG_HOME.
	if err := os.Remove(now); err != nil {
		t.Fatal(err)
	}
	vars["XDG_CONFIG_HOME"] = filepath.Join(e.Home, "xdg")
	xdg := filepath.Join(e.Home, "xdg", "rolly", "config.toml")
	write(xdg)
	check("the old file under XDG", xdg, now)

	vars["ROLLY_CONFIG"] = filepath.Join(e.Home, "mine.toml")
	check("ROLLY_CONFIG", vars["ROLLY_CONFIG"], vars["ROLLY_CONFIG"])

	if got, want := e.DefaultDataDir(), filepath.Join(e.Home, ".rolly", "data", "contacts"); got != want {
		t.Errorf("default data folder %q, want %q", got, want)
	}
}

func TestGitCheck(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	e := testEnv(t, nil)
	dir := filepath.Join(e.Cwd, HomeName)
	if _, err := MakeLayout(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rolly.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(want GitState, when string) {
		t.Helper()
		got, err := GitCheck(dir)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		if got != want {
			t.Fatalf("%s: got state %d, want %d", when, got, want)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", e.Cwd}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}

	check(GitNotARepo, "outside a repository")
	git("init", "-q")
	check(GitNotIgnored, "in a repository with no ignore rule")
	if err := os.WriteFile(filepath.Join(e.Cwd, ".gitignore"), []byte("/.rolly/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(GitIgnored, "with the ignore rule")
	git("add", "-f", filepath.Join(HomeName, "rolly.db"))
	check(GitTracked, "after a forced add")
}
