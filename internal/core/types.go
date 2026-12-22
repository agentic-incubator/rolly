package core

import "github.com/agentic-incubator/rolly/internal/meta"

// Membership says a person belongs to a source: which one, which cohort or detail, where they were
// seen there, how many posts, and when they were last seen.
type Membership struct {
	Source   string   `json:"source"` // a key in the source list
	Detail   string   `json:"detail,omitempty"`
	SeenIn   []string `json:"seen_in,omitempty"`
	Posts    int      `json:"posts,omitempty"`
	LastSeen string   `json:"last_seen,omitempty"`
}

// Interaction is one entry in a person's relationship history.
type Interaction struct {
	ContactID string `json:"contact_id"`
	ID        string `json:"id"`
	Date      string `json:"date"` // YYYY-MM-DD
	Type      string `json:"type"` // a key in the interaction type list
	Text      string `json:"text"`
	At        int64  `json:"at"`             // when it was logged
	From      string `json:"from,omitempty"` // the contact a merge copied it from
	RemovedAt int64  `json:"removed_at,omitempty"`
}

// PhotoRef points at a photo file inside the data folder's photos folder.
type PhotoRef struct {
	File   string `json:"file"`
	Mime   string `json:"mime"`
	Origin string `json:"origin"` // "mine" or "import"
}

// MergeReceipt says exactly what a merge added to the main record, so an unmerge can take the same
// things out again. The field names are the page's, so receipts the page wrote can be read as they
// are; closeness, status and channels hold keys from the lists.
type MergeReceipt struct {
	ID            string   `json:"id"` // the contact that was folded in
	Name          string   `json:"name"`
	At            int64    `json:"at"`
	AddedLogIDs   []string `json:"addedLogIds"`
	NoteAdded     string   `json:"noteAdded"`
	ChannelsAdded []string `json:"channelsAdded"`
	CloseBefore   string   `json:"closeBefore,omitempty"`
	CloseAfter    string   `json:"closeAfter,omitempty"`
	StatusBefore  string   `json:"statusBefore,omitempty"`
	StatusAfter   string   `json:"statusAfter,omitempty"`
	PhotoAdded    bool     `json:"photoAdded"`
}

// Contact is a person as the owner sees them: the layers worked out into one picture.
type Contact struct {
	ID          string         `json:"id"`
	Fields      map[string]any `json:"fields"`
	Memberships []Membership   `json:"memberships"`
	// Aliases are the names of records merged into this one. Search finds the person by them.
	Aliases         []string       `json:"aliases,omitempty"`
	Edited          bool           `json:"edited"`         // the owner corrected an imported record
	AddedByOwner    bool           `json:"added_by_owner"` // the owner (or an agent) added this person by hand
	Hidden          bool           `json:"hidden"`
	Staff           bool           `json:"staff"`
	Marked          bool           `json:"marked"`                // the owner has rated, noted or logged something
	MergedInto      string         `json:"merged_into,omitempty"` // set when this person was folded into another
	Merged          []MergeReceipt `json:"merged,omitempty"`      // what was folded into this person
	Photo           *PhotoRef      `json:"photo,omitempty"`
	Hunter          *ContactHunter `json:"hunter,omitempty"` // nil when Hunter said nothing
	Interactions    int            `json:"interactions"`
	LastInteraction *Interaction   `json:"last_interaction,omitempty"`
}

// Str returns a text field, or "".
func (c *Contact) Str(key string) string { return str(c.Fields[key]) }

// List returns a list field.
func (c *Contact) List(key string) []string { return list(c.Fields[key]) }

// Name returns the person's name.
func (c *Contact) Name() string { return c.Str(meta.FieldName) }

// Texts the page wrote into records, kept word for word so imported and new records read the same.
const (
	textAddedByYou      = "Added by you"       // the evidence line on a person the owner added
	textAddedByYouLower = "added by you"       // "seen in" on a source the owner typed in
	textLinkedInExport  = "LinkedIn export"    // "seen in" on the LinkedIn source
	textOnLinkedInSince = "On LinkedIn since " // + the date, or textUnknownDate
	textUnknownDate     = "an unknown date"
	textConnected       = "connected " // + the date: the detail of a LinkedIn membership
	textNewContact      = "New contact"
	textUnnamed         = "Unnamed"
)
