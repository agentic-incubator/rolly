package core

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// What an agent is shown, and the changes it may make in one go (ADR-003).
//
// The owner's own screens read everything. An agent's reads go through this file, which leaves out
// what the owner has held back: fields marked "none", hidden people, merge receipts, photos and the
// invite draft. Searching, views and sorting are held to the same rule, because a search that finds
// someone by a held-back field gives that field away.

// Limits on one answer to an agent. There is no "give me everything" call.
const (
	AgentPageSize    = 25   // people or history entries in one answer, unless fewer are asked for
	AgentMaxPageSize = 50   //
	AgentHistory     = 20   // history entries that come with one person
	AgentGroupPage   = 10   // groups of possible duplicates in one answer
	AgentTextMax     = 4000 // characters of one piece of text; longer text is cut and marked
	agentRowText     = 300  // characters of a long text in a list of people
)

const cutMark = " …[cut]"

// sight is what one actor may read and change.
type sight struct {
	m     *meta.Meta
	agent bool
}

func (v sight) reads(key string) bool {
	fd, ok := v.m.Field(key)
	return ok && fd.Active && (!v.agent || fd.AgentAccess != meta.AccessNone)
}

func (v sight) writes(key string) bool {
	fd, ok := v.m.Field(key)
	return ok && fd.Active && (!v.agent || fd.AgentAccess == meta.AccessWrite)
}

func (v sight) readsAll(keys ...string) bool {
	for _, k := range keys {
		if !v.reads(k) {
			return false
		}
	}
	return true
}

func sightOf(m *meta.Meta, actor Actor) sight { return sight{m: m, agent: actor.Kind == KindAgent} }

// AgentSource is one source a person belongs to.
type AgentSource struct {
	Source   string `json:"source"`
	Label    string `json:"label"`
	Detail   string `json:"detail,omitempty"`
	LastSeen string `json:"last_seen,omitempty"`
}

// AgentEntry is one history entry, as an agent sees it.
type AgentEntry struct {
	ID        string `json:"id"`
	ContactID string `json:"contact_id,omitempty"`
	Name      string `json:"name,omitempty"`
	Date      string `json:"date"`
	Type      string `json:"type"`
	Text      string `json:"text"`
}

// AgentPerson is one person, as an agent sees them. Fields holds only what the owner lets agents read;
// a choice is given by its key, and AgentSchema says what each key is called.
type AgentPerson struct {
	ID              string         `json:"id"`
	Fields          map[string]any `json:"fields"`
	Sources         []AgentSource  `json:"sources,omitempty"`
	AlsoKnownAs     []string       `json:"also_known_as,omitempty"`
	Staff           bool           `json:"staff,omitempty"`
	AddedByHand     bool           `json:"added_by_hand,omitempty"`
	Interactions    int            `json:"interactions"`
	LastInteraction *AgentEntry    `json:"last_interaction,omitempty"`
}

// The fields a list of people shows. One person, asked for by id, shows every readable field.
var agentRowFields = []string{meta.FieldName, meta.FieldEmails, meta.FieldCompany, meta.FieldRole, meta.FieldLocation,
	meta.FieldCloseness, meta.FieldStatus, meta.FieldChannels}

func cutText(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + cutMark
	}
	return s
}

func cutValue(v any, limit int) any {
	switch t := v.(type) {
	case string:
		return cutText(t, limit)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = cutValue(item, limit)
		}
		return out
	case []string:
		out := make([]string, len(t))
		for i, item := range t {
			out[i] = cutText(item, limit)
		}
		return out
	}
	return v
}

