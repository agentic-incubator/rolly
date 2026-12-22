package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// This file is the list: which people a set of filters selects, in which order, and how each row
// reads. The rules are the rolodex page's (its filtered, key, cmp and render functions), with the
// page's fixed lists replaced by the metadata. The web app and, later, the agent tools both ask here,
// so they always agree.

// Details filters.
const (
	DetailsAny       = ""
	DetailsEmail     = "email"
	DetailsNoEmail   = "no_email"
	DetailsMultiCore = "multi_core" // in two or more core sources
)

// Sort orders.
const (
	SortLast      = "last"
	SortFirst     = "first"
	SortRole      = "role"
	SortCompany   = "company"
	SortSource    = "source"
	SortRecent    = "recent"    // last interaction, newest first
	SortCloseness = "closeness" // closest first
	SortConnected = "connected" // LinkedIn connected date
)

// Sorts lists the sort orders, in the order the menu shows them.
var Sorts = []string{SortLast, SortFirst, SortRole, SortCompany, SortSource, SortRecent, SortCloseness, SortConnected}

// ListQuery is what the filter bar asks for.
type ListQuery struct {
	Search       string   // every word must be found in the person's searchable text
	Sources      []string // source keys; a person in any one of them matches
	View         string   // a view's key; "" means everyone
	Details      string   // one of the Details constants
	IncludeStaff bool     // staff are left out unless asked for
	Sort         string   // one of the Sort constants; "" means SortLast
	Reverse      bool     // the direction switch
	Offset       int
	Limit        int // at most MaxFind; 0 means MaxFind
}

// Tag is one small label on a row.
type Tag struct {
	Kind  string `json:"kind"` // "source", "closeness" or "channel"
	Label string `json:"label"`
}

// Dot colours. The names say what the colour means, not what it looks like.
const (
	DotMarked = "marked" // the owner has rated, noted or logged something
	DotKnown  = "known"  // an interaction was found
	DotActive = "active" // seen taking part
	DotPlain  = "plain"  // on a list only
)

// Row is one line of the list.
type Row struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Dot      string    `json:"dot"`
	Detail   string    `json:"detail"`
	Tags     []Tag     `json:"tags"`
	Photo    *PhotoRef `json:"photo,omitempty"`
	Initials string    `json:"initials"`
	Hue      int       `json:"hue"` // 0 to 359: the colour of the initials badge, steady per person
}

// Stats are the counters above the list.
type Stats struct {
	Selected  int `json:"selected"`   // how many people the filters select
	People    int `json:"people"`     // everyone who is not staff and not merged away
	WithEmail int `json:"with_email"` //
	MultiCore int `json:"multi_core"` // in two or more core sources
	Known     int `json:"known"`      // marked by the owner, or an interaction was found
	WithMarks int `json:"with_marks"` // records the owner has marked, noted or edited
}

// ListResult is one page of the list.
type ListResult struct {
	Total int   `json:"total"`
	Rows  []Row `json:"rows"`
	Stats Stats `json:"stats"`
	// Contacts are the same people as Rows, in full. The browser asks for one person at a time, so
	// they are not sent with the list.
	Contacts []*Contact `json:"-"`
}

// person is a contact with what the list needs worked out once.
type person struct {
	c       *Contact
	search  string
	first   string // lower-cased, for the page's sort
	last    string
	kFirst  string // collation keys of the two
	kLast   string
	sources map[string]bool
	core    int // how many core sources the person is in
}

// snapshot is everyone, as of one moment. It is rebuilt when the database changes.
type snapshot struct {
	version int64
	m       *meta.Meta
	people  []*person // in the order contacts first arrived
	byID    map[string]*person
	core    []meta.Option // the core sources, in list order

	dupOnce sync.Once
	dups    map[string]string // contact id -> the label of its duplicate group
}

// Revision is a number that changes whenever the database changes. The browser asks for it to learn
// that something changed elsewhere (another tab, an agent, an import).
func (s *Service) Revision(ctx context.Context) (int64, error) { return s.db.DataVersion(ctx) }

