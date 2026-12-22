// Package pagedata reads a copy of the rolodex page's data from a folder on disk, in the shapes the
// page kept it. It only reads and checks; internal/core decides what to do with what it finds.
//
// The folder holds up to four files:
//
//	contacts.json  the page's contact list (or page.html, the saved page, which carries the same list)
//	marks.json     the owner's marks: one object per contact id
//	linkedin.json  the LinkedIn connections the page had stored
//	photos.json    the photo thumbnails the page had stored
//
// Only the contact list is required. A file that is missing is reported as missing, never guessed.
package pagedata

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// File names inside an export folder.
const (
	ContactsFile = "contacts.json"
	PageFile     = "page.html"
	MarksFile    = "marks.json"
	LinkedInFile = "linkedin.json"
	PhotosFile   = "photos.json"
)

// Membership is one line of a contact's sources. The page wrote it as a list, [name, cohort, where
// seen, posts, last seen], and in edits sometimes as an object; both are read.
type Membership struct {
	Name   string
	Cohort string
	Where  []string
	Posts  int
	Last   string
}

// UnmarshalJSON reads either shape.
func (m *Membership) UnmarshalJSON(b []byte) error {
	var obj struct {
		Name   string   `json:"name"`
		Cohort *string  `json:"cohort"`
		Where  []string `json:"where"`
		Posts  float64  `json:"posts"`
		Last   *string  `json:"last"`
	}
	if len(b) > 0 && b[0] == '{' {
		if err := json.Unmarshal(b, &obj); err != nil {
			return err
		}
		*m = Membership{Name: obj.Name, Cohort: deref(obj.Cohort), Where: obj.Where, Posts: int(obj.Posts), Last: deref(obj.Last)}
		return nil
	}
	var parts []json.RawMessage
	if err := json.Unmarshal(b, &parts); err != nil {
		return fmt.Errorf("a source line must be a list or an object: %w", err)
	}
	*m = Membership{}
	get := func(i int, into any) {
		if i < len(parts) && string(parts[i]) != "null" {
			_ = json.Unmarshal(parts[i], into) // a part of the wrong kind is left empty
		}
	}
	var posts float64
	get(0, &m.Name)
	get(1, &m.Cohort)
	get(2, &m.Where)
	get(3, &posts)
	get(4, &m.Last)
	m.Posts = int(posts)
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Contact is one person in the page's list, with the page's short field names.
type Contact struct {
	ID          string       `json:"id"`
	Name        string       `json:"n"`
	Emails      []string     `json:"e"`
	OtherEmails []string     `json:"x"` // also seen in their posts
	Company     *string      `json:"c"`
	Role        *string      `json:"r"`
	Location    *string      `json:"l"`
	ChatHandle  *string      `json:"d"`
	Links       []string     `json:"k"`
	Staff       *string      `json:"s"` // the group they are staff of
	Evidence    []string     `json:"v"`
	MergeNotes  []string     `json:"m"`
	Level       int          `json:"w"` // 1 interaction found, 2 active, 3 roster only
	Sources     []Membership `json:"p"`
}

// LogEntry is one entry of a person's relationship history.
type LogEntry struct {
	ID   string  `json:"id"`
	Date string  `json:"date"`
	Type string  `json:"type"`
	Text string  `json:"text"`
	At   float64 `json:"at"`
	From string  `json:"from"`
}

// Edit is the owner's correction to a contact. A field that is absent was not edited; a field that is
// present and null was cleared. Has tells the two apart.
type Edit struct {
	IsNew      bool
	Has        map[string]bool // by the page's field letter: n e r c l d k p
	Name       string
	Emails     []string
	Role       string
	Company    string
	Location   string
	ChatHandle string
	Links      []string
	Sources    []Membership
}

// UnmarshalJSON keeps track of which fields were present.
func (e *Edit) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*e = Edit{Has: map[string]bool{}}
	if v, ok := raw["isNew"]; ok {
		_ = json.Unmarshal(v, &e.IsNew)
	}
	for letter, into := range map[string]any{"n": &e.Name, "e": &e.Emails, "r": &e.Role, "c": &e.Company,
		"l": &e.Location, "d": &e.ChatHandle, "k": &e.Links, "p": &e.Sources} {
		v, ok := raw[letter]
		if !ok {
			continue
		}
		e.Has[letter] = true
		if string(v) == "null" {
			continue
		}
		if err := json.Unmarshal(v, into); err != nil {
			return fmt.Errorf("the edited field %q is not in a shape rolly knows: %w", letter, err)
		}
	}
	return nil
}

