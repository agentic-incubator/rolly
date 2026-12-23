package datadir

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/store"
)

func TestCollectionNames(t *testing.T) {
	e := testEnv(t, nil)
	for _, good := range []string{"contacts", "ces-2027", "a", "2027"} {
		dir, err := e.CollectionDir(good)
		if err != nil || dir != filepath.Join(e.Home, ".rolly", "data", good) {
			t.Errorf("%q: %q, %v", good, dir, err)
		}
	}
	for _, bad := range []string{"", "..", "../x", "a/b", `a\b`, "-x", "CES", "a b", "a.b", "con", "lpt1", strings.Repeat("a", 64)} {
		if dir, err := e.CollectionDir(bad); !errors.Is(err, ErrBadName) {
			t.Errorf("%q was accepted as %q (%v)", bad, dir, err)
		}
	}
}

func TestCollectionsListsRolodexesOnly(t *testing.T) {
	e := testEnv(t, nil)
	if names, err := e.Collections(); err != nil || names != nil {
		t.Fatalf("with no rolly folder: %v, %v", names, err)
	}
	for name, made := range map[string]bool{"zoo": true, "ces-2027": true, "empty": false, "Not A Name": true} {
		dir := filepath.Join(e.Root(), DataName, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if made {
			if err := os.WriteFile(filepath.Join(dir, store.FileName), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	names, err := e.Collections()
	if err != nil || !slices.Equal(names, []string{"ces-2027", "zoo"}) {
		t.Fatalf("got %v, %v", names, err)
	}
}