func (sn *snapshot) agentPerson(v sight, p *person, full bool) AgentPerson {
	c := p.c
	out := AgentPerson{ID: c.ID, Fields: map[string]any{}, Staff: c.Staff, AddedByHand: c.AddedByOwner, Interactions: c.Interactions}
	limit := agentRowText
	if full {
		limit = AgentTextMax
	}
	for _, fd := range sn.m.Fields {
		if !v.reads(fd.Key) || (!full && !contains(agentRowFields, fd.Key)) {
			continue
		}
		val, ok := c.Fields[fd.Key]
		if !ok || val == nil {
			continue
		}
		if _, isNumber := number(val); !isNumber && empty(val) {
			continue
		}
		if b, isBool := val.(bool); isBool && !b {
			continue
		}
		out.Fields[fd.Key] = cutValue(val, limit)
	}
	for _, mem := range c.Memberships {
		src := AgentSource{Source: mem.Source, Label: sn.m.Label(meta.VocabSource, mem.Source), Detail: cutText(mem.Detail, agentRowText)}
		if full {
			src.LastSeen = mem.LastSeen
		}
		out.Sources = append(out.Sources, src)
	}
	if full && v.reads(meta.FieldName) {
		for _, a := range c.Aliases {
			out.AlsoKnownAs = append(out.AlsoKnownAs, cutText(a, agentRowText))
		}
	}
	if it := c.LastInteraction; it != nil {
		out.LastInteraction = &AgentEntry{ID: it.ID, Date: it.Date, Type: it.Type, Text: cutText(it.Text, limit)}
	}
	return out
}

// seen reports whether this actor may be shown a person at all.
func (v sight) seen(c *Contact) bool { return !v.agent || !c.Hidden }

// agentText returns the text a search looks through for one person. When the owner has held back a
// field the search box uses, an agent's search leaves that field out.
func (sn *snapshot) agentText(v sight) func(*person) string {
	whole := true
	for _, fd := range sn.m.Fields {
		if fd.Searchable && fd.Active && !v.reads(fd.Key) {
			whole = false
		}
	}
	if whole {
		return func(p *person) string { return p.search }
	}
	return func(p *person) string { return searchTextFor(sn.m, p.c, v.reads) }
}

// filterFields lists the fields a view's conditions read.
func filterFields(f meta.Filter) []string {
	switch f.Test {
	case "known", "evidence_level":
		return []string{meta.FieldEvidenceLvl}
	case "status_flag":
		return []string{meta.FieldStatus}
	case "closeness_flag":
		return []string{meta.FieldCloseness}
	case "invite_ready":
		return []string{meta.FieldStatus, meta.FieldCloseness}
	case "duplicates":
		return duplicateFields
	case "field":
		return []string{f.Field}
	case meta.TestAllOf:
		var out []string
		for _, sub := range f.Of {
			out = append(out, filterFields(sub)...)
		}
		return out
	}
	return nil
}

// duplicateFields are what the duplicate finder compares.
var duplicateFields = []string{meta.FieldName, meta.FieldEmails, meta.FieldLinks}

// sortFields are the fields each sort order reads.
var sortFields = map[string][]string{
	SortLast: {meta.FieldName}, SortFirst: {meta.FieldName}, SortRole: {meta.FieldRole}, SortCompany: {meta.FieldCompany},
	SortCloseness: {meta.FieldCloseness}, SortConnected: {meta.FieldLIConnected},
}

// offered reports whether a view is offered to this actor: it is switched on, it is not the list of
// hidden people, and none of its conditions reads a field held back from agents.
func (v sight) offered(view meta.View) bool {
	if !v.agent {
		return true
	}
	if !view.Active {
		return false
	}
	f, err := meta.ParseFilter(view.Filter)
	return err == nil && f.Test != "hidden" && v.readsAll(filterFields(f)...)
}

// AgentQuery selects people for an agent.
type AgentQuery struct {
	Search       string   // every word must be found
	Sources      []string // keys or labels of sources; a person in any one matches
	View         string   // a view's key or label; "" means everyone
	HasEmail     *bool    // nil means either
	IncludeStaff bool
	Sort         string // one of Sorts; "" means by last name
	Reverse      bool
	Offset       int
	Limit        int
}

// AgentPeople is one page of people.
type AgentPeople struct {
	Total      int           `json:"total"`
	Offset     int           `json:"offset"`
	NextOffset int           `json:"next_offset,omitempty"` // 0 when this is the last page
	People     []AgentPerson `json:"people"`
}

func pageSize(asked, usual, most int) int {
	if asked <= 0 {
		return usual
	}
	return min(asked, most)
}