// Receipt is the page's record of one merge.
type Receipt struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	At            float64  `json:"at"`
	AddedLogIDs   []string `json:"addedLogIds"`
	NoteAdded     string   `json:"noteAdded"`
	ChannelsAdded []string `json:"channelsAdded"`
	CloseBefore   *string  `json:"closeBefore"`
	CloseAfter    *string  `json:"closeAfter"`
	StatusBefore  *string  `json:"statusBefore"`
	StatusAfter   *string  `json:"statusAfter"`
	PhotoAdded    bool     `json:"photoAdded"`
}

// Mark is everything the owner recorded about one contact.
type Mark struct {
	Status     string     `json:"status"`
	Channels   []string   `json:"channels"`
	Note       string     `json:"note"`
	Close      string     `json:"close"`
	Log        []LogEntry `json:"log"`
	Edit       *Edit      `json:"edit"`
	Hidden     bool       `json:"hidden"`
	Photo      string     `json:"photo"` // a data: link
	Merged     []Receipt  `json:"merged"`
	MergedInto string     `json:"mergedInto"`
	UpdatedAt  float64    `json:"updatedAt"`
}

// Photo is one stored thumbnail: the contact id or LinkedIn profile name it is filed under, and the
// picture as a data: link.
type Photo struct {
	Key string
	URL string
}

// Export is a folder of page data, read.
type Export struct {
	Dir         string
	Contacts    []Contact
	Marks       map[string]Mark
	LinkedIn    []pagerules.Row
	Photos      []Photo
	HasMarks    bool
	HasLinkedIn bool
	HasPhotos   bool
}

// MarkIDs returns the ids that have marks, in a steady order.
func (e *Export) MarkIDs() []string {
	ids := make([]string, 0, len(e.Marks))
	for id := range e.Marks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Load reads an export folder.
func Load(dir string) (*Export, error) {
	e := &Export{Dir: dir, Marks: map[string]Mark{}}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("the folder %s cannot be read: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is a file, not a folder", dir)
	}

	raw, found, err := read(dir, ContactsFile)
	if err != nil {
		return nil, err
	}
	if !found {
		page, pageFound, err := read(dir, PageFile)
		if err != nil {
			return nil, err
		}
		if !pageFound {
			return nil, fmt.Errorf("%s has no %s and no %s, so there is no contact list to import", dir, ContactsFile, PageFile)
		}
		if raw, err = contactsFromPage(page); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Join(dir, PageFile), err)
		}
	}
	if err := json.Unmarshal(raw, &e.Contacts); err != nil {
		return nil, fmt.Errorf("the contact list in %s is not a list of contacts: %w", dir, err)
	}
	seen := map[string]bool{}
	for i, c := range e.Contacts {
		switch {
		case c.ID == "":
			return nil, fmt.Errorf("contact number %d in the list has no id", i+1)
		case seen[c.ID]:
			return nil, fmt.Errorf("the id %q appears twice in the contact list", c.ID)
		}
		seen[c.ID] = true
	}

	if raw, found, err = read(dir, MarksFile); err != nil {
		return nil, err
	} else if found {
		e.HasMarks = true
		if err := json.Unmarshal(raw, &e.Marks); err != nil {
			return nil, fmt.Errorf("%s is not a set of marks by contact id: %w", MarksFile, err)
		}
	}
	if raw, found, err = read(dir, LinkedInFile); err != nil {
		return nil, err
	} else if found {
		e.HasLinkedIn = true
		if e.LinkedIn, err = linkedInRows(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", LinkedInFile, err)
		}
	}
	if raw, found, err = read(dir, PhotosFile); err != nil {
		return nil, err
	} else if found {
		e.HasPhotos = true
		if e.Photos, err = ParsePhotos(raw); err != nil {
			return nil, fmt.Errorf("%s: %w", PhotosFile, err)
		}
	}
	return e, nil
}