func (s *Service) snapshot(ctx context.Context) (*snapshot, error) {
	s.snapMu.Lock()
	defer s.snapMu.Unlock()
	version, err := s.db.DataVersion(ctx)
	if err != nil {
		return nil, err
	}
	if s.snap != nil && s.snap.version == version {
		return s.snap, nil
	}
	tx, err := s.db.Reader().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	m, err := meta.Load(ctx, tx)
	if err != nil {
		return nil, err
	}
	sn := &snapshot{version: version, m: m, byID: map[string]*person{}}
	coreKeys := map[string]bool{}
	for _, o := range m.Vocab(meta.VocabSource).Options {
		if o.Active && o.Flag(meta.FlagCore) {
			sn.core = append(sn.core, o)
			coreKeys[o.Key] = true
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.data, r.search_text, r.sort_first, r.sort_last FROM contact_resolved r JOIN contact c ON c.id = r.contact_id ORDER BY c.seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		p := &person{c: &Contact{}, sources: map[string]bool{}}
		if err := rows.Scan(&raw, &p.search, &p.first, &p.last); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), p.c); err != nil {
			return nil, err
		}
		p.kFirst, p.kLast = pagerules.CollationKey(p.first), pagerules.CollationKey(p.last)
		for _, mem := range p.c.Memberships {
			if !p.sources[mem.Source] && coreKeys[mem.Source] {
				p.core++
			}
			p.sources[mem.Source] = true
		}
		sn.people = append(sn.people, p)
		sn.byID[p.c.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	s.snap = sn
	return sn, nil
}

func (sn *snapshot) rated(p *person) bool {
	k := p.c.Str(meta.FieldCloseness)
	return k != "" && !sn.m.HasFlag(meta.VocabCloseness, k, meta.FlagUnrated)
}

func (sn *snapshot) known(p *person) bool {
	return p.c.Marked || sn.m.HasFlag(meta.VocabEvidence, p.c.Str(meta.FieldEvidenceLvl), meta.FlagKnown)
}

// inviteReady is the page's test for offering the newsletter invite: not staff, a status that does
// not rule it out, and either rated warm or closer or at least one logged interaction.
func (sn *snapshot) inviteReady(p *person) bool {
	c := p.c
	return !c.Staff && !sn.m.HasFlag(meta.VocabStatus, c.Str(meta.FieldStatus), meta.FlagBlocksInvite) &&
		(sn.m.HasFlag(meta.VocabCloseness, c.Str(meta.FieldCloseness), meta.FlagWarm) || c.Interactions > 0)
}

// viewTest turns a view into a test on one person. The hidden view is the only one that shows hidden
// people; onlyHidden says so.
func (sn *snapshot) viewTest(key string) (test func(*person) bool, onlyHidden bool, err error) {
	if key == "" {
		return func(*person) bool { return true }, false, nil
	}
	var view *meta.View
	for i := range sn.m.Views {
		if sn.m.Views[i].Key == key {
			view = &sn.m.Views[i]
		}
	}
	if view == nil {
		return nil, false, fmt.Errorf("%w: there is no view %q", ErrInvalid, key)
	}
	f, err := meta.ParseFilter(view.Filter)
	if err != nil {
		return nil, false, fmt.Errorf("the view %q has a filter rolly cannot read: %w", key, err)
	}
	test, err = sn.filterTest(key, f)
	return test, f.Test == "hidden", err
}

// filterTest turns one filter into a test on one person.
func (sn *snapshot) filterTest(view string, f meta.Filter) (func(*person) bool, error) {
	everyone := func(*person) bool { return true }
	switch f.Test {
	case "all", "hidden":
		return everyone, nil
	case "known":
		return sn.known, nil
	case "evidence_level":
		return func(p *person) bool { return p.c.Str(meta.FieldEvidenceLvl) == f.Key }, nil
	case "has_interaction":
		return func(p *person) bool { return p.c.Interactions > 0 }, nil
	case "invite_ready":
		return sn.inviteReady, nil
	case "status_flag":
		return func(p *person) bool { return sn.m.HasFlag(meta.VocabStatus, p.c.Str(meta.FieldStatus), f.Flag) }, nil
	case "closeness_flag":
		return func(p *person) bool { return sn.m.HasFlag(meta.VocabCloseness, p.c.Str(meta.FieldCloseness), f.Flag) }, nil
	case "marked":
		return func(p *person) bool { return p.c.Marked }, nil
	case "enriched":
		return func(p *person) bool { return p.c.Hunter != nil }, nil
	case "edited":
		return func(p *person) bool { return p.c.Edited || p.c.AddedByOwner }, nil
	case "duplicates":
		dups := sn.duplicates()
		return func(p *person) bool { _, ok := dups[p.c.ID]; return ok }, nil
	case meta.TestAllOf:
		tests := make([]func(*person) bool, 0, len(f.Of))
		for _, sub := range f.Of {
			t, err := sn.filterTest(view, sub)
			if err != nil {
				return nil, err
			}
			tests = append(tests, t)
		}
		return func(p *person) bool {
			for _, t := range tests {
				if !t(p) {
					return false
				}
			}
			return true
		}, nil
	case "field":
		fd, ok := sn.m.Field(f.Field)
		if !ok {
			return nil, fmt.Errorf("the view %q tests a field that does not exist: %q", view, f.Field)
		}
		return fieldTest(view, fd, f)
	}
	return nil, fmt.Errorf("the view %q uses a test rolly cannot work out: %q", view, f.Test)
}

// fieldTest compares one field of a person with a value. A field the owner has switched off still
// holds its values, so a view on it keeps working.
func fieldTest(view string, fd meta.Field, f meta.Filter) (func(*person) bool, error) {
	key := fd.Key
	switch f.Op {
	case meta.OpSet, meta.OpEmpty:
		want := f.Op == meta.OpSet
		if fd.Type == meta.TypeNumber { // 0 is a value
			return func(p *person) bool { _, ok := number(p.c.Fields[key]); return ok == want }, nil
		}
		return func(p *person) bool { return !empty(p.c.Fields[key]) == want }, nil
	case meta.OpIs:
		switch fd.Type {
		case meta.TypeBool:
			want := f.Value == "true"
			return func(p *person) bool { b, _ := p.c.Fields[key].(bool); return b == want }, nil
		case meta.TypeNumber:
			want, err := strconv.ParseFloat(strings.TrimSpace(f.Value), 64)
			if err != nil {
				return nil, fmt.Errorf("the view %q compares a number with %q", view, f.Value)
			}
			return func(p *person) bool { n, ok := number(p.c.Fields[key]); return ok && n == want }, nil
		}
		return func(p *person) bool { return p.c.Str(key) == f.Value || contains(p.c.List(key), f.Value) }, nil
	case meta.OpContains:
		want := pagerules.Lower(f.Value)
		return func(p *person) bool {
			return strings.Contains(pagerules.Lower(p.c.Str(key)+" "+strings.Join(p.c.List(key), " ")), want)
		}, nil
	case meta.OpBefore, meta.OpAfter:
		if !validDate(f.Value) {
			return nil, fmt.Errorf("the view %q compares a date with %q, which is not written as YYYY-MM-DD", view, f.Value)
		}
		before := f.Op == meta.OpBefore
		return func(p *person) bool {
			d := p.c.Str(key)
			return d != "" && ((before && d < f.Value) || (!before && d > f.Value))
		}, nil
	case meta.OpAtLeast, meta.OpAtMost:
		want, err := strconv.ParseFloat(strings.TrimSpace(f.Value), 64)
		if err != nil {
			return nil, fmt.Errorf("the view %q compares a number with %q", view, f.Value)
		}
		least := f.Op == meta.OpAtLeast
		return func(p *person) bool {
			n, ok := number(p.c.Fields[key])
			return ok && ((least && n >= want) || (!least && n <= want))
		}, nil
	}
	return nil, fmt.Errorf("the view %q uses a comparison rolly does not know: %q", view, f.Op)
}

// number reads a number field's value.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	}
	return 0, false
}

