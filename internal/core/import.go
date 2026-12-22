package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// What to do with the owner's marks when the page's data is imported.
const (
	// MarksFirst brings marks in only for people rolly holds nothing of the owner's about yet. It is
	// the default, and it is what makes importing twice safe: work done in rolly is never overwritten.
	MarksFirst = "first"
	// MarksSkip leaves all marks alone.
	MarksSkip = "skip"
	// MarksReplace throws away what rolly holds of the owner's for each person in the marks file, and
	// takes the file's version instead.
	MarksReplace = "replace"
)

// ImportSummary says what an import did, in numbers. It is shown to the owner and kept with the run.
type ImportSummary struct {
	Kind   string `json:"kind"` // page, linkedin or photos
	Source string `json:"source"`

	ContactsInFile  int `json:"contacts_in_file,omitempty"`
	ContactsAdded   int `json:"contacts_added,omitempty"`
	ContactsUpdated int `json:"contacts_updated,omitempty"`
	// ContactsNotInFile counts people an earlier import brought in who are not in this file. They are
	// kept.
	ContactsNotInFile int `json:"contacts_not_in_file,omitempty"`

	LinkedInInFile   int `json:"linkedin_in_file,omitempty"`
	LinkedInAdded    int `json:"linkedin_added,omitempty"`
	LinkedInUpdated  int `json:"linkedin_updated,omitempty"`
	LinkedInRedacted int `json:"linkedin_redacted,omitempty"` // rows with no name: LinkedIn withholds some
	LinkedInTotal    int `json:"linkedin_total,omitempty"`
	LinkedInMatched  int `json:"linkedin_matched,omitempty"` // connections that are people already here
	LinkedInAlone    int `json:"linkedin_alone,omitempty"`   // connections known only from LinkedIn
	// LinkedInHeld counts connections that now match another person but were left where they are,
	// because their own record carries the owner's marks. The duplicate finder will pair them up.
	LinkedInHeld int `json:"linkedin_held,omitempty"`

	MarksInFile   int `json:"marks_in_file,omitempty"`
	MarksImported int `json:"marks_imported,omitempty"`
	MarksKept     int `json:"marks_kept,omitempty"` // people whose marks in rolly were left as they are
	// MarksOrphaned counts marks for an id that no contact has. They are not imported; OrphanIDs
	// lists the first of them.
	MarksOrphaned int      `json:"marks_orphaned,omitempty"`
	OrphanIDs     []string `json:"orphan_ids,omitempty"`
	PeopleByOwner int      `json:"people_added_by_owner,omitempty"`
	Interactions  int      `json:"interactions,omitempty"`
	Merges        int      `json:"merges,omitempty"`
	OwnPhotos     int      `json:"own_photos,omitempty"`

	PhotosInFile  int `json:"photos_in_file,omitempty"`
	PhotosStored  int `json:"photos_stored,omitempty"`
	PhotosSkipped int `json:"photos_skipped,omitempty"` // not a usable picture

	// ChoicesAdded lists labels the lists had not seen before, by list. Each was added as a new
	// choice with no special meaning; the owner can give it one in the admin screens.
	ChoicesAdded map[string][]string `json:"choices_added,omitempty"`
	Notes        []string            `json:"notes,omitempty"`
}

const maxListed = 50

func (sum *ImportSummary) note(format string, args ...any) {
	if len(sum.Notes) < maxListed {
		sum.Notes = append(sum.Notes, fmt.Sprintf(format, args...))
	}
}

// choice turns a label from an import into the key of a choice, adding the choice when the list has
// never seen the label.
func (w *writer) choice(sum *ImportSummary, vocab, label string) (string, error) {
	label = pagerules.Trim(label)
	if label == "" {
		return "", nil
	}
	key, added, err := w.m.EnsureOption(w.ctx, w.tx, vocab, label, nil)
	if err != nil {
		return "", err
	}
	if added {
		if sum.ChoicesAdded == nil {
			sum.ChoicesAdded = map[string][]string{}
		}
		sum.ChoicesAdded[vocab] = append(sum.ChoicesAdded[vocab], label)
	}
	return key, nil
}