// AgentSearch returns one page of the people a query selects, as the actor may see them. Hidden
// people and records merged into someone else are never returned.
func (s *Service) AgentSearch(ctx context.Context, actor Actor, q AgentQuery) (*AgentPeople, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	order := q.Sort
	if order == "" {
		order = SortLast
	}
	if !contains(Sorts, order) {
		return nil, fmt.Errorf("%w: there is no sort order %q. The orders are: %s", ErrInvalid, q.Sort, strings.Join(Sorts, ", "))
	}
	if !v.readsAll(sortFields[order]...) {
		return nil, fmt.Errorf("%w: the owner has not let agents read what the order %q sorts by", ErrNotAllowed, order)
	}
	var sources []string
	for _, name := range q.Sources {
		o, ok := sn.m.Option(meta.VocabSource, name)
		if !ok {
			o, ok = sn.m.OptionByLabel(meta.VocabSource, name)
		}
		if !ok {
			return nil, fmt.Errorf("%w: there is no source %q", ErrInvalid, name)
		}
		sources = append(sources, o.Key)
	}
	viewKey := ""
	if q.View != "" {
		view, ok := sn.viewNamed(q.View)
		if !ok || !v.offered(view) {
			return nil, fmt.Errorf("%w: there is no view %q", ErrInvalid, q.View)
		}
		viewKey = view.Key
	}
	test, onlyHidden, err := sn.viewTest(viewKey)
	if err != nil {
		return nil, err
	}
	if q.HasEmail != nil && !v.reads(meta.FieldEmails) {
		return nil, fmt.Errorf("%w: the owner has not let agents read emails", ErrNotAllowed)
	}
	words := pagerules.Fields(pagerules.Lower(q.Search))
	text := sn.agentText(v)
	picked := sn.pick(order, q.Reverse, sn.isDuplicatesView(viewKey), func(p *person) bool {
		c := p.c
		if c.MergedInto != "" || c.Hidden != onlyHidden || !v.seen(c) || (c.Staff && !q.IncludeStaff) || !test(p) {
			return false
		}
		if q.HasEmail != nil && (len(c.List(meta.FieldEmails)) > 0) != *q.HasEmail {
			return false
		}
		return inAnySource(p, sources) && hasEveryWord(text(p), words)
	})
	out := &AgentPeople{Total: len(picked), Offset: max(q.Offset, 0), People: []AgentPerson{}}
	limit := pageSize(q.Limit, AgentPageSize, AgentMaxPageSize)
	i := out.Offset
	for ; i < len(picked) && len(out.People) < limit; i++ {
		out.People = append(out.People, sn.agentPerson(v, picked[i], false))
	}
	if i < len(picked) {
		out.NextOffset = i
	}
	return out, nil
}

// viewNamed finds a view by its key or, failing that, by its label.
func (sn *snapshot) viewNamed(name string) (meta.View, bool) {
	for _, view := range sn.m.Views {
		if view.Key == name {
			return view, true
		}
	}
	for _, view := range sn.m.Views {
		if strings.EqualFold(view.Label, name) {
			return view, true
		}
	}
	return meta.View{}, false
}

// AgentCard is one person in full, with their newest history entries.
type AgentCard struct {
	Person       AgentPerson  `json:"person"`
	History      []AgentEntry `json:"history"`
	HistoryTotal int          `json:"history_total"`
	// AskedFor is set when the id asked for was merged into this person.
	AskedFor string `json:"asked_for,omitempty"`
}

// visible finds a person the actor may see. An id that was merged away leads to the main record.
func (sn *snapshot) visible(v sight, id string) (*person, error) {
	p := sn.byID[id]
	for hops := 0; p != nil && p.c.MergedInto != "" && hops < 10; hops++ {
		p = sn.byID[p.c.MergedInto]
	}
	if p == nil || p.c.MergedInto != "" || !v.seen(p.c) {
		return nil, fmt.Errorf("%w: there is no contact %q", ErrNotFound, id)
	}
	return p, nil
}

// AgentContact returns one person as the actor may see them.
func (s *Service) AgentContact(ctx context.Context, actor Actor, id string) (*AgentCard, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	p, err := sn.visible(v, id)
	if err != nil {
		return nil, err
	}
	card := &AgentCard{Person: sn.agentPerson(v, p, true), History: []AgentEntry{}}
	if p.c.ID != id {
		card.AskedFor = id
	}
	history, err := s.History(ctx, p.c.ID)
	if err != nil {
		return nil, err
	}
	card.HistoryTotal = len(history)
	for _, it := range history {
		if len(card.History) == AgentHistory {
			break
		}
		card.History = append(card.History, AgentEntry{ID: it.ID, Date: it.Date, Type: it.Type, Text: cutText(it.Text, AgentTextMax)})
	}
	return card, nil
}

