package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pacphi/rolly/internal/pagerules"
)

// Get returns one person as the owner sees them.
func (s *Service) Get(ctx context.Context, id string) (*Contact, error) {
	var raw string
	err := s.db.Reader().QueryRowContext(ctx, `SELECT data FROM contact_resolved WHERE contact_id = ?`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	if err != nil {
		return nil, err
	}
	var c Contact
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// FindOptions narrows a search.
type FindOptions struct {
	IncludeStaff  bool // staff are left out unless asked for, as on the page
	IncludeHidden bool
	Limit         int // at most MaxFind; 0 means MaxFind
	Offset        int
}

// MaxFind is the most people one search returns. There is no "give me everyone" call.
const MaxFind = 200

// Find is the keyword search. Every word of the query must appear somewhere in a person's name,
// emails, company, role, location or chat handle, or in the name of a record merged into them.
// People merged into someone else are never returned; the main record is.
//
// Results are ordered by last name, then first name. total is how many people match in all.
func (s *Service) Find(ctx context.Context, query string, opt FindOptions) (people []*Contact, total int, err error) {
	where := `root_id = ''`
	var args []any
	if !opt.IncludeHidden {
		where += ` AND hidden = 0`
	}
	if !opt.IncludeStaff {
		where += ` AND staff = 0`
	}
	for _, word := range pagerules.Fields(pagerules.Lower(query)) {
		where += ` AND instr(search_text, ?) > 0`
		args = append(args, word)
	}
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM contact_resolved WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := opt.Limit
	if limit <= 0 || limit > MaxFind {
		limit = MaxFind
	}
	// People with no name to sort by go last, as on the page.
	const sortKey = `CASE WHEN sort_last != '' THEN sort_last ELSE sort_first END`
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT data FROM contact_resolved WHERE `+where+
		` ORDER BY (`+sortKey+`) = '', `+sortKey+`, sort_last, sort_first, contact_id LIMIT ? OFFSET ?`, append(args, limit, max(opt.Offset, 0))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		var c Contact
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, 0, err
		}
		people = append(people, &c)
	}
	return people, total, rows.Err()
}

// Counts is a head count of what the database holds.
type Counts struct {
	Contacts     int `json:"contacts"`      // every record, including hidden and merged-away ones
	People       int `json:"people"`        // what the list shows by default: not staff, not hidden, not merged away
	Staff        int `json:"staff"`         //
	Hidden       int `json:"hidden"`        //
	MergedAway   int `json:"merged_away"`   //
	Interactions int `json:"interactions"`  // live history entries
	Photos       int `json:"photos"`        //
	Changes      int `json:"changes"`       // rows in the change journal
	LinkedInRows int `json:"linkedin_rows"` //
}

// Counts returns the head count.
func (s *Service) Counts(ctx context.Context) (Counts, error) {
	var c Counts
	err := s.db.Reader().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM contact),
		(SELECT count(*) FROM contact_resolved WHERE root_id = '' AND hidden = 0 AND staff = 0),
		(SELECT count(*) FROM contact_resolved WHERE staff = 1),
		(SELECT count(*) FROM contact WHERE hidden = 1),
		(SELECT count(*) FROM contact WHERE merged_into IS NOT NULL),
		(SELECT count(*) FROM interaction WHERE removed_at IS NULL),
		(SELECT count(*) FROM photo),
		(SELECT count(*) FROM change),
		(SELECT count(*) FROM record WHERE layer = 'source' AND source_kind = 'linkedin')`).
		Scan(&c.Contacts, &c.People, &c.Staff, &c.Hidden, &c.MergedAway, &c.Interactions, &c.Photos, &c.Changes, &c.LinkedInRows)
	return c, err
}

// CacheIsWhole reports whether every contact has a cached picture. rolly doctor uses it: a gap means
// a change was cut short, and Rebuild puts it right.
func (s *Service) CacheIsWhole(ctx context.Context) (bool, error) {
	var missing int
	err := s.db.Reader().QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM contact WHERE id NOT IN (SELECT contact_id FROM contact_resolved)) +
		(SELECT count(*) FROM contact_resolved WHERE contact_id NOT IN (SELECT id FROM contact))`).Scan(&missing)
	return missing == 0, err
}

// Rebuild works out every person's cached picture again from the layers.
func (s *Service) Rebuild(ctx context.Context) error {
	return s.write(ctx, Owner, func(w *writer) error {
		w.all = true
		return nil
	})
}
