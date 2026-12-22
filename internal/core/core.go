// Package core is rolly's rulebook. Every read and every change goes through it: the web app, the
// agent door and the importers all call this package and never write to the database themselves.
//
// The rules it keeps (docs/adr/ADR-006-layers-metadata-journal.md):
//
//   - A person is stored in layers: what each import said, the owner's corrections on top, and the
//     owner's own marks. The layers are worked out into one picture and cached. Nothing in a layer is
//     ever overwritten by another layer, so an edit, a hide and a merge can each be taken back.
//   - Lists of choices and fields come from the metadata. Logic reads a choice's meaning, never its
//     label.
//   - Every change is written to the journal with who made it and the value before and after.
package core

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// Errors a caller can test for.
var (
	ErrNotFound   = errors.New("not found")
	ErrNotAllowed = errors.New("not allowed")
	ErrInvalid    = errors.New("not valid")
	// ErrConflict means the thing to change is no longer in the state the caller expected, for example
	// when undoing a change that something else has changed again since.
	ErrConflict = errors.New("it has changed since")
	// ErrUnavailable means something outside the database that the request needs is missing or not
	// answering: no model is named, the model server is not running, nothing is indexed yet. The
	// message says what, and what to do. rolly never answers with something else instead.
	ErrUnavailable = errors.New("not available")
)

// Who is acting.
const (
	KindOwner  = "owner"
	KindAgent  = "agent"
	KindImport = "import"
)

// Actor says who is making a change. The journal records it, and the core refuses what that kind of
// actor may not do (docs/adr/ADR-003-agent-writes-tracked-and-reversible.md).
type Actor struct {
	Kind     string
	Name     string // an agent's token name, or the name of the file an import read
	TokenID  string
	ReadOnly bool
}

// Owner is the person whose rolodex this is.
var Owner = Actor{Kind: KindOwner}

// Agent returns the actor for an AI agent that connected with a token.
func Agent(name, tokenID string, readOnly bool) Actor {
	return Actor{Kind: KindAgent, Name: name, TokenID: tokenID, ReadOnly: readOnly}
}

// Service is the rulebook, opened on one database.
type Service struct {
	db     *store.DB
	photos string // the folder photo files are kept in
	// Now tells the time. Tests replace it so that nothing depends on the day they run.
	Now func() time.Time
	// Zone is the owner's time zone, used for "today".
	Zone *time.Location
	// Engine, when set, chooses the engine for meaning-based search in place of the one the settings
	// name. It is how another engine is plugged in.
	Engine func(m *meta.Meta) (vector.Embedder, error)

	snapMu sync.Mutex
	snap   *snapshot // everyone, as of the last change the list saw
}

// New returns the rulebook for a database and its photos folder.
func New(db *store.DB, photosDir string) *Service {
	return &Service{db: db, photos: photosDir, Now: time.Now, Zone: time.Local}
}

// Meta loads the metadata.
func (s *Service) Meta(ctx context.Context) (*meta.Meta, error) {
	return meta.Load(ctx, s.db.Reader())
}

func (s *Service) nowMS() int64 { return s.Now().UnixMilli() }

func (s *Service) today() string { return s.Now().In(s.Zone).Format("2006-01-02") }

// writer is one change in progress: a write transaction, the metadata as it stands inside it, and the
// contacts whose cached picture must be worked out again before it commits.
type writer struct {
	ctx     context.Context
	s       *Service
	tx      *sql.Tx
	m       *meta.Meta
	actor   Actor
	now     int64
	touched map[string]bool
	all     bool // work out every contact again
}

