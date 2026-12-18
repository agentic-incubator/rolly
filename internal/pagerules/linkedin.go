package pagerules

import (
	"regexp"
	"strconv"
	"strings"
)

// Row is one LinkedIn connection, with the page's short field names:
//
//	n name            f the name as the file had it, when tidying changed it
//	u profile link    e email            c company        r role (position)
//	d connected on    l location         a "about" text   h headline
//	q "x" when the row came from LinkedIn's own export
type Row map[string]string

var reProfile = regexp.MustCompile(`(?i)linkedin\.com/in/([^/?#` + jsSpace + `]+)`)

// Slug returns the profile name from a LinkedIn profile link, in lower case, or "" when the link is
// not a LinkedIn profile. Two links to the same profile give the same slug.
func Slug(link string) string {
	m := reProfile.FindStringSubmatch(link)
	if m == nil {
		return ""
	}
	if s, ok := DecodeURIComponent(m[1]); ok {
		return Lower(s)
	}
	return Lower(m[1])
}

// ProfileURL returns the tidy form of a LinkedIn profile link, or "".
func ProfileURL(link string) string {
	s := Slug(link)
	if s == "" {
		return ""
	}
	return "https://www.linkedin.com/in/" + EncodeURIComponent(s) + "/"
}

// Key is a row's stable key: the profile name, or the name and connection date when there is no
// profile link.
func Key(r Row) string {
	if s := Slug(r["u"]); s != "" {
		return s
	}
	return "n:" + Lower(r["n"]) + "|" + r["d"]
}

// ID is the contact id the page gives a LinkedIn connection that matches nobody else: "li" and a hash
// of the key. Keeping the page's ids is what lets notes on these people survive the move to rolly.
func ID(r Row) string { return "li" + strconv.FormatUint(uint64(hash33(Key(r))), 16) }

