package core

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// Invite is the newsletter helper for one person. rolly never sends anything: Text is a draft for the
// owner to copy and send themselves.
type Invite struct {
	Ready      bool   `json:"ready"`      // the invite may be offered
	Subscribed bool   `json:"subscribed"` // the person's status says they opted in
	Newsletter string `json:"newsletter"` // the newsletter's name, from settings
	Text       string `json:"text,omitempty"`
}

// Card is everything the contact card shows for one person.
type Card struct {
	Contact *Contact      `json:"contact"`
	Row     Row           `json:"row"`     // the person's line in the list: badge, tags, detail
	History []Interaction `json:"history"` // newest first
	Invite  Invite        `json:"invite"`
	SavedAt int64         `json:"saved_at,omitempty"` // when the owner's marks or edits were last saved
}

// Card returns one person's card.
func (s *Service) Card(ctx context.Context, id string) (*Card, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	p := sn.byID[id]
	if p == nil {
		return nil, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	card := &Card{Contact: p.c, Row: sn.row(p), Invite: sn.invite(p)}
	if card.History, err = s.History(ctx, id); err != nil {
		return nil, err
	}
	if card.History == nil {
		card.History = []Interaction{}
	}
	err = s.db.Reader().QueryRowContext(ctx, `SELECT coalesce(max(updated_at), 0) FROM record WHERE contact_id = ? AND layer IN ('mine', 'edit')`, id).Scan(&card.SavedAt)
	return card, err
}

// Words the invite uses when a setting or a fact is missing.
const (
	inviteNoName   = "there"
	inviteNoSource = "one of our courses"
	inviteNoLink   = "[your sign-up link]"
)

func (sn *snapshot) invite(p *person) Invite {
	m, c := sn.m, p.c
	inv := Invite{Newsletter: m.Setting(meta.SettingNewsletterName)}
	if m.HasFlag(meta.VocabStatus, c.Str(meta.FieldStatus), meta.FlagOptedIn) {
		inv.Subscribed = true
		return inv
	}
	if !sn.inviteReady(p) {
		return inv
	}
	inv.Ready = true
	first := inviteNoName
	if words := pagerules.Fields(c.Name()); len(words) > 0 {
		first = words[0]
	}
	where := inviteNoSource
	if len(c.Memberships) > 0 {
		mem := c.Memberships[0]
		where = mem.Source
		if o, ok := m.Option(meta.VocabSource, mem.Source); ok {
			where = o.ShortLabel()
		}
		if mem.Detail != "" {
			where += " " + mem.Detail
		}
	}
	hint := ""
	if c.LastInteraction != nil {
		hint = ", e.g. about: " + cutUTF16(c.LastInteraction.Text, 80)
	}
	link := m.Setting(meta.SettingSignupURL)
	if link == "" {
		link = inviteNoLink
	}
	inv.Text = strings.NewReplacer(
		"{first_name}", first,
		"{owner_name}", m.Setting(meta.SettingOwnerName),
		"{where}", where,
		"{hint}", hint,
		"{newsletter_name}", inv.Newsletter,
		"{signup_url}", link,
	).Replace(m.Setting(meta.SettingInviteTemplate))
	return inv
}

// cutUTF16 keeps the first n UTF-16 units of s, the way the page's slice did, but never half of a
// character.
func cutUTF16(s string, n int) string {
	units := utf16.Encode([]rune(s))
	if len(units) <= n {
		return s
	}
	if utf16.IsSurrogate(rune(units[n-1])) && units[n-1] < 0xdc00 {
		n-- // do not end on the first half of a pair
	}
	return string(utf16.Decode(units[:n]))
}

// MergeSide is one of the two records on the compare screen.
type MergeSide struct {
	Contact *Contact `json:"contact"`
	Row     Row      `json:"row"`
	Score   int      `json:"score"` // how much the record holds; the fuller one is suggested as the main
}

// MergePreview is the compare screen: both records, and which one rolly suggests keeping.
type MergePreview struct {
	Sides     []MergeSide `json:"sides"`
	Suggested string      `json:"suggested"` // the id of the record to keep as the main one
}

// score is the page's personScore: history counts most, then notes, a rating and an email, then the
// number of sources.
func (sn *snapshot) score(p *person) int {
	n := p.c.Interactions*3 + len(p.c.Memberships)
	if p.c.Str(meta.FieldNote) != "" {
		n += 2
	}
	if sn.rated(p) {
		n += 2
	}
	if len(p.c.List(meta.FieldEmails)) > 0 {
		n += 2
	}
	return n
}

// MergePreview compares two records before a merge. The first one is suggested as the main record
// unless the second holds more.
func (s *Service) MergePreview(ctx context.Context, ids ...string) (*MergePreview, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	if len(ids) < 2 || len(ids) > MergeMost {
		return nil, fmt.Errorf("%w: pick from 2 to %d people to merge", ErrInvalid, MergeMost)
	}
	var out MergePreview
	best := 0 // the highest score so far; a tie keeps the earlier one
	for i, id := range ids {
		if slices.Index(ids, id) != i {
			return nil, fmt.Errorf("%w: a record cannot be merged with itself", ErrInvalid)
		}
		p := sn.byID[id]
		if p == nil {
			return nil, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
		}
		if p.c.MergedInto != "" {
			return nil, fmt.Errorf("%w: %s has already been merged into another record", ErrInvalid, p.c.Name())
		}
		out.Sides = append(out.Sides, MergeSide{Contact: p.c, Row: sn.row(p), Score: sn.score(p)})
		if side := out.Sides[len(out.Sides)-1]; i == 0 || side.Score > best {
			best, out.Suggested = side.Score, id
		}
	}
	return &out, nil
}