// isDuplicatesView reports whether a view is the duplicate finder, which has an order of its own.
func (sn *snapshot) isDuplicatesView(key string) bool {
	for _, v := range sn.m.Views {
		if v.Key == key {
			f, err := meta.ParseFilter(v.Filter)
			return err == nil && f.Test == "duplicates"
		}
	}
	return false
}

// sortKey is the page's key function: the text one sort order compares people by. An empty key means
// "nothing to sort by", and those people always go last.
func (sn *snapshot) sortKey(p *person, order string) string {
	switch order {
	case SortFirst:
		return p.first
	case SortRole:
		return pagerules.Lower(p.c.Str(meta.FieldRole))
	case SortCompany:
		return pagerules.Lower(p.c.Str(meta.FieldCompany))
	case SortRecent:
		if p.c.LastInteraction != nil {
			return p.c.LastInteraction.Date
		}
		return ""
	case SortConnected:
		return p.c.Str(meta.FieldLIConnected)
	case SortCloseness:
		if !sn.rated(p) {
			return ""
		}
		// Closest first when sorted upwards: a higher place in the list gives a smaller key.
		rank, _ := sn.m.Rank(meta.VocabCloseness, p.c.Str(meta.FieldCloseness))
		return fmt.Sprintf("%06d", 999999-rank)
	case SortSource:
		var labels []string
		for _, o := range sn.core {
			if p.sources[o.Key] {
				labels = append(labels, o.ShortLabel())
			}
		}
		return pagerules.Lower(strings.Join(labels, " + "))
	default:
		if p.last != "" {
			return p.last
		}
		return p.first
	}
}

