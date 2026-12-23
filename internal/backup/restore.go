package backup

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/agentic-incubator/rolly/internal/store"
)

// photosDir is the photos folder inside a data folder.
var photosDir = strings.TrimSuffix(PhotosPrefix, "/")

// ErrNotEmpty is returned when the folder to restore into already holds contacts.
var ErrNotEmpty = errors.New("there are contacts there already")

// CheckEmpty says whether dir can take a restore: it holds no database and no photos. A missing
// folder is empty. Anything else in it, such as older backups, is left alone.
func CheckEmpty(dir string) error {
	// The two files beside a database belong to it, and would spoil a database put next to them.
	for _, name := range []string{store.FileName, store.FileName + "-wal", store.FileName + "-shm"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return fmt.Errorf("%w: %s", ErrNotEmpty, filepath.Join(dir, name))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, photosDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			return fmt.Errorf("%w: %s", ErrNotEmpty, filepath.Join(dir, photosDir, e.Name()))
		}
	}
	return nil
}

// Restored says what a restore put in place.
type Restored struct {
	Photos int
	placed []string
}

// Undo takes away exactly what the restore put in place, for when the result turns out to be
// unusable. CheckEmpty passed first, so none of it was there before.
func (r Restored) Undo(dir string) {
	for _, p := range r.placed {
		_ = os.Remove(p)
	}
	for _, name := range []string{store.FileName + "-wal", store.FileName + "-shm"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
}

// Restore puts the backup at zipPath into dir, which must exist, have a photos folder and pass
// CheckEmpty. The file is read as untrusted: it may hold the database and photos, under the names
// Create gives them, and nothing else. Everything is unpacked to one side first, and the database
// is moved into place last, so a restore that stops part way leaves no rolodex behind.
func Restore(zipPath, dir string) (Restored, error) {
	var res Restored
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return res, fmt.Errorf("%s cannot be read as a backup: %w", zipPath, err)
	}
	defer func() { _ = zr.Close() }()

	hasDB := false
	for _, f := range zr.File {
		if !f.Mode().IsRegular() || (f.Name != store.FileName && !photoEntry(f.Name)) {
			return res, fmt.Errorf("%s is not a rolly backup: it holds %q", zipPath, f.Name)
		}
		hasDB = hasDB || f.Name == store.FileName
	}
	if !hasDB {
		return res, fmt.Errorf("%s is not a rolly backup: it has no database in it", zipPath)
	}

	aside, err := os.MkdirTemp(dir, ".restore-")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(aside) }()
	if err := os.Mkdir(filepath.Join(aside, photosDir), 0o700); err != nil {
		return res, err
	}
	for _, f := range zr.File {
		if err := unpack(f, filepath.Join(aside, filepath.FromSlash(f.Name))); err != nil {
			return res, fmt.Errorf("unpack %s from the backup: %w", f.Name, err)
		}
	}

	if err := CheckEmpty(dir); err != nil {
		return res, err
	}
	place := func(name string) error {
		to := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.Rename(filepath.Join(aside, filepath.FromSlash(name)), to); err != nil {
			res.Undo(dir)
			return err
		}
		res.placed = append(res.placed, to)
		return nil
	}
	for _, f := range zr.File {
		if f.Name != store.FileName {
			if err := place(f.Name); err != nil {
				return Restored{}, err
			}
			res.Photos++
		}
	}
	if err := place(store.FileName); err != nil {
		return Restored{}, err
	}
	return res, nil
}

// photoEntry says whether a name in a zip is a photo as Create writes it: straight inside photos/,
// with a name that means the same file on every system.
func photoEntry(name string) bool {
	base, ok := strings.CutPrefix(name, PhotosPrefix)
	return ok && base != "" && base == path.Base(base) && !strings.HasPrefix(base, ".") && !strings.ContainsAny(base, `/\:`)
}

func unpack(f *zip.File, to string) error {
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	// The zip reader stops a file that is longer or shorter than the zip says it is.
	_, err = io.Copy(out, in) //nolint:gosec // G110: the owner's own file, chosen by them
	return errors.Join(err, out.Sync(), out.Close())
}