func read(dir, name string) (raw []byte, found bool, err error) {
	raw, err = os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

var reDataScript = regexp.MustCompile(`(?s)<script[^>]*\bid=["']data["'][^>]*>(.*?)</script>`)

// contactsFromPage pulls the contact list out of a saved copy of the page, where it sits in a
// <script id="data"> block.
func contactsFromPage(page []byte) ([]byte, error) {
	m := reDataScript.FindSubmatch(page)
	if m == nil {
		return nil, errors.New(`this is not a saved rolodex page: it has no <script id="data"> block`)
	}
	return m[1], nil
}

// linkedInRows reads the stored LinkedIn connections: either the page's chunks ({n, rows}), in any
// order, or a plain list of rows. Like the page, a later row with the same key replaces an earlier
// one and keeps its place.
func linkedInRows(raw []byte) ([]pagerules.Row, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("expected a list: %w", err)
	}
	type chunk struct {
		N    float64         `json:"n"`
		Rows []pagerules.Row `json:"rows"`
	}
	var chunks []chunk
	var flat []pagerules.Row
	for _, it := range items {
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(it, &probe); err != nil {
			return nil, fmt.Errorf("expected a list of objects: %w", err)
		}
		if _, isChunk := probe["rows"]; isChunk {
			var c chunk
			if err := json.Unmarshal(it, &c); err != nil {
				return nil, err
			}
			chunks = append(chunks, c)
			continue
		}
		if row := toRow(probe); len(row) > 0 {
			flat = append(flat, row)
		}
	}
	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].N < chunks[j].N })
	for _, c := range chunks {
		flat = append(flat, c.Rows...)
	}
	var out []pagerules.Row
	index := map[string]int{}
	for _, r := range flat {
		k := pagerules.Key(r)
		if i, ok := index[k]; ok {
			out[i] = r
			continue
		}
		index[k] = len(out)
		out = append(out, r)
	}
	return out, nil
}

// toRow keeps the text fields of a row and drops anything else.
// rowLetters are the page's short names for the parts of a LinkedIn connection.
const rowLetters = "nfuecrdlahq"

// toRow reads one connection. Anything that is not a part of a connection is left out, so an object
// that is something else (the page kept a note of its last import beside the rows) reads as empty.
func toRow(obj map[string]json.RawMessage) pagerules.Row {
	row := pagerules.Row{}
	for k, v := range obj {
		var s string
		if len(k) == 1 && strings.Contains(rowLetters, k) && json.Unmarshal(v, &s) == nil && s != "" {
			row[k] = s
		}
	}
	return row
}

// ParsePhotos reads stored photos: either the page's chunks ({n, items: [{s, u}]}) or a photos file
// as it was first imported, a list of [key, link] pairs. Entries of any other shape are dropped, as
// the page drops them. Whether each picture is usable is for the importer to decide.
func ParsePhotos(raw []byte) ([]Photo, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("expected a list: %w", err)
	}
	type chunk struct {
		N     float64 `json:"n"`
		Items []struct {
			S string `json:"s"`
			U string `json:"u"`
		} `json:"items"`
	}
	var chunks []chunk
	var out []Photo
	for _, it := range items {
		var pair []json.RawMessage
		if json.Unmarshal(it, &pair) == nil {
			var p Photo
			if len(pair) >= 2 && json.Unmarshal(pair[0], &p.Key) == nil && json.Unmarshal(pair[1], &p.URL) == nil {
				out = append(out, p)
			}
			continue
		}
		var c chunk
		if json.Unmarshal(it, &c) == nil {
			chunks = append(chunks, c)
		}
	}
	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].N < chunks[j].N })
	for _, c := range chunks {
		for _, it := range c.Items {
			out = append(out, Photo{Key: it.S, URL: it.U})
		}
	}
	return out, nil
}
