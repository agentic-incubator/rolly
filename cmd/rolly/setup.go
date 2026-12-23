package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
)

// modesMeanSomething is false on Windows, where a file's mode bits do not say who may open it (Go
// reports the same bits for every file there). doctor says so instead of guessing either way.
const modesMeanSomething = runtime.GOOS != "windows"

// gitProblem turns how git sees the data folder into what to say about it. ok is false when the
// folder could end up in a repository's history.
func gitProblem(dir string) (line string, ok bool, err error) {
	state, err := datadir.GitCheck(dir)
	if err != nil {
		return "", false, fmt.Errorf("could not ask git about %s: %w", dir, err)
	}
	switch state {
	case datadir.GitNotARepo:
		return "the data folder is not inside a git repository", true, nil
	case datadir.GitIgnored:
		return "the data folder is inside a git repository, and git ignores it", true, nil
	case datadir.GitNotIgnored:
		return "the data folder is inside a git repository that does not ignore it, so a commit could pick up your contacts. " +
			"Add a line with the folder's name to that repository's .gitignore (such as /.rolly/)", false, nil
	}
	return "files from the data folder are already tracked by git, so your contacts may be in that repository's history. " +
		"Do not push. Take them out of git (git rm -r --cached <folder>) and ignore the folder", false, nil
}

// cmdInit makes the data folder and an empty rolodex, and remembers where the folder is.
func cmdInit(ctx context.Context, a *app, args []string) error {
	if err := a.noWords("init", args); err != nil {
		return err
	}
	dir, err := initDir(a)
	if err != nil {
		return err
	}
	found, line, _, err := makeDataDir(dir)
	if err != nil {
		return err
	}

	db, err := store.Create(ctx, found.DB())
	switch {
	case errors.Is(err, store.ErrExists):
		// Already set up. Open it to be sure it is a rolodex this rolly can read, and leave it alone.
		if db, err = store.Open(ctx, found.DB()); err != nil {
			return err
		}
		a.sayUpgrade(db)
		a.out("There is already a rolodex in %s. It was left as it is.\n", found.Dir)
	case err != nil:
		return err
	default:
		if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
			_ = db.Close()
			return fmt.Errorf("set up the lists and fields: %w", err)
		}
		a.out("Made an empty rolodex in %s.\n", found.Dir)
	}
	if err := db.Close(); err != nil {
		return err
	}

	next, err := a.remember(found)
	if err != nil {
		return err
	}
	a.out("Git: %s.\nNext: `rolly doctor%s` to check it, then `rolly import%s` to bring your data in.\n", line, next, next)
	return nil
}

// makeDataDir makes the data folder and asks git about it before a single contact can land there.
// line says how git sees it. drop takes away again the empty folders this call made.
func makeDataDir(dir string) (found datadir.Found, line string, drop func(), err error) {
	// The folders that are not there yet, deepest first.
	var missing []string
	for d := dir; ; d = filepath.Dir(d) {
		if exists(d) {
			break
		}
		missing = append(missing, d)
	}
	found, err = datadir.MakeLayout(dir)
	if err != nil {
		return found, "", nil, fmt.Errorf("make the data folder %s: %w", dir, err)
	}
	drop = func() {
		if len(missing) > 0 {
			// Remove only ever deletes an empty folder.
			for _, d := range append([]string{found.Backups(), found.Imports(), found.Photos()}, missing...) {
				_ = os.Remove(d)
			}
		}
	}
	line, ok, err := gitProblem(found.Dir)
	if err == nil && !ok {
		err = fmt.Errorf("%s. Nothing was set up", line)
	}
	if err != nil {
		drop()
		return found, "", nil, err
	}
	return found, line, drop, nil
}