func (w *writer) choices(sum *ImportSummary, vocab string, labels []string) ([]string, error) {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		key, err := w.choice(sum, vocab, l)
		if err != nil {
			return nil, err
		}
		if key != "" && !contains(out, key) {
			out = append(out, key)
		}
	}
	return out, nil
}

// levelKey maps the page's evidence number (1, 2 or 3) to a choice by its rank.
func levelKey(m *meta.Meta, level int) string {
	for _, o := range m.Vocab(meta.VocabEvidence).Options {
		if o.Rank == level {
			return o.Key
		}
	}
	return m.Default(meta.VocabEvidence)
}

func (w *writer) memberships(sum *ImportSummary, lines []pagedata.Membership) ([]Membership, error) {
	out := make([]Membership, 0, len(lines))
	for _, l := range lines {
		key, err := w.choice(sum, meta.VocabSource, l.Name)
		if err != nil {
			return nil, err
		}
		if key == "" {
			continue
		}
		out = append(out, Membership{Source: key, Detail: l.Cohort, SeenIn: l.Where, Posts: l.Posts, LastSeen: l.Last})
	}
	return out, nil
}

// pageRecord turns one of the page's contacts into a source record.
func (w *writer) pageRecord(sum *ImportSummary, c pagedata.Contact) (*recordData, error) {
	f := map[string]any{}
	text := func(key string, v *string) {
		if v != nil && *v != "" {
			f[key] = *v
		}
	}
	items := func(key string, v []string) {
		if len(v) > 0 {
			f[key] = v
		}
	}
	text(meta.FieldName, &c.Name)
	items(meta.FieldEmails, c.Emails)
	items(meta.FieldOtherEmails, c.OtherEmails)
	text(meta.FieldCompany, c.Company)
	text(meta.FieldRole, c.Role)
	text(meta.FieldLocation, c.Location)
	text(meta.FieldChatHandle, c.ChatHandle)
	items(meta.FieldLinks, c.Links)
	text(meta.FieldStaffGroup, c.Staff)
	items(meta.FieldEvidence, c.Evidence)
	items(meta.FieldMergeNotes, c.MergeNotes)
	f[meta.FieldEvidenceLvl] = levelKey(w.m, c.Level)
	members, err := w.memberships(sum, c.Sources)
	if err != nil {
		return nil, err
	}
	return &recordData{Fields: f, Memberships: &members}, nil
}

// linkedInRecord turns a LinkedIn connection into a source record. When the connection matches
// someone already here, the record fills that person's gaps; otherwise it stands as a person of its
// own. Either way it reads the same, which is how the page built both.
func linkedInRecord(m *meta.Meta, r pagerules.Row) *recordData {
	f := map[string]any{meta.FieldName: r["n"], meta.FieldOnLinkedIn: true}
	for key, letter := range map[string]string{meta.FieldCompany: "c", meta.FieldRole: "r", meta.FieldLocation: "l",
		meta.FieldLIConnected: "d", meta.FieldLIHeadline: "h", meta.FieldLIAbout: "a"} {
		if r[letter] != "" {
			f[key] = r[letter]
		}
	}
	if r["e"] != "" {
		f[meta.FieldEmails] = []string{r["e"]}
	}
	if r["u"] != "" {
		f[meta.FieldLinks] = []string{r["u"]}
	}
	since, detail := textUnknownDate, ""
	if r["d"] != "" {
		since, detail = r["d"], textConnected+r["d"]
	}
	f[meta.FieldEvidence] = []string{textOnLinkedInSince + since}
	f[meta.FieldEvidenceLvl] = levelKey(m, 3)
	members := []Membership{{Source: meta.SourceLinkedInKey, Detail: detail, SeenIn: []string{textLinkedInExport}}}
	return &recordData{Fields: f, Memberships: &members, Raw: r}
}