// AgentHistoryQuery selects history entries.
type AgentHistoryQuery struct {
	ContactID string // "" means everyone
	Since     string // YYYY-MM-DD, inclusive
	Until     string // YYYY-MM-DD, inclusive
	Type      string // a key or label in the interaction type list
	Offset    int
	Limit     int
}

// AgentEntries is one page of history entries, newest first.
type AgentEntries struct {
	Total      int          `json:"total"`
	Offset     int          `json:"offset"`
	NextOffset int          `json:"next_offset,omitempty"`
	Entries    []AgentEntry `json:"entries"`
}

// AgentInteractions returns one page of history entries, newest first: one person's, or everyone's.
// Entries of hidden people, and of records merged into someone else, are left out.
func (s *Service) AgentInteractions(ctx context.Context, actor Actor, q AgentHistoryQuery) (*AgentEntries, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	where, args := `i.removed_at IS NULL AND c.merged_into IS NULL`, []any{}
	if v.agent {
		where += ` AND c.hidden = 0`
	}
	if q.ContactID != "" {
		p, err := sn.visible(v, q.ContactID)
		if err != nil {
			return nil, err
		}
		where, args = where+` AND i.contact_id = ?`, append(args, p.c.ID)
	}
	for _, bound := range []struct{ day, op, name string }{{q.Since, ">=", "since"}, {q.Until, "<=", "until"}} {
		if bound.day == "" {
			continue
		}
		if !validDate(bound.day) {
			return nil, fmt.Errorf("%w: %q must be a date written as YYYY-MM-DD", ErrInvalid, bound.name)
		}
		where, args = where+` AND i.happened_on `+bound.op+` ?`, append(args, bound.day)
	}
	if q.Type != "" {
		o, ok := sn.m.Option(meta.VocabType, q.Type)
		if !ok {
			o, ok = sn.m.OptionByLabel(meta.VocabType, q.Type)
		}
		if !ok {
			return nil, fmt.Errorf("%w: %q is not a kind of interaction", ErrInvalid, q.Type)
		}
		where, args = where+` AND i.type_key = ?`, append(args, o.Key)
	}
	out := &AgentEntries{Offset: max(q.Offset, 0), Entries: []AgentEntry{}}
	from := ` FROM interaction i JOIN contact c ON c.id = i.contact_id WHERE ` + where
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&out.Total); err != nil {
		return nil, err
	}
	limit := pageSize(q.Limit, AgentPageSize, AgentMaxPageSize)
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT i.contact_id, i.id, i.happened_on, i.type_key, i.body`+from+
		` ORDER BY i.happened_on DESC, i.logged_at DESC, i.id DESC LIMIT ? OFFSET ?`, append(args, limit, out.Offset)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	named := v.reads(meta.FieldName)
	for rows.Next() {
		var e AgentEntry
		if err := rows.Scan(&e.ContactID, &e.ID, &e.Date, &e.Type, &e.Text); err != nil {
			return nil, err
		}
		e.Text = cutText(e.Text, AgentTextMax)
		if p := sn.byID[e.ContactID]; p != nil && named {
			e.Name = p.c.Name()
		}
		out.Entries = append(out.Entries, e)
	}
	if next := out.Offset + len(out.Entries); next < out.Total {
		out.NextOffset = next
	}
	return out, rows.Err()
}

// AgentGroups is one page of groups of possible duplicates.
type AgentGroups struct {
	Total      int             `json:"total_groups"`
	Offset     int             `json:"offset"`
	NextOffset int             `json:"next_offset,omitempty"`
	Groups     [][]AgentPerson `json:"groups"`
}

// AgentDuplicates returns the records that may be the same person, a page of groups at a time. An
// agent can look; only the owner can merge.
func (s *Service) AgentDuplicates(ctx context.Context, actor Actor, offset, limit int) (*AgentGroups, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	if !v.readsAll(duplicateFields...) {
		return nil, fmt.Errorf("%w: the owner has not let agents read what duplicates are found by (name, emails and links)", ErrNotAllowed)
	}
	all, err := s.DuplicateGroups(ctx)
	if err != nil {
		return nil, err
	}
	// The duplicate finder already leaves out hidden and merged-away records. This checks again, by
	// the same rule every other answer to an agent uses, so that nobody an agent may not see can
	// reach it here if the finder ever changes. A group needs two people left to be a group, and
	// the count is taken afterwards, so it gives nothing away either.
	var groups [][]*person
	for _, ids := range all {
		var group []*person
		for _, id := range ids {
			if p := sn.byID[id]; p != nil && p.c.MergedInto == "" && v.seen(p.c) {
				group = append(group, p)
			}
		}
		if len(group) >= 2 {
			groups = append(groups, group)
		}
	}
	out := &AgentGroups{Total: len(groups), Offset: max(offset, 0), Groups: [][]AgentPerson{}}
	limit = pageSize(limit, AgentGroupPage, AgentPageSize)
	i := out.Offset
	for ; i < len(groups) && len(out.Groups) < limit; i++ {
		group := make([]AgentPerson, 0, len(groups[i]))
		for _, p := range groups[i] {
			group = append(group, sn.agentPerson(v, p, false))
		}
		out.Groups = append(out.Groups, group)
	}
	if i < len(groups) {
		out.NextOffset = i
	}
	return out, nil
}

// AgentChoice is one choice in a list.
type AgentChoice struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// AgentField describes one field an agent may read.
type AgentField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"`
	List     string `json:"list,omitempty"` // the list a choice is picked from
	MayWrite bool   `json:"may_write"`
	// Yours marks what the owner keeps about a person (closeness, notes), as against what is known
	// about the person themselves.
	Yours bool `json:"yours,omitempty"`
}