// remember makes found the folder that opens by default, unless it was made as a collection by
// name. The exception is the default collection itself, when there is no default yet. next is what
// to add to a following command so that it opens this folder.
func (a *app) remember(found datadir.Found) (next string, err error) {
	was, had, err := datadir.ReadConfig(a.env.ConfigPath())
	if err != nil {
		return "", err
	}
	if a.collection != "" && (a.collection != datadir.DefaultCollection || had) {
		a.out("Open it by adding --collection %s to a command. What opens without it has not changed.\n", a.collection)
		return " --collection " + a.collection, nil
	}
	if path := a.env.SavePath(); !had || was.DataDir != found.Dir {
		if err := datadir.WriteConfig(path, datadir.Config{DataDir: found.Dir}); err != nil {
			return "", fmt.Errorf("remember the folder in %s: %w", path, err)
		}
		if had && was.DataDir != "" {
			a.out("The settings file %s pointed at %s. It now points at %s.\n", path, was.DataDir, found.Dir)
		} else {
			a.out("Wrote the folder's full path to %s, so rolly finds it from anywhere.\n", path)
		}
	}
	return "", nil
}

// initDir says which folder `rolly init` sets up. Without --data-dir it keeps to the folder the
// settings file already names, and otherwise uses the default. It stops rather than leave behind a
// rolodex that someone may think is the one they are getting.
func initDir(a *app) (string, error) {
	switch dir, err := a.dir(); {
	case err != nil:
		return "", err
	case dir != "":
		return a.env.Abs(dir), nil
	}
	path := a.env.ConfigPath()
	c, had, err := datadir.ReadConfig(path)
	if err != nil {
		return "", err
	}
	if had && c.DataDir != "" {
		if !filepath.IsAbs(c.DataDir) || !hasRolodex(c.DataDir) {
			return "", fmt.Errorf("the settings file %s points at %s, and there is no rolodex there. Nothing was set up. "+
				"Say which folder you mean with: rolly init --data-dir <folder>", path, c.DataDir)
		}
		return filepath.Clean(c.DataDir), nil
	}
	// Before ADR-009 the default was .rolly in the folder init was run from.
	for _, old := range []string{filepath.Join(a.env.Cwd, datadir.HomeName), a.env.Root()} {
		if hasRolodex(old) {
			return "", fmt.Errorf("there is already a rolodex in %s. Nothing was set up. To keep using it: rolly init --data-dir %s", old, old)
		}
	}
	return a.env.DefaultDataDir(), nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func hasRolodex(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, store.FileName))
	return err == nil
}

