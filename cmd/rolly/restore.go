package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/store"
)

// restoreDir says where a restore goes: where the command line says, else the folder the settings
// file names, else the default. Unlike init it does not stop because the named folder has no
// rolodex, since that is when a restore is needed.
func restoreDir(a *app) (string, error) {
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
	if !had || c.DataDir == "" {
		return a.env.DefaultDataDir(), nil
	}
	// A folder that is gone may be on a drive that is not plugged in: do not make it again unasked.
	if !filepath.IsAbs(c.DataDir) || !exists(c.DataDir) {
		return "", fmt.Errorf("the settings file %s points at %s, which is not there. Nothing was restored. "+
			"Say where to put it with --data-dir <folder> or --collection <name>", path, c.DataDir)
	}
	return filepath.Clean(c.DataDir), nil
}

// cmdRestore puts a backup into an empty data folder. It never overwrites contacts.
func cmdRestore(ctx context.Context, a *app, args []string) error {
	words, err := parse(a.flags("restore"), args)
	if err != nil {
		return err
	}
	if len(words) != 1 {
		return usagef("restore takes one thing: the backup file, for example: rolly restore rolly-backup-20261223-120000.zip")
	}
	zipPath := a.env.Abs(words[0])
	dir, err := restoreDir(a)
	if err != nil {
		return err
	}
	if err := backup.CheckEmpty(dir); errors.Is(err, backup.ErrNotEmpty) {
		return fmt.Errorf("there are contacts in %s already, and restore never overwrites them. Nothing was restored. "+
			"Put the backup beside them with: rolly restore --collection <new name> %s", dir, words[0])
	} else if err != nil {
		return err
	}

	found, git, drop, err := makeDataDir(dir)
	if err != nil {
		return err
	}
	res, err := backup.Restore(zipPath, found.Dir)
	if err != nil {
		drop()
		return err
	}
	cut, err := openRestored(ctx, a, found)
	if err != nil {
		res.Undo(found.Dir)
		drop()
		return fmt.Errorf("the backup could not be opened, so nothing was restored: %w", err)
	}
	a.out("Restored the backup into %s (the database and %s).\n", found.Dir, plural(res.Photos, "photo", "photos"))
	next, err := a.remember(found)
	if err != nil {
		return err
	}
	if cut.Tokens > 0 {
		a.out("%s switched off. To let an agent in, make it a new token in set-up, under Agents.\n",
			plural(cut.Tokens, "agent token was", "agent tokens were"))
	}
	if cut.RemoteDoor || cut.RemoteApps > 0 {
		a.out("The remote door is off and no chat app is connected. Switch it on and connect them again if you want them.\n")
	}
	a.out("A backup does not hold your Hunter key. Add it again in set-up if you use Hunter.\n")
	a.out("Git: %s.\nNext: `rolly doctor%s` to check it.\n", git, next)
	return nil
}

// openRestored opens the restored database, which upgrades an older one, and takes away the access
// that came back with it.
func openRestored(ctx context.Context, a *app, found datadir.Found) (core.Cut, error) {
	db, err := store.Open(ctx, found.DB())
	if err != nil {
		return core.Cut{}, err
	}
	a.sayUpgrade(db)
	cut, err := core.New(db, found.Photos()).CutAccess(ctx)
	return cut, errors.Join(err, db.Close())
}
