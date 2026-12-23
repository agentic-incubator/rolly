// Package datadir finds rolly's data folder: the one place that holds the database, the photos, the
// imported files and the backups. See docs/adr/ADR-004-data-folder-configurable.md and
// docs/adr/ADR-009-rolly-folder-and-collections.md.
//
// The folder is looked up in this order, and the first answer wins:
//
//  1. the --data-dir flag
//  2. the ROLLY_DATA_DIR environment variable
//  3. data_dir in the per-user settings file
//
// If none of them names a folder, rolly stops and says so. Only `rolly init` picks a folder on its
// own (~/.rolly/data/contacts), and rolly never starts a fresh empty database: an agent started in some other folder must open the same
// database as the web app, or nothing at all.
package datadir

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/agentic-incubator/rolly/internal/store"
)

// rolly keeps everything of its own in one folder in the user's home: the settings file, the program
// the install script puts there, and a data folder for each collection of contacts (ADR-009).
const (
	HomeName          = ".rolly"
	DataName          = "data"
	DefaultCollection = "contacts"
	settingsFile      = "config.toml"
)

// The folders inside the data folder.
const (
	PhotosDir  = "photos"
	ImportsDir = "imports"
	BackupsDir = store.BackupsDir
)

// Env is what the lookup reads from the outside world. Tests fill it in by hand, so they never touch
// the real home folder.
type Env struct {
	Getenv func(string) string
	Home   string // the user's home folder
	Cwd    string // the folder rolly was started in
}

// OSEnv reads the real environment.
func OSEnv() (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, fmt.Errorf("find your home folder: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return Env{}, err
	}
	return Env{Getenv: os.Getenv, Home: home, Cwd: cwd}, nil
}

// Root is rolly's own folder, ~/.rolly.
func (e Env) Root() string { return filepath.Join(e.Home, HomeName) }

// DefaultDataDir is the folder `rolly init` uses when it is not told where.
func (e Env) DefaultDataDir() string {
	return filepath.Join(e.Root(), DataName, DefaultCollection)
}

// ConfigPath returns the per-user settings file to read: $ROLLY_CONFIG, else ~/.rolly/config.toml.
// Before ADR-009 the file was in ~/.config/rolly (or under $XDG_CONFIG_HOME); one that is still there
// is read for as long as there is no newer one.
func (e Env) ConfigPath() string {
	path := e.SavePath()
	if e.Getenv("ROLLY_CONFIG") != "" || exists(path) {
		return path
	}
	base := filepath.Join(e.Home, ".config")
	if x := e.Getenv("XDG_CONFIG_HOME"); x != "" {
		base = e.abs(x)
	}
	if old := filepath.Join(base, "rolly", settingsFile); exists(old) {
		return old
	}
	return path
}

// SavePath is where the settings file is written: $ROLLY_CONFIG, else ~/.rolly/config.toml.
func (e Env) SavePath() string {
	if p := e.Getenv("ROLLY_CONFIG"); p != "" {
		return e.abs(p)
	}
	return filepath.Join(e.Root(), settingsFile)
}

// exists is false only when there is certainly nothing at path: a file rolly cannot look at is
// still read, so that the fault is reported.
func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// Abs turns a path the user typed into a full path: a relative path starts at the folder rolly was
// run from.
func (e Env) Abs(p string) string { return e.abs(p) }

func (e Env) abs(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(e.Cwd, p)
}

// Config is the per-user settings file.
type Config struct {
	// DataDir is the full path of the data folder. It is always a full path: a relative one would
	// mean a different folder for every program that reads it.
	DataDir string `toml:"data_dir"`
}

// ReadConfig reads the settings file. A missing file is not an error: it returns an empty Config and
// false.
func ReadConfig(path string) (Config, bool, error) {
	var c Config
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Config{}, false, nil
		}
		return Config{}, false, fmt.Errorf("read the settings file %s: %w", path, err)
	}
	return c, true, nil
}

