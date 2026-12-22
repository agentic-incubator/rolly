package enrich

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// Finding colleagues (docs/plans/hunter-colleagues.md). What a search finds is held in memory only:
// nothing about a stranger is stored until the owner ticks them.

// The most one search may return (the owner's choice), and what it starts at.
const (
	MostColleagues    = 10
	DefaultColleagues = 5
)

// Departments and Seniorities are Hunter's words for what may be asked.
var (
	Departments = []string{"executive", "it", "finance", "management", "sales", "legal", "support", "hr", "marketing",
		"communication", "education", "design", "health", "operations", "product", "research", "consulting", "administrative", "procurement"}
	Seniorities = []string{"junior", "senior", "executive"}
)

// Mail services anyone can sign up to say nothing about where a person works.
var freeMail = []string{"gmail.com", "googlemail.com", "yahoo.com", "yahoo.co.uk", "ymail.com", "hotmail.com", "hotmail.co.uk",
	"outlook.com", "live.com", "msn.com", "icloud.com", "me.com", "mac.com", "aol.com", "proton.me", "protonmail.com",
	"gmx.com", "gmx.net", "mail.com", "zoho.com", "yandex.com", "comcast.net", "verizon.net", "att.net", "btinternet.com"}

// Place is where a person works, as far as their card says. Domain is "" when only a personal
// address is there, and the owner is asked.
type Place struct {
	Domain  string `json:"domain"`
	Company string `json:"company"`
}

// PlaceOf reads it from a card.
func PlaceOf(c *core.Contact) Place {
	p := Place{Company: c.Str(meta.FieldCompany)}
	for _, email := range c.List(meta.FieldEmails) {
		if _, after, ok := strings.Cut(email, "@"); ok {
			if d := domain(after); d != "" && !slices.Contains(freeMail, d) {
				p.Domain = d
				break
			}
		}
	}
	return p
}

func (s *Service) colleagueClient(ctx context.Context, typed string) (*hunter.Client, *meta.Meta, string, error) {
	m, err := s.Core.Meta(ctx)
	if err != nil {
		return nil, nil, "", err
	}
	d := domain(typed)
	if d == "" || slices.Contains(freeMail, d) {
		return nil, nil, "", fmt.Errorf("%w: give the company's web address, such as example.com", core.ErrInvalid)
	}
	c, err := s.client(m)
	return c, m, d, err
}

// hunterSays turns what went wrong with Hunter into words for the screen.
func hunterSays(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %s", core.ErrInvalid, err.Error())
}

// Count asks how many people Hunter knows there. It costs nothing.
func (s *Service) Count(ctx context.Context, typed string) (hunter.Counts, error) {
	c, _, d, err := s.colleagueClient(ctx, typed)
	if err != nil {
		return hunter.Counts{}, err
	}
	out, err := c.Count(ctx, d)
	if errors.Is(err, hunter.ErrNotFound) {
		return hunter.Counts{}, nil
	}
	return out, hunterSays(err)
}

// Wanted is what the owner asked for.
type Wanted struct {
	Domain      string   `json:"domain"`
	Departments []string `json:"departments"`
	Seniority   []string `json:"seniority"`
	Titles      string   `json:"titles"` // job titles, with commas between
	Limit       int      `json:"limit"`
}

