package enrich

import (
	"context"
	"fmt"

	"github.com/agentic-incubator/rolly/internal/core"
)

// Who says which people: one by id, the ones the owner ticked, or whoever the rolodex's own list filters pick. An empty filter
// is everyone who is not hidden or staff. There is no other search language.
type Who struct {
	ID      string   `json:"id,omitempty"`
	IDs     []string `json:"ids,omitempty"`
	Search  string   `json:"q,omitempty"`
	Sources []string `json:"sources,omitempty"`
	View    string   `json:"view,omitempty"`
	Details string   `json:"details,omitempty"`
	Staff   bool     `json:"staff,omitempty"`
}

// People reads them.
func (s *Service) People(ctx context.Context, who Who) ([]*core.Contact, error) {
	if who.ID != "" {
		card, err := s.Core.Card(ctx, who.ID)
		if err != nil {
			return nil, err
		}
		return []*core.Contact{card.Contact}, nil
	}
	if len(who.IDs) > 0 {
		var out []*core.Contact
		seen := map[string]bool{}
		for _, id := range who.IDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			card, err := s.Core.Card(ctx, id)
			if err != nil {
				return nil, err
			}
			out = append(out, card.Contact)
		}
		return out, nil
	}
	q := core.ListQuery{Search: who.Search, Sources: who.Sources, View: who.View, Details: who.Details, IncludeStaff: who.Staff, Limit: core.MaxFind}
	var out []*core.Contact
	for {
		q.Offset = len(out)
		res, err := s.Core.List(ctx, q)
		if err != nil {
			return nil, fmt.Errorf("the list could not be read: %w", err)
		}
		out = append(out, res.Contacts...)
		if len(res.Contacts) == 0 || len(out) >= res.Total {
			return out, nil
		}
	}
}

// Line is one person in a run, as the results show them.
type Line struct {
	core.RunItem
	Name   string              `json:"name"`
	Hunter *core.ContactHunter `json:"hunter,omitempty"` // what is filed for them now
}

// Report is a run in full.
type Report struct {
	core.Run
	Lines   []Line `json:"lines"`
	Working bool   `json:"working"`
}

// Report reads a run; id 0 is the newest. It is nil when there has never been one, or the newest
// was closed.
func (s *Service) Report(ctx context.Context, id int64) (*Report, error) {
	run, err := s.Core.LoadRun(ctx, id)
	if err != nil || run == nil || id == 0 && run.State == core.RunClosed {
		return nil, err
	}
	out := &Report{Run: *run, Lines: []Line{}, Working: s.Working()}
	// A run that says it is running while nothing works it was cut off, say by rolly stopping.
	if out.State == core.RunRunning && !out.Working {
		out.State, out.Note = core.RunPaused, "rolly stopped before this finished."
	}
	for _, item := range run.Items {
		card, err := s.Core.Card(ctx, item.ContactID)
		if err != nil {
			return nil, err
		}
		line := Line{RunItem: item, Name: card.Contact.Name()}
		if item.State == core.ItemFound {
			line.Hunter = card.Contact.Hunter
		}
		out.Lines = append(out.Lines, line)
	}
	out.Items = nil
	return out, nil
}