// AgentView is one saved view.
type AgentView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// AgentSchema says what exists right now: the fields, the choices in each list, the views. It changes
// whenever the owner changes the set-up, so tools are described from it on every request.
type AgentSchema struct {
	Today    string                   `json:"today"`
	MayWrite bool                     `json:"may_write"` // false for a read-only token
	Fields   []AgentField             `json:"fields"`
	Lists    map[string][]AgentChoice `json:"lists"`
	Views    []AgentView              `json:"views"`
	Sorts    []string                 `json:"sorts"`
	PageSize int                      `json:"page_size"`
	MaxPage  int                      `json:"max_page_size"`
}

// AgentSchema describes the rolodex to an actor.
func (s *Service) AgentSchema(ctx context.Context, actor Actor) (*AgentSchema, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	m := sn.m
	v := sightOf(m, actor)
	out := &AgentSchema{Today: s.today(), MayWrite: !actor.ReadOnly, Fields: []AgentField{}, Lists: map[string][]AgentChoice{},
		Views: []AgentView{}, Sorts: []string{}, PageSize: AgentPageSize, MaxPage: AgentMaxPageSize}
	lists := []string{meta.VocabType, meta.VocabSource}
	for _, fd := range m.Fields {
		if !v.reads(fd.Key) {
			continue
		}
		out.Fields = append(out.Fields, AgentField{Key: fd.Key, Label: fd.Label, Type: fd.Type, List: fd.VocabKey,
			MayWrite: !actor.ReadOnly && v.writes(fd.Key) && agentMayEdit(fd), Yours: fd.Layer == meta.LayerMine})
		if fd.VocabKey != "" && !contains(lists, fd.VocabKey) {
			lists = append(lists, fd.VocabKey)
		}
	}
	for _, key := range lists {
		vocab := m.Vocab(key)
		if vocab == nil {
			continue
		}
		choices := []AgentChoice{}
		for _, o := range vocab.Options {
			if o.Active {
				choices = append(choices, AgentChoice{Key: o.Key, Label: o.Label})
			}
		}
		out.Lists[key] = choices
	}
	for _, view := range m.Views {
		if v.offered(view) && view.Active {
			out.Views = append(out.Views, AgentView{Key: view.Key, Label: view.Label})
		}
	}
	for _, order := range Sorts {
		if v.readsAll(sortFields[order]...) {
			out.Sorts = append(out.Sorts, order)
		}
	}
	return out, nil
}