// hasOwnerData reports whether rolly holds anything of the owner's about a person: a mark, an edit, a
// history entry, a merge, a photo of their own, or the hidden flag.
func (w *writer) hasOwnerData(id string) (bool, error) {
	var n int
	err := w.tx.QueryRowContext(w.ctx, `SELECT
		(SELECT count(*) FROM record WHERE contact_id = ?1 AND layer IN ('edit', 'mine')) +
		(SELECT count(*) FROM interaction WHERE contact_id = ?1) +
		(SELECT count(*) FROM merge WHERE primary_id = ?1 OR secondary_id = ?1) +
		(SELECT count(*) FROM photo WHERE origin = 'mine' AND match_key = ?1) +
		(SELECT count(*) FROM contact WHERE id = ?1 AND (hidden = 1 OR merged_into IS NOT NULL)) +
		(SELECT count(*) FROM contact WHERE merged_into = ?1)`, id).Scan(&n)
	return n > 0, err
}

// clearOwnerData removes what rolly holds of the owner's about a person, ahead of a replace.
func (w *writer) clearOwnerData(id string) error {
	for _, stmt := range []string{
		`DELETE FROM record WHERE contact_id = ?1 AND layer IN ('edit', 'mine')`,
		`DELETE FROM interaction WHERE contact_id = ?1`,
		`UPDATE contact SET merged_into = NULL WHERE merged_into = ?1`,
		`DELETE FROM merge WHERE primary_id = ?1 OR secondary_id = ?1`,
		`DELETE FROM photo WHERE origin = 'mine' AND match_key = ?1`,
		`UPDATE contact SET hidden = 0, merged_into = NULL WHERE id = ?1`,
	} {
		if _, err := w.tx.ExecContext(w.ctx, stmt, id); err != nil {
			return err
		}
	}
	return nil
}