// Candidate is one person found, not yet in the rolodex unless HaveID says so.
type Candidate struct {
	N     int    `json:"n"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	Email string `json:"email"`
	Score int    `json:"score"`
	Guess bool   `json:"guess"`
	// HaveID is the person already in the rolodex, when there is one.
	HaveID string `json:"have_id,omitempty"`

	phone string
}

// Found is one search's answer.
type Found struct {
	Search  string      `json:"search"` // names this answer when adding from it
	Company string      `json:"company"`
	People  []Candidate `json:"people"`
	Credits float64     `json:"credits"`

	changes []int64
}

// Find searches. It costs up to one credit for each person returned.
func (s *Service) Find(ctx context.Context, want Wanted) (*Found, error) {
	c, m, d, err := s.colleagueClient(ctx, want.Domain)
	if err != nil {
		return nil, err
	}
	for _, x := range want.Departments {
		if !slices.Contains(Departments, x) {
			return nil, fmt.Errorf("%w: there is no department %q", core.ErrInvalid, x)
		}
	}
	for _, x := range want.Seniority {
		if !slices.Contains(Seniorities, x) {
			return nil, fmt.Errorf("%w: there is no seniority %q", core.ErrInvalid, x)
		}
	}
	var titles []string
	for _, t := range strings.Split(want.Titles, ",") {
		if t = strings.Join(strings.Fields(t), " "); t != "" && len(titles) < 10 {
			titles = append(titles, t)
		}
	}
	limit := want.Limit
	if limit <= 0 {
		limit = DefaultColleagues
	}
	limit = min(limit, MostColleagues, number(m, meta.SettingHunterMaxCredits))
	company, people, credits, err := c.Colleagues(ctx, hunter.Search{Domain: d, Departments: want.Departments,
		Seniority: want.Seniority, Titles: titles, Limit: limit})
	if err != nil && !errors.Is(err, hunter.ErrNotFound) {
		return nil, hunterSays(err)
	}
	out := &Found{Search: rand.Text(), Company: company, People: []Candidate{}, Credits: credits}
	for _, p := range people {
		name := strings.TrimSpace(p.First + " " + p.Last)
		if name == "" || p.Email == "" {
			continue
		}
		out.People = append(out.People, Candidate{N: len(out.People), Name: name, Role: p.Role, Email: p.Email, Score: p.Score, Guess: p.Guess, phone: p.Phone})
	}
	if err := s.markHeld(ctx, out); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.found = out
	s.mu.Unlock()
	return out, nil
}

// markHeld says which of them are already here, by email, or by name at the same company. Hidden
// people and staff count: the owner has them.
func (s *Service) markHeld(ctx context.Context, found *Found) error {
	visible, err := s.People(ctx, Who{Staff: true})
	if err != nil {
		return err
	}
	res, err := s.Core.List(ctx, core.ListQuery{View: "hidden", IncludeStaff: true, Limit: core.MaxFind})
	if err == nil {
		visible = append(visible, res.Contacts...)
	}
	for i := range found.People {
		p := &found.People[i]
		for _, c := range visible {
			if slices.ContainsFunc(c.List(meta.FieldEmails), func(e string) bool { return strings.EqualFold(e, p.Email) }) ||
				sameName(c.Name(), p.Name) && found.Company != "" && strings.EqualFold(c.Str(meta.FieldCompany), found.Company) {
				p.HaveID = c.ID
				break
			}
		}
	}
	return nil
}

func (s *Service) last(search string) (*Found, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found == nil || s.found.Search != search {
		return nil, fmt.Errorf("%w: those results are gone. Search again", core.ErrNotFound)
	}
	return s.found, nil
}

// Forget drops what the last search found.
func (s *Service) Forget() {
	s.mu.Lock()
	s.found = nil
	s.mu.Unlock()
}

// Add puts the ticked people in the rolodex: each is the owner's own addition, with what Hunter
// said laid over it, so it carries the Hunter tag.
func (s *Service) Add(ctx context.Context, search string, picked []int) (added int, err error) {
	found, err := s.last(search)
	if err != nil {
		return 0, err
	}
	if len(picked) == 0 {
		return 0, fmt.Errorf("%w: tick at least one person", core.ErrInvalid)
	}
	if s.Backup != nil {
		if err := s.Backup(ctx); err != nil {
			return 0, fmt.Errorf("a copy could not be saved first, so nobody was added: %w", err)
		}
	}
	for _, n := range picked {
		s.mu.Lock()
		var p Candidate
		ok := n >= 0 && n < len(found.People) && found.People[n].HaveID == ""
		if ok {
			p = found.People[n]
		}
		s.mu.Unlock()
		if !ok {
			continue
		}
		id, changes, err := s.Core.AddContactWith(ctx, core.Owner, p.Name, nil)
		if err != nil {
			return added, err
		}
		in := core.Enrichment{Fields: map[string]any{meta.FieldEmails: []any{p.Email}},
			Lookup: core.Lookup{Date: s.now().Format(time.DateOnly), Kind: "domain_search", Score: p.Score, Name: p.Name}}
		if p.Guess {
			in.Lookup.Email = "inferred"
		}
		if p.Role != "" {
			in.Fields[meta.FieldRole] = p.Role
		}
		if found.Company != "" {
			in.Fields[meta.FieldCompany] = found.Company
		}
		if p.phone != "" {
			in.Fields[meta.FieldPhones] = []any{p.phone}
		}
		change, err := s.Core.AddEnrichment(ctx, core.Owner, id, in)
		if err != nil {
			return added, err
		}
		s.mu.Lock()
		found.People[n].HaveID = id
		found.changes = append(found.changes, append(changes, change)...)
		s.mu.Unlock()
		added++
	}
	return added, nil
}

// UndoAdd takes back the people just added. One changed since is left.
func (s *Service) UndoAdd(ctx context.Context, search string) (kept int, err error) {
	found, err := s.last(search)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	changes := slices.Clone(found.changes)
	found.changes = nil
	s.mu.Unlock()
	for i := len(changes) - 1; i >= 0; i-- {
		if _, err := s.Core.Undo(ctx, core.Owner, changes[i]); err != nil {
			if !errors.Is(err, core.ErrConflict) {
				return kept, err
			}
			kept++
		}
	}
	s.Forget()
	return kept, nil
}
