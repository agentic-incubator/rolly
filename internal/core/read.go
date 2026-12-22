package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/agentic-incubator/rolly/internal/pagerules"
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
// Results are in the list's own order: by last name, then first name, sorted the way the page sorted
// them. total is how many people match in all.
func (s *Service) Find(ctx context.Context, query string, opt FindOptions) (people []*Contact, total int, err error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, 0, err
	}
	words := pagerules.Fields(pagerules.Lower(query))
	picked := sn.pick(SortLast, false, false, func(p *person) bool {
		c := p.c
		return c.MergedInto == "" && (opt.IncludeHidden || !c.Hidden) && (opt.IncludeStaff || !c.Staff) && hasEveryWord(p.search, words)
	})
	limit := opt.Limit
	if limit <= 0 || limit > MaxFind {
		limit = MaxFind
	}
	for i := max(opt.Offset, 0); i < len(picked) && len(people) < limit; i++ {
		people = append(people, picked[i].c)
	}
	return people, len(picked), nil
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

// LinkedInStatus counts the LinkedIn connections held: how many in all, how many are people already
// in the contact list, and how many are known from LinkedIn only.
func (s *Service) LinkedInStatus(ctx context.Context) (total, matched, alone int, err error) {
	err = s.db.Reader().QueryRowContext(ctx, `SELECT count(*), coalesce(sum(NOT EXISTS (
			SELECT 1 FROM record o WHERE o.contact_id = r.contact_id AND o.layer = 'source' AND o.source_kind NOT IN ('linkedin', 'hunter'))), 0)
		FROM record r WHERE r.layer = 'source' AND r.source_kind = 'linkedin'`).Scan(&total, &alone)
	return total, total - alone, alone, err
}
