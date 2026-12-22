package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// This file works out the picture of a person from the layers, in the same order the rolodex page
// did, because the order decides the answer:
//
//  1. Start from the first source record (the page's own data, or a LinkedIn row for someone who is
//     only on LinkedIn).
//  2. Lay the other source records over it. They fill gaps; they never replace what is there.
//  3. Apply the owner's edit. A field in the edit replaces the imported value whole.
//  4. Add the owner's marks.
//  5. Fold in the people merged into this one. The fold is worked out here on every read of the
//     layers and never stored, which is why an unmerge gives both people back unchanged.

// maxMergeHops is how long a chain of merges (A into B, B into C, ...) may be. The page stops at the
// same length; a longer chain or a loop is left unmerged rather than followed forever.
const maxMergeHops = 12

// family is the merge picture of the whole database: who everyone's final record is.
type family struct {
	rows  map[string]contactRow
	order []string          // every contact id, in the order contacts arrived
	root  map[string]string // contact id -> the record it was finally folded into (itself if none)
}

func loadFamily(ctx context.Context, tx *sql.Tx) (*family, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, seq, created_by, hidden, merged_into FROM contact ORDER BY seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	f := &family{rows: map[string]contactRow{}, root: map[string]string{}}
	for rows.Next() {
		var c contactRow
		var merged sql.NullString
		if err := rows.Scan(&c.id, &c.seq, &c.createdBy, &c.hidden, &merged); err != nil {
			return nil, err
		}
		c.mergedInto = merged.String
		f.rows[c.id] = c
		f.order = append(f.order, c.id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range f.order {
		f.root[id] = f.rootOf(id)
	}
	return f, nil
}

// rootOf follows merged_into to the final record, the way the page does.
func (f *family) rootOf(id string) string {
	t, hops := id, 0
	for {
		next := f.rows[t].mergedInto
		if next == "" {
			break
		}
		if hops >= maxMergeHops {
			hops++
			break
		}
		hops++
		if _, ok := f.rows[next]; !ok || next == t {
			break
		}
		t = next
	}
	if t != id && hops < maxMergeHops {
		return t
	}
	return id
}

// picture is a person part-way through being worked out.
type picture struct {
	row     contactRow
	fields  map[string]any
	members []Membership
	aliases []string
	edited  bool
	isNew   bool
	hunter  []recordData    // what Hunter said, this person first, then anyone merged in
	filled  map[string]bool // fields that hold something from Hunter
	edits   map[string]bool // fields the owner's edit gave a value
}

// rebuild works out the cached picture again for the given contacts and everyone in their merge
// families. A nil list means everyone.
func (s *Service) rebuild(ctx context.Context, tx *sql.Tx, m *meta.Meta, ids []string) error {
	fam, err := loadFamily(ctx, tx)
	if err != nil {
		return err
	}
	var targets []string
	if ids == nil {
		targets = fam.order
		for _, stmt := range []string{
			`DELETE FROM membership WHERE contact_id NOT IN (SELECT id FROM contact)`,
			`DELETE FROM contact_resolved WHERE contact_id NOT IN (SELECT id FROM contact)`,
		} {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return err
			}
		}
	} else {
		roots := map[string]bool{}
		for _, id := range ids {
			if r, ok := fam.root[id]; ok {
				roots[r] = true
			}
		}
		for _, id := range fam.order {
			if roots[fam.root[id]] {
				targets = append(targets, id)
			}
		}
		// A contact that was just removed has no row any more; its cache rows go too.
		for _, id := range ids {
			if _, ok := fam.rows[id]; !ok {
				if err := dropCache(ctx, tx, id); err != nil {
					return err
				}
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	var scope []string // nil = everyone
	if ids != nil {
		scope = targets
	}

	records, err := loadRecords(ctx, tx, scope)
	if err != nil {
		return err
	}
	history, err := loadHistorySummary(ctx, tx, scope)
	if err != nil {
		return err
	}
	photos, err := loadPhotoIndex(ctx, tx)
	if err != nil {
		return err
	}
	receipts, err := loadReceipts(ctx, tx)
	if err != nil {
		return err
	}

	pics := map[string]*picture{}
	for _, id := range targets {
		pics[id] = resolveLayers(m, fam.rows[id], records[id])
	}
	for _, id := range targets { // fold, in the order contacts arrived
		if root := fam.root[id]; root != id {
			fold(m, pics[root], pics[id])
		}
	}
	for _, id := range targets {
		p := pics[id]
		c := finish(m, p, fam.root[id], history[id], photos, receipts[id])
		if err := storeCache(ctx, tx, m, c, p); err != nil {
			return err
		}
	}
	return nil
}

// resolveLayers does steps 1 to 4: sources, edit, marks.
func resolveLayers(m *meta.Meta, row contactRow, recs []record) *picture {
	p := &picture{row: row, fields: map[string]any{}, filled: map[string]bool{}, edits: map[string]bool{}}
	var sources, hunter []record
	var edit, mine *recordData
	for i := range recs {
		switch recs[i].layer {
		case layerSource:
			if recs[i].kind == kindHunter {
				hunter = append(hunter, recs[i])
				continue
			}
			sources = append(sources, recs[i])
		case layerEdit:
			edit = &recs[i].data
		case layerMine:
			mine = &recs[i].data
		}
	}
	sort.SliceStable(sources, func(i, j int) bool { return kindOrder(sources[i].kind) < kindOrder(sources[j].kind) })
	for i, src := range sources {
		if i == 0 {
			for k, v := range src.data.Fields {
				p.fields[k] = v
			}
			if src.data.Memberships != nil {
				p.members = append(p.members, *src.data.Memberships...)
			}
			continue
		}
		enrich(m, p, src.data)
	}
	if len(sources) == 0 && edit != nil && edit.IsNew {
		p.fields[meta.FieldEvidence] = []string{textAddedByYou}
	}
	if edit != nil {
		p.isNew = edit.IsNew
		p.edited = !edit.IsNew
		for k, v := range edit.Fields {
			if v == nil {
				delete(p.fields, k)
			} else {
				p.fields[k] = v
				p.edits[k] = !empty(v)
			}
		}
		if edit.Memberships != nil {
			p.members = append([]Membership(nil), *edit.Memberships...)
		}
	}
	var noFill []string
	if edit != nil {
		noFill = edit.NoFill
	}
	for _, h := range hunter {
		layHunter(m, p, h.data, noFill)
	}
	if empty(p.fields[meta.FieldEvidenceLvl]) {
		p.fields[meta.FieldEvidenceLvl] = m.Default(meta.VocabEvidence)
	}
	if mine != nil {
		for k, v := range mine.Fields {
			if v == nil {
				delete(p.fields, k)
			} else {
				p.fields[k] = v
			}
		}
	}
	for field, vocab := range map[string]string{meta.FieldStatus: meta.VocabStatus, meta.FieldCloseness: meta.VocabCloseness} {
		if empty(p.fields[field]) {
			p.fields[field] = m.Default(vocab)
		}
	}
	return p
}

// kindOrder puts the page's own record first, so it is the base and LinkedIn fills its gaps.
func kindOrder(kind string) int {
	switch kind {
	case kindPage:
		return 0
	case kindLinkedIn:
		return 1
	}
	return 2
}

// enrich lays a further source record over the picture. It adds to lists, fills empty fields and
// appends the source's membership. The name and the evidence of the base record are left alone.
func enrich(m *meta.Meta, p *picture, d recordData) {
	for k, v := range d.Fields {
		switch k {
		case meta.FieldName, meta.FieldEvidence, meta.FieldEvidenceLvl:
			continue
		case meta.FieldLIConnected:
			continue // handled with "on LinkedIn" below
		case meta.FieldOnLinkedIn:
			// The latest LinkedIn row decides, as on the page, even when its date is blank.
			if !empty(v) {
				p.fields[k] = v
				if date := d.Fields[meta.FieldLIConnected]; empty(date) {
					delete(p.fields, meta.FieldLIConnected)
				} else {
					p.fields[meta.FieldLIConnected] = date
				}
			}
			continue
		case meta.FieldLIHeadline, meta.FieldLIAbout:
			if !empty(v) {
				p.fields[k] = v
			}
			continue
		}
		fd, _ := m.Field(k)
		if fd.IsList() {
			have := list(p.fields[k])
			out := append([]string(nil), have...)
			for _, item := range list(v) {
				if item == "" || listHas(fd.Type, out, item) {
					continue
				}
				out = append(out, item)
			}
			p.fields[k] = out
			continue
		}
		if empty(p.fields[k]) && !empty(v) {
			p.fields[k] = v
		}
	}
	if d.Memberships != nil {
		p.members = append(p.members, *d.Memberships...)
	}
}

// listHas reports whether a list already holds an item. Two links to the same LinkedIn profile count
// as the same link.
func listHas(fieldType string, items []string, item string) bool {
	if fieldType == meta.TypeLinks {
		if slug := pagerules.Slug(item); slug != "" {
			for _, it := range items {
				if pagerules.Slug(it) == slug {
					return true
				}
			}
			return false
		}
	}
	return contains(items, item)
}

// linkKey is how two links are compared when people are merged: by LinkedIn profile, else by the
// link in lower case.
func linkKey(link string) string {
	if slug := pagerules.Slug(link); slug != "" {
		return slug
	}
	return pagerules.Lower(link)
}

// fold is step 5: fold the picture of a merged-away person into the main record. Each field's
// on_merge rule in the metadata says how.
func fold(m *meta.Meta, a, s *picture) {
	// "On LinkedIn" and its date travel together: the main record takes both, or neither.
	if empty(a.fields[meta.FieldOnLinkedIn]) && !empty(s.fields[meta.FieldOnLinkedIn]) {
		a.fields[meta.FieldOnLinkedIn] = s.fields[meta.FieldOnLinkedIn]
		if v, ok := s.fields[meta.FieldLIConnected]; ok {
			a.fields[meta.FieldLIConnected] = v
		}
	}
	for _, fd := range m.Fields {
		if fd.Layer != meta.LayerRecord || fd.Key == meta.FieldOnLinkedIn || fd.Key == meta.FieldLIConnected {
			continue
		}
		av, sv := a.fields[fd.Key], s.fields[fd.Key]
		switch fd.OnMerge {
		case meta.MergeAlias:
			if name := str(sv); name != "" {
				a.aliases = append(a.aliases, name)
			}
		case meta.MergeFill:
			// What an import said beats what Hunter filled.
			if !empty(sv) && (empty(av) || a.filled[fd.Key] && !s.filled[fd.Key]) {
				a.fields[fd.Key] = sv
				a.filled[fd.Key] = s.filled[fd.Key]
			}
		case meta.MergeMinRank:
			ar, aok := m.Rank(fd.VocabKey, str(av))
			sr, sok := m.Rank(fd.VocabKey, str(sv))
			if sok && (!aok || sr < ar) {
				a.fields[fd.Key] = sv
			}
		case meta.MergeUnion:
			a.fields[fd.Key] = unionList(fd.Type, list(av), list(sv))
			a.filled[fd.Key] = a.filled[fd.Key] || s.filled[fd.Key]
		}
	}
	a.hunter = append(a.hunter, s.hunter...)
	for _, sm := range s.members {
		merged := false
		for i := range a.members {
			am := &a.members[i]
			if am.Source != sm.Source || am.Detail != sm.Detail {
				continue
			}
			am.SeenIn = uniq(append(append([]string(nil), am.SeenIn...), sm.SeenIn...))
			if sm.Posts > am.Posts {
				am.Posts = sm.Posts
			}
			if sm.LastSeen > am.LastSeen {
				am.LastSeen = sm.LastSeen
			}
			merged = true
			break
		}
		if !merged {
			a.members = append(a.members, sm)
		}
	}
}

func unionList(fieldType string, a, s []string) []string {
	switch fieldType {
	case meta.TypeEmails:
		all := make([]string, 0, len(a)+len(s))
		for _, e := range append(append([]string(nil), a...), s...) {
			all = append(all, pagerules.Lower(e))
		}
		return uniq(all)
	case meta.TypeLinks:
		out := append([]string(nil), a...)
		seen := map[string]bool{}
		for _, link := range a {
			seen[linkKey(link)] = true
		}
		for _, link := range s {
			if k := linkKey(link); !seen[k] {
				seen[k] = true
				out = append(out, link)
			}
		}
		return out
	}
	return uniq(append(append([]string(nil), a...), s...))
}

// historySummary is what the picture shows of a person's history: how many live entries, and the
// latest one.
type historySummary struct {
	count int
	last  *Interaction
}

func loadHistorySummary(ctx context.Context, tx *sql.Tx, ids []string) (map[string]historySummary, error) {
	query := `SELECT contact_id, id, happened_on, type_key, body, logged_at, from_contact FROM interaction WHERE removed_at IS NULL`
	var args []any
	if ids != nil && len(ids) <= 500 {
		in, a := inClause(ids)
		query, args = query+` AND contact_id IN `+in, a
	}
	// Newest first, the page's order: by date, then by when it was logged.
	rows, err := tx.QueryContext(ctx, query+` ORDER BY contact_id, happened_on DESC, logged_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]historySummary{}
	for rows.Next() {
		var it Interaction
		if err := rows.Scan(&it.ContactID, &it.ID, &it.Date, &it.Type, &it.Text, &it.At, &it.From); err != nil {
			return nil, err
		}
		h := out[it.ContactID]
		if h.count == 0 {
			first := it
			h.last = &first
		}
		h.count++
		out[it.ContactID] = h
	}
	return out, rows.Err()
}

// photoIndex is every photo on file: the owner's own by contact id, and imported ones by contact id
// or LinkedIn profile name.
type photoIndex struct {
	mine     map[string]PhotoRef
	imported map[string]PhotoRef
}

func loadPhotoIndex(ctx context.Context, tx *sql.Tx) (*photoIndex, error) {
	rows, err := tx.QueryContext(ctx, `SELECT origin, match_key, file, mime FROM photo`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ix := &photoIndex{mine: map[string]PhotoRef{}, imported: map[string]PhotoRef{}}
	for rows.Next() {
		var key string
		var ref PhotoRef
		if err := rows.Scan(&ref.Origin, &key, &ref.File, &ref.Mime); err != nil {
			return nil, err
		}
		if ref.Origin == photoMine {
			ix.mine[key] = ref
		} else {
			ix.imported[key] = ref
		}
	}
	return ix, rows.Err()
}

// of finds a person's photo: their own first, then an imported one filed under their id, then one
// filed under the LinkedIn profile of any of their links.
func (ix *photoIndex) of(id string, links []string) *PhotoRef {
	if ref, ok := ix.mine[id]; ok {
		return &ref
	}
	if ref, ok := ix.imported[id]; ok {
		return &ref
	}
	for _, link := range links {
		if slug := pagerules.Slug(link); slug != "" {
			if ref, ok := ix.imported[slug]; ok {
				return &ref
			}
		}
	}
	return nil
}

func loadReceipts(ctx context.Context, tx *sql.Tx) (map[string][]MergeReceipt, error) {
	rows, err := tx.QueryContext(ctx, `SELECT primary_id, receipt FROM merge ORDER BY merged_at, secondary_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]MergeReceipt{}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var r MergeReceipt
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// finish turns a worked-out picture into the Contact that is cached and handed out.
func finish(m *meta.Meta, p *picture, root string, h historySummary, photos *photoIndex, receipts []MergeReceipt) *Contact {
	c := &Contact{ID: p.row.id, Fields: map[string]any{}, Memberships: p.members, Aliases: p.aliases,
		Edited: p.edited, AddedByOwner: p.isNew, Hidden: p.row.hidden, Merged: receipts,
		Interactions: h.count, LastInteraction: h.last}
	for k, v := range p.fields {
		if !empty(v) || (v != nil && isNumber(v)) { // a number may be 0
			c.Fields[k] = v
		}
	}
	if c.Memberships == nil {
		c.Memberships = []Membership{}
	}
	if root != p.row.id {
		c.MergedInto = root
	}
	c.Hunter = hunterOf(p)
	c.Staff = c.Str(meta.FieldStaffGroup) != ""
	c.Photo = photos.of(c.ID, c.List(meta.FieldLinks))
	// "Marked" is the page's test: the owner has set a channel, a status, a note, a rating or a
	// history entry.
	status, closeness := c.Str(meta.FieldStatus), c.Str(meta.FieldCloseness)
	c.Marked = len(c.List(meta.FieldChannels)) > 0 ||
		(status != "" && status != m.Default(meta.VocabStatus)) ||
		c.Str(meta.FieldNote) != "" || h.count > 0 ||
		(closeness != "" && !m.HasFlag(meta.VocabCloseness, closeness, meta.FlagUnrated))
	return c
}

// searchText is what the search box looks through: the searchable fields in the order the metadata
// lists them, then the names of merged-in records, all in lower case.
func searchText(m *meta.Meta, c *Contact) string {
	return searchTextFor(m, c, func(string) bool { return true })
}

// searchTextFor is searchText with only the fields keep accepts. An agent's search uses it when the
// owner has held a searchable field back from agents.
func searchTextFor(m *meta.Meta, c *Contact, keep func(key string) bool) string {
	var parts []string
	for _, fd := range m.Fields {
		if !fd.Searchable || !fd.Active || !keep(fd.Key) {
			continue
		}
		if fd.IsList() {
			parts = append(parts, c.List(fd.Key)...)
		} else if s := c.Str(fd.Key); s != "" {
			parts = append(parts, s)
		}
	}
	text := pagerules.Lower(strings.Join(parts, " "))
	if len(c.Aliases) > 0 && keep(meta.FieldName) {
		text += " " + pagerules.Lower(strings.Join(c.Aliases, " "))
	}
	return text
}

func dropCache(ctx context.Context, tx *sql.Tx, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM membership WHERE contact_id = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM contact_resolved WHERE contact_id = ?`, id)
	return err
}

func storeCache(ctx context.Context, tx *sql.Tx, m *meta.Meta, c *Contact, p *picture) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	first, last := pagerules.FirstLast(c.Name())
	_, err = tx.ExecContext(ctx, `INSERT INTO contact_resolved (contact_id, data, sort_first, sort_last, search_text, root_id, hidden, staff) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (contact_id) DO UPDATE SET data = excluded.data, sort_first = excluded.sort_first, sort_last = excluded.sort_last,
			search_text = excluded.search_text, root_id = excluded.root_id, hidden = excluded.hidden, staff = excluded.staff`,
		c.ID, string(raw), first, last, searchText(m, c), c.MergedInto, p.row.hidden, c.Staff)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM membership WHERE contact_id = ?`, c.ID); err != nil {
		return err
	}
	for i, mem := range c.Memberships {
		seen, err := json.Marshal(append([]string{}, mem.SeenIn...))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO membership (contact_id, position, source_key, detail, seen_in, posts, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.ID, i, mem.Source, mem.Detail, string(seen), mem.Posts, mem.LastSeen); err != nil {
			return err
		}
	}
	return nil
}