type sortable struct {
	p     *person
	blank bool
	key   string // collation key of the sort key
	group string // collation key of the duplicate group's label, in the duplicates view
}

// List returns one page of the people a query selects, and the counters.
func (s *Service) List(ctx context.Context, q ListQuery) (*ListResult, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	order := q.Sort
	if order == "" {
		order = SortLast
	}
	if !contains(Sorts, order) {
		return nil, fmt.Errorf("%w: there is no sort order %q", ErrInvalid, q.Sort)
	}
	switch q.Details {
	case DetailsAny, DetailsEmail, DetailsNoEmail, DetailsMultiCore:
	default:
		return nil, fmt.Errorf("%w: there is no details filter %q", ErrInvalid, q.Details)
	}
	for _, key := range q.Sources {
		if _, ok := sn.m.Option(meta.VocabSource, key); !ok {
			return nil, fmt.Errorf("%w: there is no source %q", ErrInvalid, key)
		}
	}
	test, onlyHidden, err := sn.viewTest(q.View)
	if err != nil {
		return nil, err
	}
	words := pagerules.Fields(pagerules.Lower(q.Search))
	byGroup := sn.isDuplicatesView(q.View)

	picked := sn.pick(order, q.Reverse, byGroup, func(p *person) bool {
		c := p.c
		if c.MergedInto != "" || c.Hidden != onlyHidden || (c.Staff && !q.IncludeStaff) || !test(p) {
			return false
		}
		if !hasEveryWord(p.search, words) || !inAnySource(p, q.Sources) {
			return false
		}
		emails := len(c.List(meta.FieldEmails))
		switch q.Details {
		case DetailsEmail:
			return emails > 0
		case DetailsNoEmail:
			return emails == 0
		case DetailsMultiCore:
			return p.core >= 2
		}
		return true
	})

	res := &ListResult{Total: len(picked), Rows: []Row{}, Stats: sn.stats(len(picked))}
	limit := q.Limit
	if limit <= 0 || limit > MaxFind {
		limit = MaxFind
	}
	for i := max(q.Offset, 0); i < len(picked) && len(res.Rows) < limit; i++ {
		res.Rows = append(res.Rows, sn.row(picked[i]))
		res.Contacts = append(res.Contacts, picked[i].c)
	}
	return res, nil
}

