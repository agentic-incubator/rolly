package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

// Where a photo came from.
const (
	photoMine   = "mine"   // the owner added it on a person's card; filed under the contact id
	photoImport = "import" // from a photos file; filed under a contact id or a LinkedIn profile name
)

// MaxPhotoBytes is the largest photo rolly keeps. Photos are small thumbnails, as on the page.
const MaxPhotoBytes = 256 << 10

// photoRow is a row of the photo table, less its keys.
type photoRow struct {
	File  string `json:"file"`
	Mime  string `json:"mime"`
	Bytes int64  `json:"bytes"`
}

var photoExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// rePhotoURL is the page's test for a usable photo: a JPEG, PNG or WebP as a base64 data link.
var rePhotoURL = regexp.MustCompile(`^data:(image/(?:jpeg|png|webp));base64,([A-Za-z0-9+/=]+)$`)

// decodePhotoURL turns one of the page's photo links into bytes. It reports false for anything else.
func decodePhotoURL(u string) (data []byte, mime string, ok bool) {
	m := rePhotoURL.FindStringSubmatch(u)
	if m == nil {
		return nil, "", false
	}
	data, err := base64.StdEncoding.DecodeString(m[2])
	if err != nil {
		if data, err = base64.RawStdEncoding.DecodeString(m[2]); err != nil {
			return nil, "", false
		}
	}
	return data, m[1], true
}

// keepPhoto writes a photo into the photos folder and returns its row. The file is named after its
// contents, so the same picture is stored once however many people it is filed under. The bytes must
// really be the kind of image they claim to be.
func (s *Service) keepPhoto(data []byte, mime string) (photoRow, error) {
	ext, ok := photoExt[mime]
	if !ok {
		return photoRow{}, fmt.Errorf("%w: a photo must be a JPEG, PNG or WebP image", ErrInvalid)
	}
	if len(data) == 0 || len(data) > MaxPhotoBytes {
		return photoRow{}, fmt.Errorf("%w: a photo must be smaller than %d KB", ErrInvalid, MaxPhotoBytes>>10)
	}
	if http.DetectContentType(data) != mime {
		return photoRow{}, fmt.Errorf("%w: that file is not the %s image it says it is", ErrInvalid, mime)
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:16]) + ext
	path := filepath.Join(s.photos, name)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		tmp, err := os.CreateTemp(s.photos, ".photo-*")
		if err != nil {
			return photoRow{}, fmt.Errorf("the photos folder %s cannot be written to: %w", s.photos, err)
		}
		_, werr := tmp.Write(data)
		cerr := tmp.Close()
		if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), 0o600)); err != nil {
			_ = os.Remove(tmp.Name())
			return photoRow{}, err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			_ = os.Remove(tmp.Name())
			return photoRow{}, err
		}
	} else if err != nil {
		return photoRow{}, err
	}
	return photoRow{File: name, Mime: mime, Bytes: int64(len(data))}, nil
}

// PhotoPath returns where a photo's file is.
func (s *Service) PhotoPath(ref PhotoRef) string {
	return filepath.Join(s.photos, filepath.Base(ref.File))
}

func (w *writer) photoRow(origin, key string) (*photoRow, error) {
	var p photoRow
	err := w.tx.QueryRowContext(w.ctx, `SELECT file, mime, bytes FROM photo WHERE origin = ? AND match_key = ?`, origin, key).Scan(&p.File, &p.Mime, &p.Bytes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (w *writer) putPhoto(origin, key string, p photoRow) error {
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO photo (origin, match_key, file, mime, bytes, added_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (origin, match_key) DO UPDATE SET file = excluded.file, mime = excluded.mime, bytes = excluded.bytes, added_at = excluded.added_at`,
		origin, key, p.File, p.Mime, p.Bytes, w.now)
	if origin == photoMine {
		w.touched[key] = true
	} else {
		w.all = true // an imported photo can match anyone with that LinkedIn profile
	}
	return err
}

func (w *writer) dropPhoto(origin, key string) error {
	_, err := w.tx.ExecContext(w.ctx, `DELETE FROM photo WHERE origin = ? AND match_key = ?`, origin, key)
	if origin == photoMine {
		w.touched[key] = true
	} else {
		w.all = true
	}
	return err
}

// SetPhoto gives a person a photo of the owner's choosing. It wins over an imported one.
func (s *Service) SetPhoto(ctx context.Context, actor Actor, contactID string, data []byte, mime string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a person's photo"); err != nil {
			return err
		}
		if _, err := w.contact(contactID); err != nil {
			return err
		}
		before, err := w.photoRow(photoMine, contactID)
		if err != nil {
			return err
		}
		row, err := s.keepPhoto(data, mime)
		if err != nil {
			return err
		}
		if before != nil && *before == row {
			return nil
		}
		if err := w.putPhoto(photoMine, contactID, row); err != nil {
			return err
		}
		changeID, err = w.journal(contactID, actPhotoSet, changeDetail{Before: rawJSON(before), After: rawJSON(row)})
		return err
	})
	return changeID, err
}

// RemovePhoto takes away the owner's own photo of a person. An imported photo, if there is one, shows
// again. The file stays in the photos folder, so the removal can be undone.
func (s *Service) RemovePhoto(ctx context.Context, actor Actor, contactID string) (int64, error) {
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("change a person's photo"); err != nil {
			return err
		}
		if _, err := w.contact(contactID); err != nil {
			return err
		}
		before, err := w.photoRow(photoMine, contactID)
		if err != nil || before == nil {
			return err
		}
		if err := w.dropPhoto(photoMine, contactID); err != nil {
			return err
		}
		changeID, err = w.journal(contactID, actPhotoRemove, changeDetail{Before: rawJSON(before), After: rawJSON(nil)})
		return err
	})
	return changeID, err
}