// pageIndex maps emails and LinkedIn profile names to the page contact that has them. As on the
// page, only imported records count (never the owner's edits), and the first contact to claim an
// email or a profile keeps it.
func (w *writer) pageIndex() (byEmail, bySlug map[string]string, err error) {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT r.contact_id, r.data FROM record r JOIN contact c ON c.id = r.contact_id
		WHERE r.layer = 'source' AND r.source_kind = ? ORDER BY c.seq`, kindPage)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byEmail, bySlug = map[string]string{}, map[string]string{}
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, nil, err
		}
		var d recordData
		if err := json.Unmarshal([]byte(raw), &d); err != nil {
			return nil, nil, err
		}
		for _, e := range list(d.Fields[meta.FieldEmails]) {
			if k := pagerules.Lower(e); byEmail[k] == "" {
				byEmail[k] = id
			}
		}
		for _, link := range list(d.Fields[meta.FieldLinks]) {
			if s := pagerules.Slug(link); s != "" && bySlug[s] == "" {
				bySlug[s] = id
			}
		}
	}
	return byEmail, bySlug, rows.Err()
}

type linkedInRow struct {
	recordID  int64
	contactID string
	data      string
	row       pagerules.Row
}

// linkedInStored reads the LinkedIn connections rolly holds, oldest first.
func (w *writer) linkedInStored() (rows []pagerules.Row, byKey map[string]*linkedInRow, err error) {
	res, err := w.tx.QueryContext(w.ctx, `SELECT id, contact_id, source_key, data FROM record WHERE layer = 'source' AND source_kind = ? ORDER BY id`, kindLinkedIn)
	if err != nil {
		return nil, nil, err
	}
	defer res.Close()
	byKey = map[string]*linkedInRow{}
	for res.Next() {
		var key string
		var r linkedInRow
		if err := res.Scan(&r.recordID, &r.contactID, &key, &r.data); err != nil {
			return nil, nil, err
		}
		var d recordData
		if err := json.Unmarshal([]byte(r.data), &d); err != nil {
			return nil, nil, err
		}
		r.row = d.Raw
		byKey[key] = &r
		rows = append(rows, d.Raw)
	}
	return rows, byKey, res.Err()
}

// storeLinkedIn stores the full set of LinkedIn connections and gives each one a home: the person it
// matches (by email first, then by profile link), or a person of its own.
func (w *writer) storeLinkedIn(sum *ImportSummary, rows []pagerules.Row) error {
	if _, ok := w.m.Option(meta.VocabSource, meta.SourceLinkedInKey); !ok {
		return fmt.Errorf("the source list has no %q choice, which LinkedIn connections are filed under", meta.SourceLinkedInKey)
	}
	byEmail, bySlug, err := w.pageIndex()
	if err != nil {
		return err
	}
	_, stored, err := w.linkedInStored()
	if err != nil {
		return err
	}
	sum.LinkedInTotal = len(rows)
	for _, row := range rows {
		key := pagerules.Key(row)
		target := ""
		if row["e"] != "" {
			target = byEmail[row["e"]]
		}
		if slug := pagerules.Slug(row["u"]); target == "" && slug != "" {
			target = bySlug[slug]
		}
		matched := target != ""
		if !matched {
			target = pagerules.ID(row)
		}
		raw, err := json.Marshal(linkedInRecord(w.m, row))
		if err != nil {
			return err
		}
		have := stored[key]
		home := target
		if have != nil && have.contactID != target {
			free, err := w.canLeave(have.contactID, have.recordID)
			if err != nil {
				return err
			}
			if !free {
				home, matched = have.contactID, false
				sum.LinkedInHeld++
			}
		}
		if exists, err := w.contactExists(home); err != nil {
			return err
		} else if !exists {
			if err := w.newContact(home, KindImport); err != nil {
				return err
			}
		}
		switch {
		case have == nil:
			_, err = w.tx.ExecContext(w.ctx, `INSERT INTO record (contact_id, layer, source_kind, source_key, data, updated_at) VALUES (?, 'source', ?, ?, ?, ?)`,
				home, kindLinkedIn, key, string(raw), w.now)
		case have.contactID != home || have.data != string(raw):
			_, err = w.tx.ExecContext(w.ctx, `UPDATE record SET contact_id = ?, data = ?, updated_at = ? WHERE id = ?`, home, string(raw), w.now, have.recordID)
		}
		if err != nil {
			return err
		}
		if have != nil && have.contactID != home {
			if err := w.dropIfEmpty(have.contactID); err != nil {
				return err
			}
		}
		if matched {
			sum.LinkedInMatched++
		} else {
			sum.LinkedInAlone++
		}
	}
	w.all = true
	return nil
}

// canLeave reports whether a LinkedIn record may move away from the contact it is filed under. It may
// if that contact has another imported record to stand on, or if nothing of the owner's would be left
// behind on an empty shell.
func (w *writer) canLeave(contactID string, recordID int64) (bool, error) {
	var others int
	if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM record WHERE contact_id = ? AND layer = 'source' AND source_kind != 'hunter' AND id != ?`, contactID, recordID).Scan(&others); err != nil {
		return false, err
	}
	if others > 0 {
		return true, nil
	}
	owned, err := w.hasOwnerData(contactID)
	return !owned, err
}