var (
	reDayMonYear = regexp.MustCompile(`^(\d{1,2})[` + jsSpace + `]+([A-Za-z]{3})[a-z]*[` + jsSpace + `]+(\d{4})$`)
	reISODate    = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})`)
	months       = map[string]string{"jan": "01", "feb": "02", "mar": "03", "apr": "04", "may": "05", "jun": "06",
		"jul": "07", "aug": "08", "sep": "09", "oct": "10", "nov": "11", "dec": "12"}
)

// Date reads a date written as "12 Jan 2026" or "2026-01-12" and returns YYYY-MM-DD, or "".
func Date(s string) string {
	s = Trim(s)
	if m := reDayMonYear.FindStringSubmatch(s); m != nil {
		if mon, ok := months[strings.ToLower(m[2])]; ok {
			day := m[1]
			if len(day) == 1 {
				day = "0" + day
			}
			return m[3] + "-" + mon + "-" + day
		}
	}
	if m := reISODate.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// ParseCSV reads comma-separated text: quoted fields, commas and line breaks inside quotes, doubled
// quotes, and both kinds of line ending. A leading byte-order mark is dropped.
func ParseCSV(text string) [][]string {
	rows := [][]string{}
	var row []string
	var f strings.Builder
	quoted := false
	t := []rune(strings.TrimPrefix(text, "\uFEFF"))
	for i := 0; i < len(t); i++ {
		ch := t[i]
		switch {
		case quoted:
			if ch == '"' {
				if i+1 < len(t) && t[i+1] == '"' {
					f.WriteRune('"')
					i++
				} else {
					quoted = false
				}
			} else {
				f.WriteRune(ch)
			}
		case ch == '"':
			quoted = true
		case ch == ',':
			row = append(row, f.String())
			f.Reset()
		case ch == '\n' || ch == '\r':
			if ch == '\r' && i+1 < len(t) && t[i+1] == '\n' {
				i++
			}
			row = append(row, f.String())
			f.Reset()
			rows = append(rows, row)
			row = nil
		default:
			f.WriteRune(ch)
		}
	}
	if f.Len() > 0 || len(row) > 0 {
		row = append(row, f.String())
		rows = append(rows, row)
	}
	for i := range rows {
		if rows[i] == nil {
			rows[i] = []string{}
		}
	}
	return rows
}

var (
	reSpaces      = regexp.MustCompile(`[` + jsSpace + `]+`)
	reCredSplit   = regexp.MustCompile(`[` + jsSpace + `,&/]+`)
	reCredShape   = regexp.MustCompile(`^[A-Z0-9]{2,8}$`)
	reCredKnown   = regexp.MustCompile(`(?i)^(MBA|PHD|PH\.D|MSC|MS|MA|BA|BS|BSC|CPA|PMP|PGMP|CSM|CSPO|CISSP|CISM|PE|MD|DO|JD|ESQ|CFA|MPH|MENG|MIS|CPO|SAFE|ITIL|EDD|ED\.D|DBA|RN|CCNA|PRINCE2|CAPM|CMA|CIA|MPA|LLM|DDS|DVM|PSM|SPC)$`)
	reCredPhD     = regexp.MustCompile(`(?i)^(Ph|D)$`)
	reGeneration  = regexp.MustCompile(`(?i)^(JR|SR|II|III|IV)$`)
	reCommaSpaces = regexp.MustCompile(`,[` + jsSpace + `]*`)
	credMarks     = strings.NewReplacer("®", "", "™", "", ".", "")
)

func isNameEdge(r rune) bool {
	return IsPictographic(r) || r == 0xFE0F || r == 0x200D || IsSpace(r) || strings.ContainsRune("•·|~*", r)
}

func tidyPart(s string) string {
	s = reBracketed.ReplaceAllString(s, " ")
	s = strings.TrimFunc(s, isNameEdge)
	return Trim(reSpaces.ReplaceAllString(s, " "))
}

// Tidy cleans a name from a connections file: emoji and bracketed text go, credentials after a comma
// go ("Example, MBA, PMP" becomes "Example"), and Jr, Sr, II, III and IV stay without the comma.
func Tidy(first, last string) string {
	f, l := tidyPart(first), tidyPart(last)
	if i := strings.Index(l, ","); i > 0 {
		var tokens []string
		for _, t := range reCredSplit.Split(l[i+1:], -1) {
			if t != "" {
				tokens = append(tokens, t)
			}
		}
		every := func(test func(string) bool) bool {
			for _, t := range tokens {
				if !test(t) {
					return false
				}
			}
			return len(tokens) > 0
		}
		isCredential := func(t string) bool {
			t = credMarks.Replace(t)
			return reCredShape.MatchString(t) || reCredKnown.MatchString(t) || reCredPhD.MatchString(t)
		}
		isGeneration := func(t string) bool { return reGeneration.MatchString(strings.ReplaceAll(t, ".", "")) }
		switch {
		case every(isCredential):
			l = Trim(l[:i])
		case every(isGeneration):
			if loc := reCommaSpaces.FindStringIndex(l); loc != nil { // the first comma only
				l = l[:loc[0]] + " " + l[loc[1]:]
			}
		}
	}
	switch {
	case f != "" && l != "":
		return f + " " + l
	case f != "":
		return f
	}
	return l
}

// Parsed is a connections file, read.
type Parsed struct {
	Rows     []Row
	Redacted int  // rows with no name: LinkedIn withholds some
	IsExport bool // true for LinkedIn's own export, which starts with a "Notes:" block
}

var (
	reFirstName = regexp.MustCompile(`(?i)^first name$`)
	reURLHeader = regexp.MustCompile(`(?i)^(profile )?url$`)
	reNotes     = regexp.MustCompile(`(?i)^notes:?$`)
	reEmail     = regexp.MustCompile(`^[^@` + jsSpace + `]+@[^@` + jsSpace + `]+$`)
)

// Parse reads a connections file. It reports false when the text has no header row with a first name
// and a profile link, which means it is not a connections file.
func Parse(text string) (*Parsed, bool) {
	all := ParseCSV(text)
	header := -1
	for i, r := range all {
		hasFirst, hasURL := false, false
		for _, c := range r {
			c = Trim(c)
			hasFirst = hasFirst || reFirstName.MatchString(c)
			hasURL = hasURL || reURLHeader.MatchString(c)
		}
		if hasFirst && hasURL {
			header = i
			break
		}
	}
	if header < 0 {
		return nil, false
	}
	p := &Parsed{Rows: []Row{}}
	for _, r := range all[:header] {
		if len(r) > 0 && reNotes.MatchString(Trim(r[0])) {
			p.IsExport = true
		}
	}
	heads := make([]string, len(all[header]))
	for i, c := range all[header] {
		heads[i] = Lower(Trim(c))
	}
	col := func(names ...string) int {
		for i, h := range heads {
			for _, n := range names {
				if h == n {
					return i
				}
			}
		}
		return -1
	}
	iFirst, iLast, iURL := col("first name"), col("last name"), col("url", "profile url")
	iEmail, iCompany, iRole, iDate := col("email address", "email"), col("company"), col("position"), col("connected on")
	get := func(r []string, i int) string {
		if i >= 0 && i < len(r) {
			return Trim(r[i])
		}
		return ""
	}
	for _, r := range all[header+1:] {
		first, last := get(r, iFirst), get(r, iLast)
		raw := strings.TrimSpace(first + " " + last)
		if first == "" || last == "" {
			raw = first + last
		}
		if raw == "" {
			for _, c := range r {
				if Trim(c) != "" {
					p.Redacted++
					break
				}
			}
			continue
		}
		name := Tidy(first, last)
		if name == "" {
			name = raw
		}
		row := Row{"n": name}
		if p.IsExport {
			row["q"] = "x"
		}
		if name != raw {
			row["f"] = raw
		}
		if u := ProfileURL(get(r, iURL)); u != "" {
			row["u"] = u
		}
		if e := Lower(get(r, iEmail)); reEmail.MatchString(e) {
			row["e"] = e
		}
		if c := get(r, iCompany); c != "" {
			row["c"] = c
		}
		if role := get(r, iRole); role != "" {
			row["r"] = role
		}
		if d := Date(get(r, iDate)); d != "" {
			row["d"] = d
		}
		p.Rows = append(p.Rows, row)
	}
	return p, true
}

// Merge lays a newly read file over the rows already kept. A row with the same key is updated; any
// other row is added at the end. Rows are never dropped.
//
// When LinkedIn's own export (fromExport) arrives over a row that did not come from an export, the
// earlier name is kept, and an earlier role that differs is kept as the headline.
func Merge(existing, incoming []Row, fromExport bool) (out []Row, added, updated int) {
	index := map[string]int{}
	for _, r := range existing {
		k := Key(r)
		if i, ok := index[k]; ok {
			out[i] = r
			continue
		}
		index[k] = len(out)
		out = append(out, r)
	}
	for _, r := range incoming {
		k := Key(r)
		i, ok := index[k]
		if !ok {
			index[k] = len(out)
			out = append(out, r)
			added++
			continue
		}
		old := out[i]
		n := Row{}
		for f, v := range old {
			n[f] = v
		}
		keep := fromExport && old["q"] != "x"
		for f, v := range r {
			if v == "" || f == "q" {
				continue
			}
			if keep && (f == "n" || f == "f") && old[f] != "" {
				continue
			}
			if keep && f == "r" && old["r"] != "" && old["r"] != v && old["h"] == "" {
				n["h"] = old["r"]
			}
			n[f] = v
		}
		if fromExport && !keep {
			n["q"] = "x"
		}
		out[i] = n
		updated++
	}
	return out, added, updated
}
