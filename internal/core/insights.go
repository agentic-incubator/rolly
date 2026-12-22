package core

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// The pattern reports: what the history and the marks say when you look at everyone at once.
//
// They need nothing but the database (ADR-005). One query reads the dates and kinds of every live
// history entry, and the rest is counting. No entry's text is read, and nothing leaves rolly.
//
// A report reads a choice's meaning, never its label: "warm or closer" is the closeness levels that
// count as warm, a channel is what a kind of interaction switches on, and "you helped" is a mark on
// the kind. So the owner can rename anything.

// The reports, by key.
const (
	ReportCold     = "going_cold"
	ReportChannels = "channel_mix"
	ReportShared   = "shared_ground"
	ReportRhythm   = "rhythm"
	ReportBalance  = "give_and_take"
)

// Sizes of a page of a report.
const (
	ReportPageSize    = 25
	ReportMaxPageSize = 200
	reportNames       = 8 // how many people a "who" cell names before "and N more"
)

// Rhythm: how many dated entries a person needs before they have a pattern, how far past it they
// must be, and the least number of days that counts as late.
const (
	rhythmMinDays  = 3
	rhythmLateBy   = 1.5
	rhythmLateDays = 7
)

// ReportInfo names one report.
type ReportInfo struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	About string `json:"about"` // what it shows and how it is worked out, in one or two sentences
}

// Reports lists the reports, in the order they are shown.
func Reports() []ReportInfo {
	return []ReportInfo{
		{ReportCold, "Going cold", "People you rated warm or closer with nothing logged for a while. The closest come first. \"A while\" is a setting."},
		{ReportRhythm, "Out of rhythm", "People you are usually in touch with more often than this. \"Usually every\" is the typical gap between the days you logged something with them. It needs at least three such days."},
		{ReportChannels, "Where you talk", "How many history entries came through each place, and with how many people. A kind of interaction counts toward the place it switches on."},
		{ReportBalance, "Give and take", "How often you helped someone and how often they helped you, counted from the kinds of interaction marked that way."},
		{ReportShared, "Shared ground", "Companies and places that two or more people have in common."},
	}
}

func reportInfo(key string) (ReportInfo, bool) {
	for _, r := range Reports() {
		if r.Key == key {
			return r, true
		}
	}
	return ReportInfo{}, false
}

// ReportRow is one line of a report.
type ReportRow struct {
	ID    string   `json:"id,omitempty"` // the person the row is about, when it is about one
	Cells []string `json:"cells"`
}

// Report is one page of a report: a table, with a sentence on how to read it.
type Report struct {
	ReportInfo
	Today      string      `json:"today"`
	Columns    []string    `json:"columns"`
	Rows       []ReportRow `json:"rows"`
	Total      int         `json:"total"`
	Offset     int         `json:"offset"`
	NextOffset int         `json:"next_offset,omitempty"`
	// Note says why a report is empty, or what it left out.
	Note string `json:"note,omitempty"`
}

// tally is what the history says about one person.
type tally struct {
	days       []string // the distinct days something was logged, oldest first
	entries    int
	reach      string // the channel of the newest entry that has one
	reachDay   string
	youHelped  int
	theyHelped int
}

func (t *tally) last() string {
	if t == nil || len(t.days) == 0 {
		return ""
	}
	return t.days[len(t.days)-1]
}

// channelCount is what the history says about one channel.
type channelCount struct {
	key     string
	entries int
	people  map[string]bool
	last    string
}

