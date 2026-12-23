package core

import (
	"context"
	"strconv"
	"strings"
	"unicode"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// Sheet is one sheet of the export: a header row and data rows. A cell is a string or an int.
type Sheet struct {
	Name   string
	Rows   [][]any
	Widths []int // column widths, in characters
	Filter bool  // switch on the filter buttons in the header row
}

// Workbook is the whole export. It holds everyone's details, so it is for the owner only: there is no
// agent tool for it (ADR-003).
type Workbook struct {
	FileName     string
	Sheets       []Sheet
	Contacts     int
	Interactions int
}

// maxCell is the longest text one cell holds. Excel's own limit is 32,767 characters.
const maxCell = 32000

func cell(s string) any { return cutUTF16(s, maxCell) }

func yes(b bool) string {
	if b {
		return "yes"
	}
	return ""
}

// Export builds the Excel export: Contacts, Interactions, Sources and About, laid out as the page laid
// them out. Merged-away records are left out; hidden and edited ones are flagged.
func (s *Service) Export(ctx context.Context) (*Workbook, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	m := sn.m
	history := map[string][]Interaction{}
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT `+entryColumns+` FROM interaction WHERE removed_at IS NULL ORDER BY contact_id, happened_on DESC, logged_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		it, err := scanEntry(rows)
		if err != nil {
			return nil, err
		}
		history[it.ContactID] = append(history[it.ContactID], it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	chat, _ := m.Field(meta.FieldChatHandle)
	people := [][]any{{"ID", "Name", "Email", "Other emails seen", "Company", "Role / headline", "Location", chat.Label, "LinkedIn", "Other links", "Sources", "Source details",
		"LinkedIn connected on", "Staff", "Closeness (your rating)", "Outreach status", "Channels used", "Interactions logged", "Last interaction", "Notes",
		"How you know them (evidence)", "Has photo", "Edited by you", "Hidden", "Merged with"}}
	// Phone numbers came after the page, so they follow its columns.
	phones, _ := m.Field(meta.FieldPhones)
	people[0] = append(people[0], cell(phones.Label))
	// The fields the owner added come after the page's own columns, so those keep their places.
	var extra []meta.Field
	widths := []int{12, 26, 30, 26, 28, 40, 22, 18, 40, 40, 26, 34, 14, 10, 14, 16, 18, 10, 14, 50, 50, 9, 9, 8, 22, 22}
	for _, fd := range m.Fields {
		if !fd.System && fd.Active && fd.Exported {
			extra = append(extra, fd)
			people[0] = append(people[0], cell(fd.Label))
			widths = append(widths, 24)
		}
	}
	log := [][]any{{"ID", "Name", "Date", "Type", "What happened"}}
	sources := [][]any{{"ID", "Name", "Source", "Cohort / detail", "Seen in", "Posts", "Last seen"}}
	for _, p := range sn.people {
		c := p.c
		if c.MergedInto != "" {
			continue
		}
		var profiles, otherLinks, names, details, channels, merged []string
		for _, u := range c.List(meta.FieldLinks) {
			if pagerules.Slug(u) != "" {
				profiles = append(profiles, u)
			} else {
				otherLinks = append(otherLinks, u)
			}
		}
		for _, mem := range c.Memberships {
			label := m.Label(meta.VocabSource, mem.Source)
			names = append(names, label)
			if mem.Detail != "" {
				details = append(details, label+" ("+mem.Detail+")")
			} else {
				details = append(details, label)
			}
			sources = append(sources, []any{c.ID, cell(c.Name()), cell(label), cell(mem.Detail), cell(strings.Join(mem.SeenIn, "; ")), mem.Posts, mem.LastSeen})
		}
		for _, ch := range c.List(meta.FieldChannels) {
			channels = append(channels, m.Label(meta.VocabChannel, ch))
		}
		for _, r := range c.Merged {
			merged = append(merged, r.Name)
		}
		closeness := ""
		if sn.rated(p) {
			closeness = m.Label(meta.VocabCloseness, c.Str(meta.FieldCloseness))
		}
		status := c.Str(meta.FieldStatus)
		if status == "" {
			status = m.Default(meta.VocabStatus)
		}
		entries := history[c.ID]
		last := ""
		if len(entries) > 0 {
			last = entries[0].Date
		}
		join := func(items []string) any { return cell(strings.Join(items, "; ")) }
		row := []any{c.ID, cell(c.Name()), join(c.List(meta.FieldEmails)), join(c.List(meta.FieldOtherEmails)), cell(c.Str(meta.FieldCompany)), cell(c.Str(meta.FieldRole)),
			cell(c.Str(meta.FieldLocation)), cell(c.Str(meta.FieldChatHandle)), join(profiles), join(otherLinks), join(names), join(details),
			c.Str(meta.FieldLIConnected), cell(c.Str(meta.FieldStaffGroup)), closeness, m.Label(meta.VocabStatus, status), join(channels), len(entries), last,
			cell(c.Str(meta.FieldNote)), cell(strings.Join(c.List(meta.FieldEvidence), " | ")), yes(c.Photo != nil), yes(c.Edited || c.AddedByOwner), yes(c.Hidden), join(merged), join(c.List(meta.FieldPhones))}
		for _, fd := range extra {
			row = append(row, exportValue(m, fd, c.Fields[fd.Key]))
		}
		people = append(people, row)
		for _, e := range entries {
			log = append(log, []any{c.ID, cell(c.Name()), e.Date, m.Label(meta.VocabType, e.Type), cell(e.Text)})
		}
	}
	title := m.Setting(meta.SettingTitle)
	if title == "" {
		title = "rolly"
	}
	today := s.today()
	about := [][]any{{title + " export"}, {"Exported", today}, {"Contacts", len(people) - 1}, {"Interactions", len(log) - 1},
		{"Notes", "Photos are not included. Edits and hidden contacts are shown as they appear in the rolodex. This file contains other people’s personal details: keep it private."}}
	return &Workbook{
		FileName: fileWord(title) + "-" + today + ".xlsx",
		Sheets: []Sheet{
			{Name: "Contacts", Rows: people, Filter: true, Widths: widths},
			{Name: "Interactions", Rows: log, Filter: true, Widths: []int{12, 26, 12, 14, 70}},
			{Name: "Sources", Rows: sources, Filter: true, Widths: []int{12, 26, 28, 22, 22, 8, 12}},
			{Name: "About", Rows: about},
		},
		Contacts: len(people) - 1, Interactions: len(log) - 1,
	}, nil
}

// exportValue writes one of the owner's own fields as a cell: a choice by its label, a list joined
// with "; ", yes or no as "yes" or blank, a whole number as a number.
func exportValue(m *meta.Meta, fd meta.Field, v any) any {
	switch fd.Type {
	case meta.TypeChoice:
		if key := str(v); key != "" {
			return cell(m.Label(fd.VocabKey, key))
		}
		return ""
	case meta.TypeMultiChoice:
		var labels []string
		for _, key := range list(v) {
			labels = append(labels, m.Label(fd.VocabKey, key))
		}
		return cell(strings.Join(labels, "; "))
	case meta.TypeList, meta.TypeEmails, meta.TypeLinks:
		return cell(strings.Join(list(v), "; "))
	case meta.TypeBool:
		b, _ := v.(bool)
		return yes(b)
	case meta.TypeNumber:
		n, ok := number(v)
		if !ok {
			return ""
		}
		if n == float64(int(n)) {
			return int(n)
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return cell(str(v))
}

// fileWord turns a title into something safe to use in a file name: letters and digits kept, every
// run of anything else becomes one hyphen.
func fileWord(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range title {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte('-')
			}
			gap = false
			b.WriteRune(r)
		} else {
			gap = true
		}
	}
	if b.Len() == 0 {
		return "rolly"
	}
	return b.String()
}