// cmdDoctor checks the data folder and the database and says what it finds. It changes nothing.
func cmdDoctor(ctx context.Context, a *app, args []string) error {
	if err := a.noWords("doctor", args); err != nil {
		return err
	}
	failed := false
	say := func(ok bool, format string, v ...any) {
		mark := "ok  "
		if !ok {
			mark, failed = "FAIL", true
		}
		a.out("  %s  %s\n", mark, fmt.Sprintf(format, v...))
	}
	done := func() error {
		if failed {
			a.out("\nSomething needs your attention. Nothing was changed.\n")
			return errReported
		}
		a.out("\nAll good.\n")
		return nil
	}
	a.out("rolly doctor\n")

	path := a.env.ConfigPath()
	switch c, had, err := datadir.ReadConfig(path); {
	case err != nil:
		say(false, "The settings file %s cannot be read: %v", path, err)
	case !had:
		a.out("  --    There is no settings file at %s.\n", path)
	default:
		a.out("  --    The settings file %s points at %s.\n", path, c.DataDir)
	}

	found, err := a.resolve()
	if err != nil {
		say(false, "%v", err)
		return done()
	}
	say(true, "Data folder: %s (from %s)", found.Dir, found.From)
	for _, dir := range []string{found.Dir, found.Photos(), found.Backups()} {
		info, err := os.Stat(dir)
		switch {
		case err != nil:
			say(false, "The folder %s is missing. This puts it back without touching your data: rolly init --data-dir %s", dir, found.Dir)
		case modesMeanSomething && info.Mode().Perm()&0o077 != 0:
			say(false, "Other people on this computer can open %s (mode %o). Fix it with: chmod 700 %s", dir, info.Mode().Perm(), dir)
		}
	}
	if !modesMeanSomething {
		a.out("  --    On Windows rolly cannot check who else may open the data folder. Windows decides that from the folder it sits in, so keep it inside your own user folder.\n")
	}
	line, ok, err := gitProblem(found.Dir)
	if err != nil {
		say(false, "%v", err)
	} else {
		say(ok, "Git: %s", line)
	}

	db, err := store.Open(ctx, found.DB())
	if err != nil {
		if errors.Is(err, store.ErrNoDatabase) {
			say(false, "The data folder has no database in it. To start an empty rolodex there: rolly init --data-dir %s. To put a backup back: rolly restore <backup.zip> --data-dir %s", found.Dir, found.Dir)
		} else {
			say(false, "The database cannot be opened: %v", err)
		}
		return done()
	}
	if from, copyPath := db.Upgraded(); from != 0 {
		say(true, "The database was upgraded to work with this rolly (from format %d to %d). A copy from just before is at %s", from, store.SchemaVersion(), copyPath)
	}
	defer db.Close()
	v, err := db.Version(ctx)
	mode, modeErr := db.JournalMode(ctx)
	if err = errors.Join(err, modeErr); err != nil {
		say(false, "The database cannot be read: %v", err)
		return done()
	}
	say(v == store.SchemaVersion() && mode == "wal", "Database: version %d (this rolly uses %d), %s mode", v, store.SchemaVersion(), mode)
	if info, err := os.Stat(found.DB()); modesMeanSomething && err == nil && info.Mode().Perm()&0o077 != 0 {
		say(false, "Other people on this computer can read the database (mode %o). Fix it with: chmod 600 %s", info.Mode().Perm(), found.DB())
	}

	svc := core.New(db, found.Photos())
	m, err := svc.Meta(ctx)
	if err == nil {
		err = m.Validate()
	}
	say(err == nil, "Lists, fields and views%s", problem(err, " are consistent"))
	whole, err := svc.CacheIsWhole(ctx)
	switch {
	case err != nil:
		say(false, "The list rolly searches cannot be checked: %v", err)
	case !whole:
		say(false, "Some people are missing from the list rolly searches, which means a change was cut short. Any import rebuilds it")
	default:
		say(true, "Everyone is in the list rolly searches")
	}
	if c, err := svc.Counts(ctx); err != nil {
		say(false, "The head count failed: %v", err)
	} else {
		a.out("  --    %s in the list (%d staff, %d hidden, %d merged into someone else), %s, %s, %s.\n",
			plural(c.People, "person", "people"), c.Staff, c.Hidden, c.MergedAway,
			plural(c.Interactions, "history entry", "history entries"), plural(c.Photos, "photo", "photos"), plural(c.LinkedInRows, "LinkedIn connection", "LinkedIn connections"))
	}
	if runs, err := svc.LastImports(ctx, 1); err == nil && len(runs) > 0 {
		a.out("  --    Last import: %s from %s.\n", runs[0].Kind, runs[0].Source)
	}
	return done()
}

func problem(err error, good string) string {
	if err != nil {
		return ": " + err.Error()
	}
	return good
}

// cmdBackup saves the database and every photo into one zip file.
func cmdBackup(ctx context.Context, a *app, args []string) error {
	fs := a.flags("backup")
	to := fs.String("to", "", "")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) > 0 {
		return usagef("backup takes no words after it, only --to <folder>")
	}
	o, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer o.close()
	dest := o.found.Backups()
	if *to != "" {
		dest = a.env.Abs(*to)
	}
	res, err := backup.Create(ctx, o.db, o.found.Photos(), dest, a.now())
	if err != nil {
		return err
	}
	a.out("Saved a backup to %s (the database and %s, %d KB).\n", res.Path, plural(res.Photos, "photo", "photos"), (res.Bytes+1023)/1024)
	if *to == "" {
		a.out("It sits inside the data folder. For a copy that survives losing that folder, use: rolly backup --to <a folder somewhere else>\n")
	}
	a.out("This file holds other people's personal details. Keep it private.\n")
	return nil
}
