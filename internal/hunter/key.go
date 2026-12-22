package hunter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// KeyFile is the key's own file inside the data folder. It is not in the database, so a backup, the
// set-up file and the change journal never hold it. It is not encrypted.
const KeyFile = "hunter.key"

// KeyVariable names the environment setting that is used instead of the file.
const KeyVariable = "ROLLY_HUNTER_API_KEY"

// Where a key came from.
const (
	FromNowhere = "none"
	FromFile    = "file"
	FromEnv     = "env"
)

var keyShape = regexp.MustCompile(`^[A-Za-z0-9_-]{8,200}$`)

// Keys finds and keeps the Hunter key.
type Keys struct {
	Dir string // the data folder
	Env string // the value of ROLLY_HUNTER_API_KEY, if set
}

// CleanKey tidies a pasted key and refuses one that cannot be right.
func CleanKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if !keyShape.MatchString(key) {
		return "", errors.New("that does not look like a Hunter key. It is one long word of letters and numbers")
	}
	return key, nil
}

func (k Keys) path() (string, error) {
	if k.Dir == "" {
		return "", errors.New("this rolly has no data folder to keep a key in")
	}
	return filepath.Join(k.Dir, KeyFile), nil
}

// Load returns the key and where it came from. No key is not an error.
func (k Keys) Load() (key, from string, err error) {
	if v := strings.TrimSpace(k.Env); v != "" {
		return v, FromEnv, nil
	}
	p, err := k.path()
	if err != nil {
		return "", FromNowhere, nil //nolint:nilerr // no folder means no key
	}
	raw, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", FromNowhere, nil
	}
	if err != nil {
		return "", FromNowhere, fmt.Errorf("read the Hunter key: %w", err)
	}
	return strings.TrimSpace(string(raw)), FromFile, nil
}

// Save writes the key to a file only its owner can read. On Windows that limit is not set by rolly:
// the file takes the data folder's own permissions.
func (k Keys) Save(key string) error {
	key, err := CleanKey(key)
	if err != nil {
		return err
	}
	p, err := k.path()
	if err != nil {
		return err
	}
	// Written whole, then moved into place. CreateTemp makes it owner-only from the start.
	f, err := os.CreateTemp(k.Dir, ".hunter-*.key")
	if err != nil {
		return fmt.Errorf("save the Hunter key: %w", err)
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, werr := f.WriteString(key + "\n")
	if err := errors.Join(werr, f.Close()); err != nil {
		return fmt.Errorf("save the Hunter key: %w", err)
	}
	if err := os.Rename(f.Name(), p); err != nil {
		return fmt.Errorf("save the Hunter key: %w", err)
	}
	return nil
}

// Remove deletes the key file. There may be none.
func (k Keys) Remove() error {
	p, err := k.path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the Hunter key: %w", err)
	}
	return nil
}