// agentMayEdit leaves out the record fields that nobody types in: rolly works them out, or an import
// supplies them. The edit form does not offer them to the owner either.
func agentMayEdit(fd meta.Field) bool {
	switch fd.Key {
	case meta.FieldOtherEmails, meta.FieldStaffGroup, meta.FieldEvidence, meta.FieldMergeNotes, meta.FieldEvidenceLvl,
		meta.FieldOnLinkedIn, meta.FieldLIConnected, meta.FieldLIHeadline, meta.FieldLIAbout:
		return false
	}
	return true
}

// ---- changes ----

// setFields changes several fields of one person inside the transaction that is already open:
// details about the person go into one edit, and the owner's own marks are set one by one. It returns
// the journal rows it wrote.
func (w *writer) setFields(contactID string, fields map[string]any) ([]int64, error) {
	if err := w.reachable(contactID); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	patch := EditPatch{Fields: map[string]any{}}
	var mine []string
	for _, key := range keys {
		fd, ok := w.m.Field(key)
		if !ok || !fd.Active {
			return nil, fmt.Errorf("%w: there is no field %q", ErrInvalid, key)
		}
		if fd.Layer == meta.LayerMine {
			mine = append(mine, key)
		} else {
			patch.Fields[key] = fields[key]
		}
	}
	var changes []int64
	if len(patch.Fields) > 0 {
		id, err := w.saveEdit(contactID, patch)
		if err != nil {
			return nil, err
		}
		if id != 0 {
			changes = append(changes, id)
		}
	}
	for _, key := range mine {
		id, err := w.setMine(contactID, key, fields[key])
		if err != nil {
			return nil, err
		}
		if id != 0 {
			changes = append(changes, id)
		}
	}
	return changes, nil
}

// SetFields changes several fields of one person at once. Either every field is changed or none is.
// It returns the journal rows, one for the person's details and one for each of the owner's marks.
func (s *Service) SetFields(ctx context.Context, actor Actor, contactID string, fields map[string]any) ([]int64, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: say which fields to change", ErrInvalid)
	}
	var changes []int64
	err := s.write(ctx, actor, func(w *writer) error {
		var err error
		changes, err = w.setFields(contactID, fields)
		return err
	})
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// AddContactWith adds a person by hand and fills in what is known about them, in one step.
func (s *Service) AddContactWith(ctx context.Context, actor Actor, name string, fields map[string]any) (id string, changes []int64, err error) {
	if pagerules.Trim(name) == "" {
		return "", nil, fmt.Errorf("%w: a new person needs a name", ErrInvalid)
	}
	err = s.write(ctx, actor, func(w *writer) error {
		var added int64
		id, added, err = w.addContact(name)
		if err != nil {
			return err
		}
		changes = []int64{added}
		if len(fields) == 0 {
			return nil
		}
		more, err := w.setFields(id, fields)
		changes = append(changes, more...)
		return err
	})
	if err != nil {
		return "", nil, err
	}
	return id, changes, nil
}

// AppendNote adds a line to the owner's notes about a person. It never replaces what is there.
func (s *Service) AppendNote(ctx context.Context, actor Actor, contactID, text string) (int64, error) {
	text = pagerules.Trim(text)
	if text == "" {
		return 0, fmt.Errorf("%w: say what to add to the notes", ErrInvalid)
	}
	if len([]rune(text)) > AgentTextMax {
		return 0, fmt.Errorf("%w: a note may be at most %d characters", ErrInvalid, AgentTextMax)
	}
	var changeID int64
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.reachable(contactID); err != nil {
			return err
		}
		mine, err := w.mine(contactID)
		if err != nil {
			return err
		}
		note := str(mine.Fields[meta.FieldNote])
		if note != "" {
			note += "\n"
		}
		changeID, err = w.putMine(contactID, meta.FieldNote, note+text)
		return err
	})
	return changeID, err
}

// ---- what agents changed ----

// Activity is one change an agent made, in plain words.
type Activity struct {
	ID        int64  `json:"id"`
	At        int64  `json:"at"`
	Token     string `json:"token"` // the token's name
	TokenID   string `json:"token_id"`
	ContactID string `json:"contact_id,omitempty"`
	Contact   string `json:"contact,omitempty"` // the person's name now; empty when they are gone
	What      string `json:"what"`
	Undone    bool   `json:"undone"`
	CanUndo   bool   `json:"can_undo"`
}

