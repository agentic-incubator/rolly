// Package backup makes one file that holds everything rolly knows: a complete copy of the database
// and every photo. The data folder sits beside the code and `git clean -fdx` would delete it, so
// backups matter (docs/adr/ADR-004-data-folder-configurable.md).
package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/agentic-incubator/rolly/internal/store"
)

// Result says what a backup holds.
type Result struct {
	Path   string
	Photos int
	Bytes  int64
}

// PhotosPrefix is the folder photos sit in inside a backup, the same as in the data folder.
const PhotosPrefix = "photos/"

// Create writes a backup into destDir, which must exist, and returns where it is. The backup is a
// zip file readable by the owner only, named for the time it was made.
//
// To put a backup back: unzip the file into an empty folder, then run
// `rolly init --data-dir <that folder>`. init finds the database, leaves it as it is, makes the
// folders a backup does not carry, and points the settings file at it.
func Create(ctx context.Context, db *store.DB, photosDir, destDir string, now time.Time) (Result, error) {
	var res Result
	info, err := os.Stat(destDir)
	if err != nil {
		return res, fmt.Errorf("the backup folder %s cannot be used: %w", destDir, err)
	}
	if !info.IsDir() {
		return res, fmt.Errorf("the backup folder %s is a file, not a folder", destDir)
	}
	stamp := now.Format("20060102-150405")
	snapshot := filepath.Join(destDir, ".snapshot-"+stamp+".db")
	if err := db.SnapshotTo(ctx, snapshot); err != nil {
		return res, fmt.Errorf("copy the database: %w", err)
	}
	defer func() { _ = os.Remove(snapshot) }()

	var out *os.File
	for n := 1; ; n++ {
		name := "rolly-backup-" + stamp + ".zip"
		if n > 1 {
			name = fmt.Sprintf("rolly-backup-%s-%d.zip", stamp, n)
		}
		res.Path = filepath.Join(destDir, name)
		out, err = os.OpenFile(res.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) || n > 100 {
			return res, err
		}
	}
	zw := zip.NewWriter(out)
	err = add(zw, store.FileName, snapshot, now)
	if err == nil {
		res.Photos, err = addPhotos(zw, photosDir, now)
	}
	err = errors.Join(err, zw.Close(), out.Sync(), out.Close())
	if err != nil {
		_ = os.Remove(res.Path)
		return Result{}, fmt.Errorf("write the backup: %w", err)
	}
	if info, err := os.Stat(res.Path); err == nil {
		res.Bytes = info.Size()
	}
	return res, nil
}

func addPhotos(zw *zip.Writer, dir string, now time.Time) (int, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("the photos folder %s is missing", dir)
	}
	if err != nil {
		return 0, err
	}
	var names []string
	for _, e := range entries {
		// Only finished photo files: no folders, links or half-written files.
		if e.Type().IsRegular() && e.Name()[0] != '.' {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		if err := add(zw, PhotosPrefix+name, filepath.Join(dir, name), now); err != nil {
			return 0, err
		}
	}
	return len(names), nil
}

func add(zw *zip.Writer, name, path string, now time.Time) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now}
	h.SetMode(0o600)
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, in)
	return err
}
