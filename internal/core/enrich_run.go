package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// The memory of filling gaps (ADR-008): who was asked, and each run's place. Nothing here talks to
// Hunter.

// What a run is doing.
const (
	RunRunning = "running"
	RunPaused  = "paused" // stopped with people left; it can be carried on
	RunDone    = "done"
	RunClosed  = "closed" // the owner left it unfinished
)

// What happened to one person in a run.
const (
	ItemWaiting = "waiting"
	ItemFound   = "found"
	ItemNothing = "nothing"
	ItemFailed  = "failed"
	ItemBlocked = "blocked" // they asked Hunter to stop: never asked again
)

// Run is one press of Start.
type Run struct {
	ID         int64     `json:"id"`
	State      string    `json:"state"`
	Want       []string  `json:"want"`
	MaxCredits float64   `json:"max_credits"`
	Spent      float64   `json:"spent"`
	Note       string    `json:"note,omitempty"`
	Items      []RunItem `json:"items"`
}

// RunItem is one person in a run.
type RunItem struct {
	ContactID string `json:"id"`
	State     string `json:"state"`
	Detail    string `json:"detail,omitempty"`
	ChangeID  int64  `json:"-"`
}

// Asked is what happened the last time a person was looked up.
type Asked struct {
	Date    string
	Outcome string
}

// Family is the ids of a person and of every record folded into them, however it was folded: by a
// merge here or by an import. It follows the same relation the card is built from.
func (s *Service) Family(ctx context.Context, id string) ([]string, error) {
	tx, err := s.db.Reader().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	f, err := loadFamily(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := []string{id}
	for _, other := range f.order {
		if other != id && f.root[other] == id {
			out = append(out, other)
		}
	}
	return out, nil
}

// LookupMemory returns what is remembered, by contact id.
func (s *Service) LookupMemory(ctx context.Context) (map[string]Asked, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT contact_id, asked_on, outcome FROM hunter_asked`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]Asked{}
	for rows.Next() {
		var id string
		var a Asked
		if err := rows.Scan(&id, &a.Date, &a.Outcome); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

func (s *Service) asOwner(ctx context.Context, actor Actor, fn func(w *writer) error) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("fill gaps"); err != nil {
			return err
		}
		return fn(w)
	})
}

// StartRun files a new run. Only one may be unfinished at a time.
func (s *Service) StartRun(ctx context.Context, actor Actor, want []string, maxCredits float64, people []string) (int64, error) {
	if len(people) == 0 {
		return 0, fmt.Errorf("%w: there is nobody to look up", ErrInvalid)
	}
	raw, err := json.Marshal(want)
	if err != nil {
		return 0, err
	}
	var id int64
	err = s.asOwner(ctx, actor, func(w *writer) error {
		var open int
		if err := w.tx.QueryRowContext(ctx, `SELECT count(*) FROM hunter_run WHERE state IN ('running', 'paused')`).Scan(&open); err != nil {
			return err
		}
		if open > 0 {
			return fmt.Errorf("%w: an earlier run is not finished: carry it on or close it first", ErrConflict)
		}
		res, err := w.tx.ExecContext(ctx, `INSERT INTO hunter_run (started_at, state, want, max_credits) VALUES (?, ?, ?, ?)`, w.now, RunRunning, string(raw), maxCredits)
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		for i, contactID := range people {
			if err := w.reachable(contactID); err != nil {
				return err
			}
			if _, err := w.tx.ExecContext(ctx, `INSERT INTO hunter_item (run_id, contact_id, position, state) VALUES (?, ?, ?, ?)`, id, contactID, i, ItemWaiting); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// LoadRun reads a run; id 0 means the newest. It returns nil when there is none.
func (s *Service) LoadRun(ctx context.Context, id int64) (*Run, error) {
	r := &Run{Items: []RunItem{}}
	var want string
	err := s.db.Reader().QueryRowContext(ctx, `SELECT id, state, want, max_credits, spent, note FROM hunter_run WHERE ? = 0 OR id = ? ORDER BY id DESC LIMIT 1`, id, id).
		Scan(&r.ID, &r.State, &want, &r.MaxCredits, &r.Spent, &r.Note)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(want), &r.Want); err != nil {
		return nil, err
	}
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT contact_id, state, detail, change_id FROM hunter_item WHERE run_id = ? ORDER BY position`, r.ID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var it RunItem
		if err := rows.Scan(&it.ContactID, &it.State, &it.Detail, &it.ChangeID); err != nil {
			return nil, err
		}
		r.Items = append(r.Items, it)
	}
	return r, rows.Err()
}

