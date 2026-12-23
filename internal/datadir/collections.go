package datadir

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/agentic-incubator/rolly/internal/store"
)

// A collection is a data folder under ~/.rolly/data that is opened by its name (ADR-009). Names are
// kept narrow so that one means the same folder on every system.
var collectionName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Windows will not make a folder with one of these names.
var reservedName = regexp.MustCompile(`^(con|prn|aux|nul|com[1-9]|lpt[1-9])$`)

// ErrBadName is returned for a name a collection cannot have.
var ErrBadName = errors.New("not a collection name")

// CollectionDir is the data folder of the collection called name. It does not make it.
func (e Env) CollectionDir(name string) (string, error) {
	if !collectionName.MatchString(name) || reservedName.MatchString(name) {
		return "", fmt.Errorf("%w: %q. Use small letters, numbers and hyphens, starting with a letter or a number, such as ces-2027", ErrBadName, name)
	}
	return filepath.Join(e.Root(), DataName, name), nil
}

// Collections lists the names of the collections that hold a rolodex, in alphabetical order. It
// opens none of them: opening a database can upgrade it.
func (e Env) Collections() ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(e.Root(), DataName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		dir, err := e.CollectionDir(entry.Name())
		if err != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, store.FileName)); err == nil {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}