// WriteConfig writes the settings file, replacing it in one step.
func WriteConfig(path string, c Config) error {
	if !filepath.IsAbs(c.DataDir) {
		return fmt.Errorf("data_dir must be a full path, got %q", c.DataDir)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# rolly's settings for this user. `rolly init` writes this file.\n")
	buf.WriteString("# data_dir is the folder that holds your contacts. It must be a full path.\n")
	if err := toml.NewEncoder(&buf).Encode(c); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Found is a data folder and where its location came from.
type Found struct {
	Dir  string
	From string // for messages: "the --data-dir flag", "ROLLY_DATA_DIR" or "the settings file <path>"
}

// DB returns the database file inside the folder.
func (f Found) DB() string { return filepath.Join(f.Dir, store.FileName) }

// Photos returns the photos folder.
func (f Found) Photos() string { return filepath.Join(f.Dir, PhotosDir) }

// Imports returns the folder that keeps a copy of each imported file.
func (f Found) Imports() string { return filepath.Join(f.Dir, ImportsDir) }

// Backups returns the backups folder.
func (f Found) Backups() string { return filepath.Join(f.Dir, BackupsDir) }

// ErrNotConfigured is returned by Resolve when nothing names a data folder.
var ErrNotConfigured = errors.New("rolly does not know where your data folder is")

// Resolve finds the data folder. flag is the value of --data-dir, or "".
func Resolve(e Env, flag string) (Found, error) {
	var f Found
	switch {
	case flag != "":
		f = Found{Dir: e.abs(flag), From: "the --data-dir flag"}
	case e.Getenv("ROLLY_DATA_DIR") != "":
		f = Found{Dir: e.abs(e.Getenv("ROLLY_DATA_DIR")), From: "ROLLY_DATA_DIR"}
	default:
		path := e.ConfigPath()
		c, ok, err := ReadConfig(path)
		if err != nil {
			return Found{}, err
		}
		if !ok || c.DataDir == "" {
			return Found{}, fmt.Errorf("%w: no --data-dir flag, no ROLLY_DATA_DIR, and no data_dir in %s. Run `rolly init` to make a data folder", ErrNotConfigured, path)
		}
		if !filepath.IsAbs(c.DataDir) {
			return Found{}, fmt.Errorf("data_dir in %s must be a full path, but it is %q", path, c.DataDir)
		}
		f = Found{Dir: filepath.Clean(c.DataDir), From: "the settings file " + path}
	}
	info, err := os.Stat(f.Dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Found{}, fmt.Errorf("the data folder %s (from %s) does not exist. Fix where it points, or make it with: rolly init --data-dir %s", f.Dir, f.From, f.Dir)
		}
		return Found{}, err
	}
	if !info.IsDir() {
		return Found{}, fmt.Errorf("the data folder %s (from %s) is a file, not a folder", f.Dir, f.From)
	}
	return f, nil
}

// MakeLayout creates the data folder and the folders inside it, readable by the owner only.
func MakeLayout(dir string) (Found, error) {
	if !filepath.IsAbs(dir) {
		return Found{}, fmt.Errorf("the data folder must be a full path, got %q", dir)
	}
	f := Found{Dir: filepath.Clean(dir), From: "rolly init"}
	for _, d := range []string{f.Dir, f.Photos(), f.Imports(), f.Backups()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return Found{}, err
		}
		if err := os.Chmod(d, 0o700); err != nil { //nolint:gosec // G302: a folder needs the search bit; 0700 is owner only
			return Found{}, err
		}
	}
	return f, nil
}

// GitState says how git sees a folder.
type GitState int

const (
	GitNotARepo   GitState = iota // the folder is not inside a git repository (or git is not installed)
	GitIgnored                    // inside a repository, ignored, nothing tracked: the safe state
	GitNotIgnored                 // inside a repository and not ignored: a commit could pick it up
	GitTracked                    // inside a repository with files already tracked: they are in history
)

// GitCheck reports how git sees dir. rolly's data must never enter a repository's history, so
// `rolly init` and `rolly doctor` both ask.
//
// The folder may sit in a repository someone else wrote, so git is run with the settings that could
// start another program switched off (a file-watcher hook, a hooks folder). A git failure that is
// not plainly "this is not a repository" is returned as an error, never as the safe answer.
func GitCheck(dir string) (GitState, error) {
	if _, lookErr := exec.LookPath("git"); lookErr != nil {
		return GitNotARepo, nil //nolint:nilerr // no git on this computer means no repository to leak into
	}
	top, err := runGit(filepath.Dir(dir), "rev-parse", "--show-toplevel")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.Contains(string(exit.Stderr), "not a git repository") {
			return GitNotARepo, nil
		}
		return GitNotARepo, fmt.Errorf("ask git whether %s is in a repository: %w", dir, gitErr(err))
	}
	root := strings.TrimSpace(string(top))
	tracked, err := runGit(root, "ls-files", "--", dir)
	if err != nil {
		return GitNotARepo, fmt.Errorf("ask git which files it tracks under %s: %w", dir, gitErr(err))
	}
	if len(bytes.TrimSpace(tracked)) > 0 {
		return GitTracked, nil
	}
	_, err = runGit(root, "check-ignore", "-q", filepath.Join(dir, store.FileName))
	if err == nil {
		return GitIgnored, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return GitNotIgnored, nil
	}
	return GitNotARepo, fmt.Errorf("ask git whether %s is ignored: %w", dir, gitErr(err))
}

func runGit(dir string, args ...string) ([]byte, error) {
	full := append([]string{"-C", dir, "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	return cmd.Output()
}

// gitErr adds what git printed to the error.
func gitErr(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(bytes.TrimSpace(exit.Stderr)) > 0 {
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(exit.Stderr))
	}
	return err
}