// write runs fn inside one transaction, then brings the cache up to date for what it touched.
func (s *Service) write(ctx context.Context, actor Actor, fn func(w *writer) error) error {
	if actor.Kind != KindOwner && actor.Kind != KindAgent && actor.Kind != KindImport {
		return fmt.Errorf("%w: unknown kind of actor %q", ErrInvalid, actor.Kind)
	}
	if actor.ReadOnly {
		return fmt.Errorf("%w: this token may only read", ErrNotAllowed)
	}
	return s.db.Write(ctx, func(tx *sql.Tx) error {
		m, err := meta.Load(ctx, tx)
		if err != nil {
			return err
		}
		w := &writer{ctx: ctx, s: s, tx: tx, m: m, actor: actor, now: s.nowMS(), touched: map[string]bool{}}
		if err := fn(w); err != nil {
			return err
		}
		if w.all {
			return s.rebuild(ctx, tx, w.m, nil)
		}
		if len(w.touched) == 0 {
			return nil
		}
		ids := make([]string, 0, len(w.touched))
		for id := range w.touched {
			ids = append(ids, id)
		}
		return s.rebuild(ctx, tx, w.m, ids)
	})
}

// ownerOnly refuses agents. Merging, hiding, importing and photos stay with the owner.
func (w *writer) ownerOnly(what string) error {
	if w.actor.Kind == KindAgent {
		return fmt.Errorf("%w: only the owner may %s", ErrNotAllowed, what)
	}
	return nil
}

// contactRow is one row of the contact table.
type contactRow struct {
	id         string
	seq        int64
	createdBy  string
	hidden     bool
	mergedInto string
}

func (w *writer) contact(id string) (contactRow, error) {
	var c contactRow
	var merged sql.NullString
	err := w.tx.QueryRowContext(w.ctx, `SELECT id, seq, created_by, hidden, merged_into FROM contact WHERE id = ?`, id).
		Scan(&c.id, &c.seq, &c.createdBy, &c.hidden, &merged)
	if errors.Is(err, sql.ErrNoRows) {
		return c, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	c.mergedInto = merged.String
	return c, err
}

// reachable checks that the contact exists and that this actor may work on them. The owner may work
// on anyone. An agent is never shown a hidden person, so it may not change one either, and it is sent
// to the main record when it names one that was merged away.
func (w *writer) reachable(id string) error {
	c, err := w.contact(id)
	if err != nil || w.actor.Kind != KindAgent {
		return err
	}
	if c.hidden {
		return fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	if c.mergedInto != "" {
		return fmt.Errorf("%w: the contact %q was merged into %q. Use that id", ErrInvalid, id, c.mergedInto)
	}
	return nil
}

// newContact adds a row to the contact table.
func (w *writer) newContact(id, createdBy string) error {
	_, err := w.tx.ExecContext(w.ctx, `INSERT INTO contact (id, seq, created_by, created_at) VALUES (?, (SELECT coalesce(max(seq), 0) + 1 FROM contact), ?, ?)`, id, createdBy, w.now)
	return err
}

func (w *writer) contactExists(id string) (bool, error) {
	var n int
	err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM contact WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

// freshID returns prefix plus the time in base 36, the way the page made ids ("u..." for a contact
// the owner added, "l..." for a history entry), stepping forward until taken reports it free.
func (w *writer) freshID(prefix string, taken func(id string) (bool, error)) (string, error) {
	for t := w.now; ; t++ {
		id := prefix + strconv.FormatInt(t, 36)
		used, err := taken(id)
		if err != nil {
			return "", err
		}
		if !used {
			return id, nil
		}
	}
}

// ---- small helpers for values that came out of JSON ----

// str returns v as text, or "".
func str(v any) string {
	s, _ := v.(string)
	return s
}

// list returns v as a list of texts. JSON hands back []any; code hands in []string.
func list(v any) []string {
	switch t := v.(type) {
	case []string:
		return t
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// empty reports whether a value counts as "nothing here": missing, "", false, zero or an empty list.
func empty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case bool:
		return !t
	case float64:
		return t == 0
	case int:
		return t == 0
	case []string:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}
	return false
}

// sameJSON reports whether two values are the same once written as JSON.
func sameJSON(a, b any) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ja, jb)
}

func uniq(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if it == "" || seen[it] {
			continue
		}
		seen[it] = true
		out = append(out, it)
	}
	return out
}

func contains(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// inClause returns "(?, ?, ?)" and the matching arguments.
func inClause(ids []string) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ") + ")", args
}