// SetRun says what a run is doing now and why.
func (s *Service) SetRun(ctx context.Context, actor Actor, id int64, state, note string) error {
	return s.asOwner(ctx, actor, func(w *writer) error {
		_, err := w.tx.ExecContext(ctx, `UPDATE hunter_run SET state = ?, note = ? WHERE id = ?`, state, note, id)
		return err
	})
}

// ResumeRun carries a run on with a new limit. The people it failed on are tried again.
func (s *Service) ResumeRun(ctx context.Context, actor Actor, id int64, maxCredits float64) error {
	return s.asOwner(ctx, actor, func(w *writer) error {
		res, err := w.tx.ExecContext(ctx, `UPDATE hunter_run SET state = ?, note = '', max_credits = ? WHERE id = ? AND state <> ?`, RunRunning, maxCredits, id, RunClosed)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return fmt.Errorf("%w: there is no run to carry on", ErrNotFound)
		}
		_, err = w.tx.ExecContext(ctx, `UPDATE hunter_item SET state = ?, detail = '' WHERE run_id = ? AND state = ?`, ItemWaiting, id, ItemFailed)
		return err
	})
}

// RecordLookup files what happened to one person: their place in the run, the credits it took, and,
// when Hunter gave a clear answer, the memory of having asked. today is YYYY-MM-DD.
func (s *Service) RecordLookup(ctx context.Context, actor Actor, runID int64, item RunItem, credits float64, today string) error {
	return s.asOwner(ctx, actor, func(w *writer) error {
		if _, err := w.tx.ExecContext(ctx, `UPDATE hunter_item SET state = ?, detail = ?, change_id = ? WHERE run_id = ? AND contact_id = ?`,
			item.State, item.Detail, item.ChangeID, runID, item.ContactID); err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(ctx, `UPDATE hunter_run SET spent = spent + ? WHERE id = ?`, credits, runID); err != nil {
			return err
		}
		if item.State != ItemFound && item.State != ItemNothing && item.State != ItemBlocked {
			return nil
		}
		// A block is the person's own wish, so it is kept under every card merged into theirs: undoing
		// a merge must not let them be asked about again.
		ids := []string{item.ContactID}
		if item.State == ItemBlocked {
			f, err := loadFamily(ctx, w.tx)
			if err != nil {
				return err
			}
			for _, other := range f.order {
				if other != item.ContactID && f.root[other] == item.ContactID {
					ids = append(ids, other)
				}
			}
		}
		for _, id := range ids {
			if _, err := w.tx.ExecContext(ctx, `INSERT INTO hunter_asked (contact_id, asked_on, outcome) VALUES (?, ?, ?)
				ON CONFLICT (contact_id) DO UPDATE SET asked_on = excluded.asked_on, outcome = excluded.outcome
				WHERE hunter_asked.outcome <> 'blocked'`, id, today, item.State); err != nil {
				return err
			}
		}
		return nil
	})
}

// UndoRun takes back what a run filed, newest first. It returns how many people it took back and how
// many were left because something had changed since.
func (s *Service) UndoRun(ctx context.Context, actor Actor, id int64) (undone, kept int, err error) {
	run, err := s.LoadRun(ctx, id)
	if err != nil {
		return 0, 0, err
	}
	if run == nil {
		return 0, 0, fmt.Errorf("%w: there is no such run", ErrNotFound)
	}
	for i := len(run.Items) - 1; i >= 0; i-- {
		change := run.Items[i].ChangeID
		if change == 0 {
			continue
		}
		switch _, err := s.Undo(ctx, actor, change); {
		case err == nil:
			undone++
		case errors.Is(err, ErrConflict):
			kept++
		default:
			return undone, kept, err
		}
	}
	return undone, kept, nil
}
