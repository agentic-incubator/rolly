package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agentic-incubator/rolly/internal/datadir"
)

// dir is the data folder the command line asks for, or "" when it asks for none.
func (a *app) dir() (string, error) {
	if a.collection == "" {
		return a.dataDir, nil
	}
	if a.dataDir != "" {
		return "", usagef("use --collection or --data-dir, not both")
	}
	dir, err := a.env.CollectionDir(a.collection)
	if err != nil {
		return "", usageError{err.Error()}
	}
	return dir, nil
}

// where is what to add to a command so that it opens the same folder as this run did. It is ""
// when the settings file chose the folder, since the next command will read the same file.
func (a *app) where(found datadir.Found) string {
	switch {
	case a.collection != "":
		return " --collection " + a.collection
	case a.dataDir == "" && a.env.Getenv("ROLLY_DATA_DIR") == "":
		return ""
	case strings.ContainsAny(found.Dir, " \t"):
		return ` --data-dir "` + found.Dir + `"`
	}
	return " --data-dir " + found.Dir
}

// resolve finds the data folder a command works on.
func (a *app) resolve() (datadir.Found, error) {
	dir, err := a.dir()
	if err != nil {
		return datadir.Found{}, err
	}
	if a.collection != "" && !hasRolodex(dir) {
		return datadir.Found{}, errNoCollection(a.collection)
	}
	found, err := datadir.Resolve(a.env, dir)
	if err == nil && a.collection != "" {
		found.From = "--collection " + a.collection
	}
	return found, err
}

// cmdCollections lists the collections and says which one opens without --collection.
func cmdCollections(_ context.Context, a *app, args []string) error {
	if err := a.noWords("collections", args); err != nil {
		return err
	}
	names, err := a.env.Collections()
	if err != nil {
		return err
	}
	// With no default yet this fails, and then no name is marked.
	found, resolveErr := datadir.Resolve(a.env, "")
	isDefault := func(name string) bool {
		return resolveErr == nil && found.Dir == filepath.Join(a.env.Root(), datadir.DataName, name)
	}
	if len(names) == 0 {
		a.out("No collections yet. Make one with: rolly init --collection <name>\n")
	}
	for _, name := range names {
		if isDefault(name) {
			a.out("%s   (opens by default)\n", name)
		} else {
			a.out("%s\n", name)
		}
	}
	if resolveErr == nil && !slices.ContainsFunc(names, isDefault) {
		a.out("\nWithout --collection, rolly opens %s (from %s).\n", found.Dir, found.From)
	}
	return nil
}