// pick returns the people keep accepts, in the page's order for one sort: by the sort key, with
// people who have nothing to sort by last; then by last name; then by first name; then in the order
// they first arrived.
func (sn *snapshot) pick(order string, reverse, byGroup bool, keep func(*person) bool) []*person {
	var picked []sortable
	for _, p := range sn.people {
		if !keep(p) {
			continue
		}
		key := sn.sortKey(p, order)
		item := sortable{p: p, blank: key == "", key: pagerules.CollationKey(key)}
		if byGroup {
			item.group = pagerules.CollationKey(sn.duplicates()[p.c.ID])
		}
		picked = append(picked, item)
	}
	// "Last interaction" runs newest first, so its direction is turned round.
	reverse = reverse != (order == SortRecent)
	sort.SliceStable(picked, func(i, j int) bool {
		a, b := picked[i], picked[j]
		if a.group != b.group {
			return a.group < b.group
		}
		if a.blank != b.blank {
			return b.blank // people with nothing to sort by go last, whichever way the sort runs
		}
		if a.key != b.key {
			return (a.key < b.key) != reverse
		}
		if a.p.kLast != b.p.kLast {
			return a.p.kLast < b.p.kLast
		}
		return a.p.kFirst < b.p.kFirst
	})
	out := make([]*person, len(picked))
	for i, it := range picked {
		out[i] = it.p
	}
	return out
}

func hasEveryWord(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func inAnySource(p *person, keys []string) bool {
	if len(keys) == 0 {
		return true
	}
	for _, k := range keys {
		if p.sources[k] {
			return true
		}
	}
	return false
}

func (sn *snapshot) stats(selected int) Stats {
	st := Stats{Selected: selected}
	for _, p := range sn.people {
		c := p.c
		if c.Marked || c.Edited || c.AddedByOwner {
			st.WithMarks++
		}
		if c.Staff || c.MergedInto != "" {
			continue
		}
		st.People++
		if len(c.List(meta.FieldEmails)) > 0 {
			st.WithEmail++
		}
		if p.core >= 2 {
			st.MultiCore++
		}
		if sn.known(p) {
			st.Known++
		}
	}
	return st
}

// row builds one line of the list.
func (sn *snapshot) row(p *person) Row {
	c, m := p.c, sn.m
	r := Row{ID: c.ID, Name: c.Name(), Photo: c.Photo, Tags: []Tag{}}
	switch level := c.Str(meta.FieldEvidenceLvl); {
	case c.Marked:
		r.Dot = DotMarked
	case m.HasFlag(meta.VocabEvidence, level, meta.FlagKnown):
		r.Dot = DotKnown
	case level == "" || level == m.Default(meta.VocabEvidence):
		r.Dot = DotPlain
	default:
		r.Dot = DotActive
	}
	for _, o := range sn.core {
		if p.sources[o.Key] {
			r.Tags = append(r.Tags, Tag{Kind: "source", Label: o.ShortLabel()})
		}
	}
	if sn.rated(p) {
		r.Tags = append(r.Tags, Tag{Kind: "closeness", Label: m.Label(meta.VocabCloseness, c.Str(meta.FieldCloseness))})
	}
	for _, ch := range c.List(meta.FieldChannels) {
		r.Tags = append(r.Tags, Tag{Kind: "channel", Label: m.Label(meta.VocabChannel, ch)})
	}
	if c.Hunter != nil {
		r.Tags = append(r.Tags, Tag{Kind: "hunter", Label: "Hunter"})
	}
	r.Detail = sn.detail(c)
	r.Initials, r.Hue = Badge(c.ID, c.Name())
	return r
}

// detail is the grey line under a name: the latest interaction if there is one; otherwise the first
// email and the company or role; otherwise the chat handle; otherwise a note that there is nothing.
func (sn *snapshot) detail(c *Contact) string {
	if l := c.LastInteraction; l != nil {
		return "Last: " + l.Date + " " + sn.m.Label(meta.VocabType, l.Type) + " · " + l.Text
	}
	var parts []string
	if emails := c.List(meta.FieldEmails); len(emails) > 0 && emails[0] != "" {
		parts = append(parts, emails[0])
	}
	if company := c.Str(meta.FieldCompany); company != "" {
		parts = append(parts, company)
	} else if role := c.Str(meta.FieldRole); role != "" {
		parts = append(parts, role)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " · ")
	}
	if handle := c.Str(meta.FieldChatHandle); handle != "" {
		fd, _ := sn.m.Field(meta.FieldChatHandle)
		return fd.Label + " " + handle
	}
	return "No contact details yet"
}