// dropIfEmpty removes a contact an import made that now has no records and nothing of the owner's.
func (w *writer) dropIfEmpty(contactID string) error {
	row, err := w.contact(contactID)
	if err != nil {
		return err
	}
	var records int
	if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM record WHERE contact_id = ? AND source_kind != 'hunter'`, contactID).Scan(&records); err != nil {
		return err
	}
	owned, err := w.hasOwnerData(contactID)
	if err != nil || records > 0 || owned || row.createdBy != KindImport {
		return err
	}
	for _, stmt := range []string{`DELETE FROM record WHERE contact_id = ?`, `DELETE FROM membership WHERE contact_id = ?`, `DELETE FROM contact_resolved WHERE contact_id = ?`, `DELETE FROM embedding WHERE contact_id = ?`, `DELETE FROM contact WHERE id = ?`} {
		if _, err := w.tx.ExecContext(w.ctx, stmt, contactID); err != nil {
			return err
		}
	}
	delete(w.touched, contactID)
	return nil
}

// storePhotos files imported photos. A photo is usable when it is a JPEG, PNG or WebP data link, the
// page's own test. Photos from a photos file must also be small, as the page required.
func (w *writer) storePhotos(sum *ImportSummary, photos []pagedata.Photo, fromFile bool) error {
	sum.PhotosInFile = len(photos)
	for _, p := range photos {
		key := p.Key
		if fromFile {
			key = pagerules.Lower(key)
		}
		data, mime, ok := decodePhotoURL(p.URL)
		if !ok || key == "" || (fromFile && len(p.URL) >= 60000) {
			sum.PhotosSkipped++
			continue
		}
		row, err := w.s.keepPhoto(data, mime)
		if errors.Is(err, ErrInvalid) {
			sum.PhotosSkipped++
			continue
		}
		if err != nil {
			return err
		}
		if err := w.putPhoto(photoImport, key, row); err != nil {
			return err
		}
		sum.PhotosStored++
	}
	return nil
}

func (w *writer) finishImport(sum *ImportSummary) error {
	raw, err := json.Marshal(sum)
	if err != nil {
		return err
	}
	if _, err := w.tx.ExecContext(w.ctx, `INSERT INTO import_run (at, kind, source, summary) VALUES (?, ?, ?, ?)`, w.now, sum.Kind, sum.Source, string(raw)); err != nil {
		return err
	}
	w.all = true
	_, err = w.journal("", actImport, changeDetail{Summary: sum})
	return err
}

func readLinkedIn(text string) (*pagerules.Parsed, error) {
	parsed, ok := pagerules.Parse(text)
	if !ok {
		return parsed, fmt.Errorf("%w: that does not look like LinkedIn's Connections.csv (no \"First Name\" and \"URL\" header row found). Nothing changed", ErrInvalid)
	}
	if len(parsed.Rows) == 0 {
		return parsed, fmt.Errorf("%w: the file has a header but no connections. Nothing changed", ErrInvalid)
	}
	return parsed, nil
}

// CheckLinkedIn says whether text is a connections file ImportLinkedIn would take. Callers use it to
// turn a wrong file away before they save a backup for it.
func CheckLinkedIn(text string) error {
	_, err := readLinkedIn(text)
	return err
}

// ImportLinkedIn reads a LinkedIn connections file (Connections.csv from a LinkedIn data download)
// and lays it over the connections already held. Connections are never dropped.
func (s *Service) ImportLinkedIn(ctx context.Context, source, text string) (ImportSummary, error) {
	sum := ImportSummary{Kind: "linkedin", Source: source}
	parsed, err := readLinkedIn(text)
	if err != nil {
		return sum, err
	}
	sum.LinkedInInFile, sum.LinkedInRedacted = len(parsed.Rows), parsed.Redacted
	err = s.write(ctx, Actor{Kind: KindImport, Name: source}, func(w *writer) error {
		held, _, err := w.linkedInStored()
		if err != nil {
			return err
		}
		var all []pagerules.Row
		all, sum.LinkedInAdded, sum.LinkedInUpdated = pagerules.Merge(held, parsed.Rows, parsed.IsExport)
		if err := w.storeLinkedIn(&sum, all); err != nil {
			return err
		}
		return w.finishImport(&sum)
	})
	return sum, err
}

// ImportPhotos files the photos from a photos file: a list of [key, picture] pairs, where the key is
// a contact id or a LinkedIn profile name.
func (s *Service) ImportPhotos(ctx context.Context, source string, photos []pagedata.Photo) (ImportSummary, error) {
	sum := ImportSummary{Kind: "photos", Source: source}
	err := s.write(ctx, Actor{Kind: KindImport, Name: source}, func(w *writer) error {
		if err := w.storePhotos(&sum, photos, true); err != nil {
			return err
		}
		if sum.PhotosStored == 0 {
			return fmt.Errorf("%w: no usable photos in that file (expected photos-thumbs.json). Nothing changed", ErrInvalid)
		}
		return w.finishImport(&sum)
	})
	return sum, err
}

// ImportPage brings in a copy of the rolodex page's data: the contact list, and where the folder has
// them, the stored LinkedIn connections, the owner's marks and the stored photos.
//
// It is safe to run again. Contacts and connections are updated in place, and with marksMode
// MarksFirst nothing the owner has done in rolly is overwritten.
func (s *Service) ImportPage(ctx context.Context, exp *pagedata.Export, marksMode string) (ImportSummary, error) {
	sum := ImportSummary{Kind: "page", Source: exp.Dir}
	switch marksMode {
	case MarksFirst, MarksSkip, MarksReplace:
	default:
		return sum, fmt.Errorf("%w: marks can be handled as %q, %q or %q, not %q", ErrInvalid, MarksFirst, MarksSkip, MarksReplace, marksMode)
	}
	err := s.write(ctx, Actor{Kind: KindImport, Name: exp.Dir}, func(w *writer) error {
		if err := w.importContacts(&sum, exp.Contacts); err != nil {
			return err
		}
		// Connections are always given a home again, because a changed contact list can change whom
		// they match.
		held, _, err := w.linkedInStored()
		if err != nil {
			return err
		}
		all := held
		if exp.HasLinkedIn {
			sum.LinkedInInFile = len(exp.LinkedIn)
			all, sum.LinkedInAdded, sum.LinkedInUpdated = pagerules.Merge(held, exp.LinkedIn, false)
		}
		if err := w.storeLinkedIn(&sum, all); err != nil {
			return err
		}
		if exp.HasMarks && marksMode != MarksSkip {
			if err := w.importMarks(&sum, exp, marksMode); err != nil {
				return err
			}
		}
		if exp.HasPhotos {
			if err := w.storePhotos(&sum, exp.Photos, false); err != nil {
				return err
			}
		}
		for _, part := range []struct {
			file string
			has  bool
		}{{pagedata.MarksFile, exp.HasMarks}, {pagedata.LinkedInFile, exp.HasLinkedIn}, {pagedata.PhotosFile, exp.HasPhotos}} {
			if !part.has {
				sum.note("The folder has no %s, so that part was not imported.", part.file)
			}
		}
		return w.finishImport(&sum)
	})
	return sum, err
}

func (w *writer) importContacts(sum *ImportSummary, contacts []pagedata.Contact) error {
	sum.ContactsInFile = len(contacts)
	inFile := map[string]bool{}
	for _, c := range contacts {
		inFile[c.ID] = true
		row, err := w.contact(c.ID)
		switch {
		case errors.Is(err, ErrNotFound):
			if err := w.newContact(c.ID, KindImport); err != nil {
				return err
			}
		case err != nil:
			return err
		case row.createdBy != KindImport:
			return fmt.Errorf("%w: the contact list has the id %q, which belongs to a person added by hand in rolly", ErrInvalid, c.ID)
		}
		d, err := w.pageRecord(sum, c)
		if err != nil {
			return err
		}
		isNew, err := w.putSource(c.ID, kindPage, c.ID, d)
		if err != nil {
			return err
		}
		if isNew {
			sum.ContactsAdded++
		} else {
			sum.ContactsUpdated++
		}
	}
	rows, err := w.tx.QueryContext(w.ctx, `SELECT source_key FROM record WHERE layer = 'source' AND source_kind = ?`, kindPage)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return err
		}
		if !inFile[key] {
			sum.ContactsNotInFile++
		}
	}
	return rows.Err()
}

func (w *writer) importMarks(sum *ImportSummary, exp *pagedata.Export, mode string) error {
	ids := exp.MarkIDs()
	sum.MarksInFile = len(ids)
	// First make the people the owner added by hand, so that merges can point at them.
	todo := make([]string, 0, len(ids))
	fresh := map[string]bool{}
	for _, id := range ids {
		mk := exp.Marks[id]
		exists, err := w.contactExists(id)
		if err != nil {
			return err
		}
		switch {
		case exists:
		case mk.Edit != nil && mk.Edit.IsNew:
			if err := w.newContact(id, KindOwner); err != nil {
				return err
			}
			fresh[id] = true
			sum.PeopleByOwner++
		default:
			sum.MarksOrphaned++
			if len(sum.OrphanIDs) < maxListed {
				sum.OrphanIDs = append(sum.OrphanIDs, id)
			}
			continue
		}
		todo = append(todo, id)
	}
	// Decide who is taken, and clear what is being replaced, before anything is brought in. A merge
	// touches two people, so deciding one person at a time would count the second as already marked.
	var take []string
	for _, id := range todo {
		owned := false
		if !fresh[id] {
			var err error
			if owned, err = w.hasOwnerData(id); err != nil {
				return err
			}
		}
		if owned && mode == MarksFirst {
			sum.MarksKept++
			continue
		}
		take = append(take, id)
	}
	if mode == MarksReplace {
		for _, id := range take {
			if err := w.clearOwnerData(id); err != nil {
				return err
			}
		}
	}
	for _, id := range take {
		if err := w.importMark(sum, id, exp.Marks[id]); err != nil {
			return fmt.Errorf("the marks of contact %s: %w", id, err)
		}
		sum.MarksImported++
	}
	return nil
}

func (w *writer) importMark(sum *ImportSummary, id string, mk pagedata.Mark) error {
	at := int64(mk.UpdatedAt)
	if at <= 0 {
		at = w.now
	}
	mine := &recordData{Fields: map[string]any{}}
	status, err := w.choice(sum, meta.VocabStatus, mk.Status)
	if err != nil {
		return err
	}
	closeness, err := w.choice(sum, meta.VocabCloseness, mk.Close)
	if err != nil {
		return err
	}
	channels, err := w.choices(sum, meta.VocabChannel, mk.Channels)
	if err != nil {
		return err
	}
	setOrClear(mine.Fields, meta.FieldStatus, status)
	setOrClear(mine.Fields, meta.FieldCloseness, closeness)
	setOrClear(mine.Fields, meta.FieldNote, mk.Note)
	if len(channels) > 0 {
		mine.Fields[meta.FieldChannels] = channels
	}
	if len(mine.Fields) > 0 {
		if err := w.putLayerAt(id, layerMine, mine, at); err != nil {
			return err
		}
	}

	if e := mk.Edit; e != nil {
		edit := &recordData{IsNew: e.IsNew, Fields: map[string]any{}}
		text := func(letter, key, value string) {
			if !e.Has[letter] {
				return
			}
			if value == "" {
				edit.Fields[key] = nil
			} else {
				edit.Fields[key] = value
			}
		}
		text("n", meta.FieldName, e.Name)
		text("r", meta.FieldRole, e.Role)
		text("c", meta.FieldCompany, e.Company)
		text("l", meta.FieldLocation, e.Location)
		text("d", meta.FieldChatHandle, e.ChatHandle)
		if e.Has["e"] {
			edit.Fields[meta.FieldEmails] = append([]string{}, e.Emails...)
		}
		if e.Has["k"] {
			edit.Fields[meta.FieldLinks] = append([]string{}, e.Links...)
		}
		if e.Has["p"] {
			members, err := w.memberships(sum, e.Sources)
			if err != nil {
				return err
			}
			edit.Memberships = &members
		}
		if err := w.putLayerAt(id, layerEdit, edit, at); err != nil {
			return err
		}
	}

	taken := w.entryTaken(id)
	for _, l := range mk.Log {
		entryID := l.ID
		if entryID == "" {
			if entryID, err = w.freshID("l", taken); err != nil {
				return err
			}
		}
		if used, err := taken(entryID); err != nil {
			return err
		} else if used {
			sum.note("Contact %s has two history entries with the id %s; the second was left out.", id, entryID)
			continue
		}
		kind, err := w.choice(sum, meta.VocabType, l.Type)
		if err != nil {
			return err
		}
		if kind == "" {
			kind = w.m.Default(meta.VocabType)
		}
		if err := w.insertEntry(Interaction{ContactID: id, ID: entryID, Date: l.Date, Type: kind, Text: l.Text, At: int64(l.At), From: l.From}); err != nil {
			return err
		}
		sum.Interactions++
	}

	if mk.Hidden {
		if err := w.setHidden(id, true); err != nil {
			return err
		}
	}
	if mk.Photo != "" {
		data, mime, ok := decodePhotoURL(mk.Photo)
		var row photoRow
		if ok {
			row, err = w.s.keepPhoto(data, mime)
		}
		switch {
		case !ok || errors.Is(err, ErrInvalid):
			sum.note("The photo the owner added for contact %s is not a usable picture and was left out.", id)
		case err != nil:
			return err
		default:
			if err := w.putPhoto(photoMine, id, row); err != nil {
				return err
			}
			sum.OwnPhotos++
		}
	}

	for _, r := range mk.Merged {
		if exists, err := w.contactExists(r.ID); err != nil {
			return err
		} else if !exists {
			sum.note("Contact %s says %q (%s) was merged into it, but there is no such contact. That merge was left out.", id, r.Name, r.ID)
			continue
		}
		rec := MergeReceipt{ID: r.ID, Name: r.Name, At: int64(r.At), AddedLogIDs: append([]string{}, r.AddedLogIDs...), NoteAdded: r.NoteAdded, PhotoAdded: r.PhotoAdded}
		if rec.ChannelsAdded, err = w.choices(sum, meta.VocabChannel, r.ChannelsAdded); err != nil {
			return err
		}
		for _, c := range []struct {
			vocab string
			label *string
			into  *string
		}{
			{meta.VocabCloseness, r.CloseBefore, &rec.CloseBefore}, {meta.VocabCloseness, r.CloseAfter, &rec.CloseAfter},
			{meta.VocabStatus, r.StatusBefore, &rec.StatusBefore}, {meta.VocabStatus, r.StatusAfter, &rec.StatusAfter},
		} {
			if c.label == nil {
				continue
			}
			if *c.into, err = w.choice(sum, c.vocab, *c.label); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(rec)
		if err != nil {
			return err
		}
		if _, err := w.tx.ExecContext(w.ctx, `INSERT INTO merge (primary_id, secondary_id, merged_at, receipt) VALUES (?, ?, ?, ?)
			ON CONFLICT (primary_id, secondary_id) DO UPDATE SET merged_at = excluded.merged_at, receipt = excluded.receipt`, id, r.ID, rec.At, string(raw)); err != nil {
			return err
		}
		sum.Merges++
	}
	if mk.MergedInto != "" {
		exists, err := w.contactExists(mk.MergedInto)
		if err != nil {
			return err
		}
		if !exists || mk.MergedInto == id {
			sum.note("Contact %s says it was merged into %s, but there is no such contact. It was left unmerged.", id, mk.MergedInto)
		} else if _, err := w.tx.ExecContext(w.ctx, `UPDATE contact SET merged_into = ? WHERE id = ?`, mk.MergedInto, id); err != nil {
			return err
		}
	}
	return nil
}

// LastImports lists the most recent import runs, newest first.
func (s *Service) LastImports(ctx context.Context, limit int) ([]ImportSummary, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT summary FROM import_run ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ImportSummary
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var sum ImportSummary
		if err := json.Unmarshal([]byte(raw), &sum); err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, rows.Err()
}
