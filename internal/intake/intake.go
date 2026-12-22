// Package intake runs an import the safe way round, the same from the command line and from the
// browser: a backup is saved first, then the import runs, then a copy of what was read is kept.
//
// An import cannot be taken back from the change journal, so the backup is the way back. If the
// backup cannot be saved, nothing is imported.
package intake

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/store"
)

// Folders are the places in the data folder an import uses.
type Folders struct {
	Photos  string
	Backups string
	Imports string
}

// Result says what an import did and where its safety net is.
type Result struct {
	Summary core.ImportSummary
	Backup  string // the backup saved before anything changed
	Kept    string // the folder that holds a copy of what was read
}

// ErrNoCopy means the import itself worked but a copy of what was read could not be kept.
var ErrNoCopy = errors.New("the import worked, but a copy of what was read could not be kept")

// A Keeper puts a copy of what was imported into dir.
type Keeper func(dir string) error

// Files keeps copies of files on disk. A path that is not there is skipped: an export folder need not
// hold every file.
func Files(paths ...string) Keeper {
	return func(dir string) error {
		for _, p := range paths {
			in, err := os.Open(p)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
			out, err := os.OpenFile(filepath.Join(dir, filepath.Base(p)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if err != nil {
				_ = in.Close()
				return err
			}
			_, err = io.Copy(out, in)
			if err = errors.Join(err, in.Close(), out.Close()); err != nil {
				return err
			}
		}
		return nil
	}
}

// Bytes keeps what a browser uploaded. The name comes from the browser, so only its last part is
// used and anything that is not a plain file-name character is replaced.
func Bytes(name string, data []byte) Keeper {
	return func(dir string) error {
		return os.WriteFile(filepath.Join(dir, SafeName(name)), data, 0o600)
	}
}

// SafeName turns a name a browser sent into one that is safe to make a file with.
func SafeName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = name[strings.LastIndex(name, "/")+1:]
	name = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_', r == ' ':
			return r
		}
		return '_'
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "upload"
	}
	if len(name) > 120 {
		name = name[len(name)-120:]
	}
	return name
}

// Run saves a backup, runs the import, and keeps a copy of what was read under
// imports/<time>-<kind>.
func Run(ctx context.Context, db *store.DB, f Folders, now time.Time, kind string, do func() (core.ImportSummary, error), keep Keeper) (Result, error) {
	var res Result
	saved, err := backup.Create(ctx, db, f.Photos, f.Backups, now)
	if err != nil {
		return res, fmt.Errorf("a backup could not be saved, so nothing was imported: %w", err)
	}
	res.Backup = saved.Path
	if res.Summary, err = do(); err != nil {
		return res, err
	}
	if res.Kept, err = keepDir(f.Imports, now.Format("20060102-150405"), kind); err == nil {
		err = keep(res.Kept)
	}
	if err != nil {
		return res, fmt.Errorf("%w: %v", ErrNoCopy, err)
	}
	return res, nil
}

// keepDir makes a new folder for one import's copies. Two imports in the same second each get a
// folder of their own.
func keepDir(importsDir, stamp, kind string) (string, error) {
	if err := os.MkdirAll(importsDir, 0o700); err != nil {
		return "", err
	}
	dir := filepath.Join(importsDir, stamp+"-"+kind)
	for n := 2; ; n++ {
		err := os.Mkdir(dir, 0o700)
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, os.ErrExist) || n > 100 {
			return "", err
		}
		dir = filepath.Join(importsDir, fmt.Sprintf("%s-%s-%d", stamp, kind, n))
	}
}