// history reads every live entry of everyone who was not merged into someone else, and counts.
// An entry with no day uses the day it was logged. keep says whose entries count.
func (s *Service) history(ctx context.Context, sn *snapshot, keep func(*person) bool) (map[string]*tally, map[string]*channelCount, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT i.contact_id, i.happened_on, i.type_key, i.logged_at
		FROM interaction i JOIN contact c ON c.id = i.contact_id
		WHERE i.removed_at IS NULL AND c.merged_into IS NULL
		ORDER BY i.contact_id, i.happened_on, i.logged_at`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	type entry struct{ day, kind string }
	byPerson := map[string][]entry{}
	for rows.Next() {
		var id, day, kind string
		var at int64
		if err := rows.Scan(&id, &day, &kind, &at); err != nil {
			return nil, nil, err
		}
		if !validDate(day) {
			day = time.UnixMilli(at).In(s.Zone).Format("2006-01-02")
		}
		byPerson[id] = append(byPerson[id], entry{day, kind})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	tallies := map[string]*tally{}
	channels := map[string]*channelCount{}
	for id, list := range byPerson {
		p := sn.byID[id]
		if p == nil || p.c.MergedInto != "" || !keep(p) {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].day < list[j].day })
		t := &tally{}
		for _, e := range list {
			t.entries++
			if n := len(t.days); n == 0 || t.days[n-1] != e.day {
				t.days = append(t.days, e.day)
			}
			o, _ := sn.m.Option(meta.VocabType, e.kind)
			if o.Flag(meta.FlagYouHelped) {
				t.youHelped++
			}
			if o.Flag(meta.FlagTheyHelped) {
				t.theyHelped++
			}
			ch := o.Str(meta.KeyChannel)
			if _, known := sn.m.Option(meta.VocabChannel, ch); !known {
				ch = ""
			}
			if ch != "" && e.day >= t.reachDay {
				t.reach, t.reachDay = ch, e.day
			}
			c := channels[ch]
			if c == nil {
				c = &channelCount{key: ch, people: map[string]bool{}}
				channels[ch] = c
			}
			c.entries++
			c.people[id] = true
			if e.day > c.last {
				c.last = e.day
			}
		}
		tallies[id] = t
	}
	return tallies, channels, nil
}

// daysBetween counts the days from one day to a later one. Both are written YYYY-MM-DD.
func daysBetween(from, to string) int {
	a, errA := time.Parse("2006-01-02", from)
	b, errB := time.Parse("2006-01-02", to)
	if errA != nil || errB != nil {
		return 0
	}
	return int(b.Sub(a).Hours()/24 + 0.5)
}

// usualGap is the typical number of days between the days something was logged: the middle one of
// the gaps, so one long silence does not stretch it.
func usualGap(days []string) int {
	if len(days) < 2 {
		return 0
	}
	gaps := make([]int, 0, len(days)-1)
	for i := 1; i < len(days); i++ {
		gaps = append(gaps, daysBetween(days[i-1], days[i]))
	}
	sort.Ints(gaps)
	mid := len(gaps) / 2
	if len(gaps)%2 == 1 {
		return gaps[mid]
	}
	return (gaps[mid-1] + gaps[mid] + 1) / 2
}

func countWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// Report returns one page of a report, as the actor may see it.
//
// For an agent, hidden people are left out of every report, as everywhere else. A report built on
// a field the owner holds back from agents is refused, or leaves that part out and says so, because
// who appears in it would give the field away.
func (s *Service) Report(ctx context.Context, actor Actor, key string, offset, limit int) (*Report, error) {
	info, ok := reportInfo(key)
	if !ok {
		keys := make([]string, 0, len(Reports()))
		for _, r := range Reports() {
			keys = append(keys, r.Key)
		}
		return nil, fmt.Errorf("%w: there is no report %q. The reports are: %s", ErrInvalid, key, strings.Join(keys, ", "))
	}
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	held := func(field string) error {
		label := field
		if fd, ok := sn.m.Field(field); ok {
			label = fd.Label
		}
		return fmt.Errorf("%w: the owner has not let agents read %q, which this report is built on", ErrNotAllowed, label)
	}
	// Staff and hidden people are not in the list unless asked for, and are not in the reports.
	keep := func(p *person) bool { return !p.c.Hidden && !p.c.Staff }
	tallies, channels, err := s.history(ctx, sn, keep)
	if err != nil {
		return nil, err
	}
	today := s.today()
	out := &Report{ReportInfo: info, Today: today, Rows: []ReportRow{}, Offset: max(offset, 0)}
	named := v.reads(meta.FieldName)
	name := func(p *person) string {
		if named && p.c.Name() != "" {
			return p.c.Name()
		}
		return p.c.ID
	}
	// "Last reached by" comes from the same history as "where you've talked", so it follows that
	// field's access.
	showReach := v.reads(meta.FieldChannels)
	reach := func(t *tally) string {
		if t == nil || t.reach == "" {
			return ""
		}
		return sn.m.Label(meta.VocabChannel, t.reach)
	}
	var rows []ReportRow

	switch key {
	case ReportCold:
		if !v.reads(meta.FieldCloseness) {
			return nil, held(meta.FieldCloseness)
		}
		after := sn.m.ColdDays()
		type cold struct {
			p     *person
			t     *tally
			rank  int
			since int // days since the last entry; -1 when there is none
		}
		var list []cold
		for _, p := range sn.people {
			level := p.c.Str(meta.FieldCloseness)
			if p.c.MergedInto != "" || !keep(p) || !sn.m.HasFlag(meta.VocabCloseness, level, meta.FlagWarm) {
				continue
			}
			t := tallies[p.c.ID]
			c := cold{p: p, t: t, since: -1}
			c.rank, _ = sn.m.Rank(meta.VocabCloseness, level)
			if last := t.last(); last != "" {
				if c.since = daysBetween(last, today); c.since < after {
					continue
				}
			}
			list = append(list, c)
		}
		// The closest first. Among equals, the longest silence first, and nothing logged last.
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.rank != b.rank {
				return a.rank > b.rank
			}
			if (a.since < 0) != (b.since < 0) {
				return b.since < 0
			}
			return a.since > b.since
		})
		out.Columns = []string{"Person", "How close", "Last logged", "Days since"}
		if showReach {
			out.Columns = append(out.Columns, "Last reached by")
		}
		for _, c := range list {
			cells := []string{name(c.p), sn.m.Label(meta.VocabCloseness, c.p.c.Str(meta.FieldCloseness)), "Nothing logged yet", ""}
			if c.since >= 0 {
				cells[2], cells[3] = c.t.last(), strconv.Itoa(c.since)
			}
			if showReach {
				cells = append(cells, reach(c.t))
			}
			rows = append(rows, ReportRow{ID: c.p.c.ID, Cells: cells})
		}
		out.About = fmt.Sprintf("People you rated warm or closer with nothing logged for %d days or more. The closest come first. You can change the number of days in set-up, under Name and list.", after)
		if len(rows) == 0 {
			out.Note = fmt.Sprintf("Nobody you rated warm or closer has gone %d days without an entry.", after)
		}

	case ReportRhythm:
		type late struct {
			p            *person
			t            *tally
			every, since int
		}
		var list []late
		enough := 0
		for _, p := range sn.people {
			t := tallies[p.c.ID]
			if t == nil || len(t.days) < rhythmMinDays {
				continue
			}
			enough++
			every, since := usualGap(t.days), daysBetween(t.last(), today)
			if every < 1 {
				every = 1
			}
			if float64(since) >= float64(every)*rhythmLateBy && since-every >= rhythmLateDays {
				list = append(list, late{p, t, every, since})
			}
		}
		// The furthest past their own pattern first.
		sort.SliceStable(list, func(i, j int) bool {
			return list[i].since*list[j].every > list[j].since*list[i].every
		})
		out.Columns = []string{"Person", "Usually every", "Last logged", "Days since", "Later than usual by"}
		if showReach {
			out.Columns = append(out.Columns, "Last reached by")
		}
		for _, l := range list {
			cells := []string{name(l.p), countWord(l.every, "day", "days"), l.t.last(), strconv.Itoa(l.since), countWord(l.since-l.every, "day", "days")}
			if showReach {
				cells = append(cells, reach(l.t))
			}
			rows = append(rows, ReportRow{ID: l.p.c.ID, Cells: cells})
		}
		switch {
		case enough == 0:
			out.Note = "Nobody has three days with something logged yet, so there is no pattern to compare with."
		case len(rows) == 0:
			out.Note = "Everyone with a pattern is within it."
		}

	case ReportChannels:
		if !v.reads(meta.FieldChannels) {
			return nil, held(meta.FieldChannels)
		}
		list := make([]*channelCount, 0, len(channels))
		for _, c := range channels {
			list = append(list, c)
		}
		// The busiest first. Entries of a kind that switches no channel on come last, as one line.
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if (a.key == "") != (b.key == "") {
				return b.key == ""
			}
			if a.entries != b.entries {
				return a.entries > b.entries
			}
			return a.key < b.key
		})
		out.Columns = []string{"Where", "Entries", "People", "Last used"}
		for _, c := range list {
			label := "A kind that names no place"
			if c.key != "" {
				label = sn.m.Label(meta.VocabChannel, c.key)
			}
			rows = append(rows, ReportRow{Cells: []string{label, strconv.Itoa(c.entries), strconv.Itoa(len(c.people)), c.last}})
		}
		if len(rows) == 0 {
			out.Note = "Nothing is logged yet."
		}

	case ReportBalance:
		marked := false
		for _, o := range sn.m.Vocab(meta.VocabType).Options {
			if o.Flag(meta.FlagYouHelped) || o.Flag(meta.FlagTheyHelped) {
				marked = true
			}
		}
		type bal struct {
			p *person
			t *tally
		}
		var list []bal
		for _, p := range sn.people {
			if t := tallies[p.c.ID]; t != nil && t.youHelped+t.theyHelped > 0 {
				list = append(list, bal{p, t})
			}
		}
		// The most one-sided first, then the busiest.
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i].t, list[j].t
			da, db := abs(a.youHelped-a.theyHelped), abs(b.youHelped-b.theyHelped)
			if da != db {
				return da > db
			}
			return a.youHelped+a.theyHelped > b.youHelped+b.theyHelped
		})
		out.Columns = []string{"Person", "You helped them", "They helped you", "Balance"}
		for _, b := range list {
			words := "Even"
			switch d := b.t.youHelped - b.t.theyHelped; {
			case d > 0:
				words = "You gave " + strconv.Itoa(d) + " more"
			case d < 0:
				words = "They gave " + strconv.Itoa(-d) + " more"
			}
			rows = append(rows, ReportRow{ID: b.p.c.ID, Cells: []string{name(b.p), strconv.Itoa(b.t.youHelped), strconv.Itoa(b.t.theyHelped), words}})
		}
		switch {
		case !marked:
			out.Note = "No kind of interaction is marked as \"you helped them\" or \"they helped you\". Mark one in set-up, under Lists."
		case len(rows) == 0:
			out.Note = "Nothing of those kinds is logged yet."
		}

	case ReportShared:
		kinds := []struct{ field, word string }{{meta.FieldCompany, "Company"}, {meta.FieldLocation, "Place"}}
		var left []string
		type group struct {
			kind, value string
			people      []*person
		}
		var list []group
		for _, k := range kinds {
			if !v.reads(k.field) {
				left = append(left, strings.ToLower(k.word))
				continue
			}
			byValue := map[string]*group{}
			var order []string
			for _, p := range sn.people {
				value := pagerules.Trim(p.c.Str(k.field))
				if p.c.MergedInto != "" || !keep(p) || value == "" {
					continue
				}
				fold := pagerules.FoldASCII(pagerules.Lower(strings.Join(strings.Fields(value), " ")))
				g := byValue[fold]
				if g == nil {
					g = &group{kind: k.word, value: value}
					byValue[fold] = g
					order = append(order, fold)
				}
				g.people = append(g.people, p)
			}
			for _, fold := range order {
				if g := byValue[fold]; len(g.people) >= 2 {
					list = append(list, *g)
				}
			}
		}
		if len(left) == len(kinds) {
			return nil, held(meta.FieldCompany)
		}
		// The largest groups first.
		sort.SliceStable(list, func(i, j int) bool {
			if len(list[i].people) != len(list[j].people) {
				return len(list[i].people) > len(list[j].people)
			}
			return pagerules.Compare(list[i].value, list[j].value) < 0
		})
		out.Columns = []string{"They share", "Which", "People", "Who"}
		for _, g := range list {
			names := make([]string, 0, reportNames)
			for i, p := range g.people {
				if i == reportNames {
					break
				}
				names = append(names, name(p))
			}
			who := strings.Join(names, ", ")
			if more := len(g.people) - len(names); more > 0 {
				who += ", and " + strconv.Itoa(more) + " more"
			}
			rows = append(rows, ReportRow{Cells: []string{g.kind, g.value, strconv.Itoa(len(g.people)), who}})
		}
		if len(left) > 0 {
			out.Note = "Left out, because the owner holds it back from agents: " + strings.Join(left, ", ") + "."
		} else if len(rows) == 0 {
			out.Note = "No company or place is shared by two or more people."
		}
	}

	out.Total = len(rows)
	usual, most := ReportPageSize, ReportMaxPageSize
	if v.agent {
		usual, most = AgentPageSize, AgentMaxPageSize
	}
	limit = pageSize(limit, usual, most)
	if out.Offset < len(rows) {
		end := min(out.Offset+limit, len(rows))
		out.Rows = rows[out.Offset:end]
		if end < len(rows) {
			out.NextOffset = end
		}
	}
	return out, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