// AgentActivity lists what agents changed, newest first. before is the id to continue below; 0 starts
// at the newest. This is for the owner: it names people whatever the agents' own access is.
func (s *Service) AgentActivity(ctx context.Context, before int64, limit int) ([]Activity, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	query, args := `SELECT `+changeColumns+` FROM change WHERE actor_kind = ?`, []any{KindAgent}
	if before > 0 {
		query, args = query+` AND id < ?`, append(args, before)
	}
	rows, err := s.db.Reader().QueryContext(ctx, query+` ORDER BY id DESC LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		c, err := scanChange(rows)
		if err != nil {
			return nil, err
		}
		a := Activity{ID: c.ID, At: c.At, Token: c.ActorName, TokenID: c.TokenID, ContactID: c.ContactID,
			What: describeChange(sn.m, c), Undone: c.UndoneBy != 0, CanUndo: c.UndoneBy == 0 && c.Action != actUndo}
		if p := sn.byID[c.ContactID]; p != nil {
			a.Contact = p.c.Name()
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// describeChange says what one journal row did, in words the owner can read at a glance.
func describeChange(m *meta.Meta, c Change) string {
	var d changeDetail
	_ = json.Unmarshal(c.Detail, &d)
	quote := func(s string) string { return `"` + cutText(strings.Join(strings.Fields(s), " "), 80) + `"` }
	entry := func(raw json.RawMessage) string {
		var it Interaction
		_ = json.Unmarshal(raw, &it)
		return fmt.Sprintf("%s on %s: %s", m.Label(meta.VocabType, it.Type), it.Date, quote(it.Text))
	}
	label := func(key string) string {
		if fd, ok := m.Field(key); ok {
			return fd.Label
		}
		return key
	}
	switch c.Action {
	case actMineSet:
		fd, _ := m.Field(d.Field)
		var before, after any
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		if d.Field == meta.FieldNote {
			if added, ok := strings.CutPrefix(str(after), str(before)); ok && added != "" {
				return "Added to the notes: " + quote(added)
			}
			return "Changed the notes"
		}
		// What it was before helps the owner decide whether to take the change back.
		was := ""
		if s, isText := before.(string); before != nil && (len(list(before)) > 0 || (isText && s != "")) {
			was = ". It was " + quote(choiceWords(m, fd, before))
		}
		if after == nil {
			return "Cleared " + label(d.Field) + was
		}
		return "Set " + label(d.Field) + " to " + quote(choiceWords(m, fd, after)) + was
	case actEditSave:
		var before, after *recordData
		_ = json.Unmarshal(d.Before, &before)
		_ = json.Unmarshal(d.After, &after)
		var changed []string
		for _, fd := range m.Fields {
			var was, is any
			if before != nil {
				was = before.Fields[fd.Key]
			}
			if after != nil {
				is = after.Fields[fd.Key]
			}
			if !sameJSON(was, is) {
				changed = append(changed, fd.Label)
			}
		}
		if len(changed) == 0 {
			return "Changed this person's details"
		}
		return "Changed " + strings.Join(changed, ", ")
	case actContactAdd:
		return "Added this person"
	case actHistoryAdd:
		return "Logged: " + entry(d.After)
	case actHistoryUpdate:
		return "Corrected a history entry. It now reads: " + entry(d.After)
	case actHistoryRemove:
		return "Removed the history entry: " + entry(d.Before)
	case actUndo:
		return "Took back one of its own changes"
	}
	return "Made a change (" + c.Action + ")"
}

// choiceWords writes a field's value the way the owner reads it: a choice by its label.
func choiceWords(m *meta.Meta, fd meta.Field, v any) string {
	words := func(key string) string {
		if fd.VocabKey != "" {
			return m.Label(fd.VocabKey, key)
		}
		return key
	}
	if items := list(v); len(items) > 0 {
		out := make([]string, len(items))
		for i, item := range items {
			out[i] = words(item)
		}
		return strings.Join(out, ", ")
	}
	if s, ok := v.(string); ok {
		return words(s)
	}
	b, _ := json.Marshal(v)
	return string(b)
}