// Badge returns the initials and the colour (a hue from 0 to 359) shown when a person has no photo.
// The colour comes from the id, so it stays the same when the name is corrected.
func Badge(id, name string) (initials string, hue int) {
	t := pagerules.NameTokens(name)
	initials = "?"
	if len(t) > 0 {
		initials = firstRune(t[0])
		if len(t) > 1 {
			initials += firstRune(t[len(t)-1])
		}
	}
	for _, r := range id {
		u := r
		if u > 0xffff { // the page hashes UTF-16 units; this is the first unit of a pair
			u = 0xd800 + (u-0x10000)>>10
		}
		hue = (hue*31 + int(u)) % 360
	}
	return strings.ToUpper(initials), hue
}

func firstRune(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

// duplicates is the page's duplicate finder. Two people are linked when they share a first and last
// name (ignoring case, accents and punctuation), or a LinkedIn profile and the first three letters of
// the first name, or an email. Links chain, so a group can be larger than two. Hidden, merged-away
// and staff records are left out. The label is what the group sorts by.
func (sn *snapshot) duplicates() map[string]string {
	sn.dupOnce.Do(func() {
		var live []*person
		for _, p := range sn.people {
			if p.c.MergedInto == "" && !p.c.Hidden && !p.c.Staff {
				live = append(live, p)
			}
		}
		parent := make([]int, len(live))
		for i := range parent {
			parent[i] = i
		}
		find := func(x int) int {
			for parent[x] != x {
				parent[x] = parent[parent[x]]
				x = parent[x]
			}
			return x
		}
		seen := map[string]int{}
		link := func(key string, i int) {
			if first, ok := seen[key]; ok {
				if a, b := find(first), find(i); a != b {
					parent[a] = b
				}
			} else {
				seen[key] = i
			}
		}
		tokens := make([][]string, len(live))
		for i, p := range live {
			t := pagerules.NameTokens(p.c.Name())
			tokens[i] = t
			if len(t) >= 2 {
				link("n:"+pagerules.FoldASCII(t[0])+"|"+pagerules.FoldASCII(t[len(t)-1]), i)
			}
			if len(t) > 0 {
				start := pagerules.FoldASCII(t[0])
				if len(start) > 3 {
					start = start[:3]
				}
				for _, u := range p.c.List(meta.FieldLinks) {
					if slug := pagerules.Slug(u); slug != "" {
						link("s:"+slug+"|"+start, i)
					}
				}
			}
			for _, e := range p.c.List(meta.FieldEmails) {
				link("e:"+pagerules.Lower(e), i)
			}
		}
		groups := map[int][]int{}
		for i := range live {
			root := find(i)
			groups[root] = append(groups[root], i)
		}
		sn.dups = map[string]string{}
		for _, members := range groups {
			if len(members) < 2 {
				continue
			}
			label, have := "", false
			for _, i := range members {
				t := tokens[i]
				name := " "
				if len(t) > 1 {
					name = t[len(t)-1] + " " + t[0]
				} else if len(t) == 1 {
					name = " " + t[0]
				}
				if !have || pagerules.CompareUTF16(name, label) < 0 {
					label, have = name, true
				}
			}
			label = pagerules.Lower(label)
			for _, i := range members {
				sn.dups[live[i].c.ID] = label
			}
		}
	})
	return sn.dups
}

// DuplicateGroups returns the possible duplicates: each group is the ids of records that may be the
// same person.
func (s *Service) DuplicateGroups(ctx context.Context) ([][]string, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	dups := sn.duplicates()
	byLabel := map[string][]string{}
	var labels []string
	for _, p := range sn.people {
		if label, ok := dups[p.c.ID]; ok {
			if byLabel[label] == nil {
				labels = append(labels, label)
			}
			byLabel[label] = append(byLabel[label], p.c.ID)
		}
	}
	sort.SliceStable(labels, func(i, j int) bool { return pagerules.Compare(labels[i], labels[j]) < 0 })
	out := make([][]string, 0, len(labels))
	for _, l := range labels {
		out = append(out, byLabel[l])
	}
	return out, nil
}
