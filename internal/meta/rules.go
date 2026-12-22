package meta

import (
	"encoding/json"
	"fmt"
	"strings"
)

// This file holds what the admin screens are allowed to offer: which kinds of field the owner may
// add, which comparisons a view may make on each kind, and which flags each built-in list has. The
// screens are drawn from these tables, and the rules check against the same tables, so the two
// cannot drift apart.

// CustomPrefix starts the key of every list, field and view the owner adds. A later rolly can then
// add a built-in of any name without colliding with something the owner made.
const CustomPrefix = "x_"

// FieldType describes one kind of field for the admin screens.
type FieldType struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
}

// FieldTypes are the kinds of field the owner may add, in the order the screen offers them.
var FieldTypes = []FieldType{
	{TypeText, "Short text", "One line, such as a nickname or a city."},
	{TypeLongText, "Long text", "A few lines, such as how you met."},
	{TypeDate, "Date", "A day, such as a birthday."},
	{TypeNumber, "Number", "A number, such as a count or a score."},
	{TypeBool, "Yes or no", "A tick box."},
	{TypeChoice, "One choice from a list", "Pick one, such as a tier."},
	{TypeMultiChoice, "Several choices from a list", "Pick any number, such as interests."},
	{TypeList, "Several short texts", "One per line, such as children's names."},
	{TypeLinks, "Links", "Web links, one per line."},
	{TypeEmails, "Email addresses", "One per line."},
}

func knownType(t string) bool {
	for _, ft := range FieldTypes {
		if ft.Key == t {
			return true
		}
	}
	return false
}

// DefaultMerge returns what happens to a new field of this kind when two people are merged: a list
// is combined, anything else is filled in when the main record has nothing. The owner's own marks
// stay as the main record has them, like the built-in ones.
func DefaultMerge(layer, fieldType string) string {
	if layer == LayerMine {
		return MergeKeep
	}
	if (Field{Type: fieldType}).IsList() && fieldType != TypeMultiChoice {
		return MergeUnion
	}
	return MergeFill
}

// The comparisons a view can make on a field.
const (
	OpSet      = "set"      // has a value
	OpEmpty    = "empty"    // has no value
	OpIs       = "is"       // is exactly this, or includes it for a list
	OpContains = "contains" // contains this text, ignoring case
	OpBefore   = "before"   // a date before this one
	OpAfter    = "after"    // a date after this one
	OpAtLeast  = "at_least" // a number at least this big
	OpAtMost   = "at_most"  // a number at most this big
)

// Op describes one comparison for the admin screens.
type Op struct {
	Key        string `json:"key"`
	Label      string `json:"label"`
	NeedsValue bool   `json:"needs_value"`
}

var allOps = map[string]Op{
	OpSet:      {OpSet, "has a value", false},
	OpEmpty:    {OpEmpty, "is empty", false},
	OpIs:       {OpIs, "is", true},
	OpContains: {OpContains, "contains", true},
	OpBefore:   {OpBefore, "is before", true},
	OpAfter:    {OpAfter, "is after", true},
	OpAtLeast:  {OpAtLeast, "is at least", true},
	OpAtMost:   {OpAtMost, "is at most", true},
}

// OpsFor returns the comparisons that make sense for a kind of field.
func OpsFor(fieldType string) []Op {
	var keys []string
	switch fieldType {
	case TypeText, TypeLongText, TypeList, TypeEmails, TypeLinks:
		keys = []string{OpSet, OpEmpty, OpIs, OpContains}
	case TypeChoice, TypeMultiChoice:
		keys = []string{OpSet, OpEmpty, OpIs}
	case TypeDate:
		keys = []string{OpSet, OpEmpty, OpIs, OpBefore, OpAfter}
	case TypeNumber:
		keys = []string{OpSet, OpEmpty, OpIs, OpAtLeast, OpAtMost}
	case TypeBool:
		keys = []string{OpIs}
	}
	out := make([]Op, 0, len(keys))
	for _, k := range keys {
		out = append(out, allOps[k])
	}
	return out
}

// The tests a view's filter may use, and the arguments each needs.
var filterTests = map[string][]string{
	"all":             nil,
	"known":           nil,
	"evidence_level":  {"key"},
	"has_interaction": nil,
	"invite_ready":    nil,
	"status_flag":     {"flag"},
	"closeness_flag":  {"flag"},
	"marked":          nil,
	"edited":          nil,
	"enriched":        nil,
	"duplicates":      nil,
	"hidden":          nil,
	"field":           {"field", "op"},
	TestAllOf:         nil,
}

// TestAllOf is the filter test that joins several others: a person must pass every one.
const TestAllOf = "all_of"

// MaxConditions is the most conditions one view may join.
const MaxConditions = 8

// Filter is a view's filter, as stored: {"test": "<name>", ...its arguments}.
type Filter struct {
	Test  string   `json:"test"`
	Key   string   `json:"key,omitempty"`
	Flag  string   `json:"flag,omitempty"`
	Field string   `json:"field,omitempty"`
	Op    string   `json:"op,omitempty"`
	Value string   `json:"value,omitempty"`
	Of    []Filter `json:"of,omitempty"`
}

// ParseFilter reads a stored filter.
func ParseFilter(raw json.RawMessage) (Filter, error) {
	var f Filter
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("the filter is not valid: %w", err)
	}
	return f, nil
}

// ValidateFilter checks that a view's filter can be worked out against this metadata: the test is
// one rolly knows, it has its arguments, and a field it names exists and can be compared that way.
func (m *Meta) ValidateFilter(raw json.RawMessage) error {
	f, err := ParseFilter(raw)
	if err != nil {
		return err
	}
	return m.checkFilter(f, true)
}

func (m *Meta) checkFilter(f Filter, top bool) error {
	args, ok := filterTests[f.Test]
	if !ok {
		return fmt.Errorf("the filter uses an unknown test %q", f.Test)
	}
	given := map[string]string{"key": f.Key, "flag": f.Flag, "field": f.Field, "op": f.Op}
	for _, a := range args {
		if given[a] == "" {
			return fmt.Errorf("the filter test %q needs %q", f.Test, a)
		}
	}
	switch f.Test {
	case TestAllOf:
		if !top {
			return fmt.Errorf("a group of conditions cannot hold another group")
		}
		if len(f.Of) == 0 || len(f.Of) > MaxConditions {
			return fmt.Errorf("a view needs between 1 and %d conditions", MaxConditions)
		}
		for _, sub := range f.Of {
			if sub.Test == "hidden" || sub.Test == "duplicates" {
				return fmt.Errorf("the %q test has its own view and cannot be joined with others", sub.Test)
			}
			if err := m.checkFilter(sub, false); err != nil {
				return err
			}
		}
	case "evidence_level":
		if _, ok := m.Option(VocabEvidence, f.Key); !ok {
			return fmt.Errorf("the filter names an evidence level that does not exist: %q", f.Key)
		}
	case "field":
		fd, ok := m.Field(f.Field)
		if !ok {
			return fmt.Errorf("the filter tests a field that does not exist: %q", f.Field)
		}
		var op *Op
		for _, o := range OpsFor(fd.Type) {
			if o.Key == f.Op {
				op = &o
			}
		}
		if op == nil {
			return fmt.Errorf("the field %q cannot be compared with %q", fd.Label, f.Op)
		}
		if op.NeedsValue && strings.TrimSpace(f.Value) == "" {
			return fmt.Errorf("the comparison %q on %q needs a value", op.Label, fd.Label)
		}
		if op.NeedsValue && (fd.Type == TypeChoice || fd.Type == TypeMultiChoice) {
			if _, ok := m.Option(fd.VocabKey, f.Value); !ok {
				return fmt.Errorf("%q is not a choice in the list the field %q uses", f.Value, fd.Label)
			}
		}
		if fd.Type == TypeBool && f.Value != "true" && f.Value != "false" {
			return fmt.Errorf("a yes-or-no field is compared with true or false, not %q", f.Value)
		}
	}
	return nil
}

// FieldsUsedBy returns the keys of the fields a filter tests.
func FieldsUsedBy(raw json.RawMessage) []string {
	f, err := ParseFilter(raw)
	if err != nil {
		return nil
	}
	var out []string
	for _, sub := range append([]Filter{f}, f.Of...) {
		if sub.Test == "field" {
			out = append(out, sub.Field)
		}
	}
	return out
}

// Flag describes one flag of a list for the admin screens.
type Flag struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	// One means exactly one choice of the list carries the flag: switching it on for a choice moves
	// it there. It cannot be switched off, only moved.
	One bool `json:"one,omitempty"`
	// Pick names the list this flag's value is chosen from, for a flag that is a choice and not a
	// switch (an interaction type's channel).
	Pick string `json:"pick,omitempty"`
}

// ListRules says what the owner may do to a list.
type ListRules struct {
	Add     bool   `json:"add"`     // choices can be added
	Reorder bool   `json:"reorder"` // choices can be moved
	Switch  bool   `json:"switch"`  // choices can be switched off and on
	Short   bool   `json:"short"`   // choices have a short label
	Flags   []Flag `json:"flags"`
	Note    string `json:"note,omitempty"`
}

// RulesFor returns what the owner may do to a list. A list the owner made has no flags: nothing in
// rolly's own logic reads it.
func RulesFor(vocab string) ListRules {
	switch vocab {
	case VocabCloseness:
		return ListRules{Add: true, Reorder: true, Switch: true, Flags: []Flag{
			{Name: FlagWarm, Label: "Counts as warm", Hint: "People at this level show in \"warm or closer\" and can be offered the newsletter invite."},
		}, Note: "The order runs from least close to closest. The \"not rated\" choice is where everyone starts and stays first."}
	case VocabStatus:
		return ListRules{Add: true, Reorder: true, Switch: true, Flags: []Flag{
			{Name: FlagDefault, Label: "Where everyone starts", Hint: "The status a person has before you set one.", One: true},
			{Name: FlagBlocksInvite, Label: "No invite", Hint: "People with this status are not offered the newsletter invite."},
			{Name: FlagInvited, Label: "Means invited", Hint: "\"I sent it\" sets this status.", One: true},
			{Name: FlagOptedIn, Label: "Means subscribed", Hint: "People with this status show in \"opted in\"."},
			{Name: FlagNoLookup, Label: "Never look up", Hint: "People with this status are never sent to a lookup service."},
		}}
	case VocabChannel:
		return ListRules{Add: true, Reorder: true, Switch: true}
	case VocabType:
		return ListRules{Add: true, Reorder: true, Switch: true, Flags: []Flag{
			{Name: FlagDefault, Label: "Offered first", Hint: "The kind picked for you when you log an interaction.", One: true},
			{Name: KeyChannel, Label: "Switches on", Hint: "Logging this kind ticks that place under \"where you've talked\".", Pick: VocabChannel},
			{Name: FlagInviteLog, Label: "Logged by \"I sent it\"", Hint: "The kind used for the entry that \"I sent it\" writes.", One: true},
			{Name: FlagYouHelped, Label: "You helped them", Hint: "Counts on your side of the \"give and take\" report."},
			{Name: FlagTheyHelped, Label: "They helped you", Hint: "Counts on their side of the \"give and take\" report."},
		}}
	case VocabSource:
		return ListRules{Add: true, Reorder: true, Switch: true, Short: true, Flags: []Flag{
			{Name: FlagCore, Label: "Core source", Hint: "Gets a filter chip above the list and counts toward \"in 2+ sources\"."},
		}, Note: "The order here is the order of the chips and of the tags on each person."}
	case VocabEvidence:
		return ListRules{Note: "These three levels come with imported records, and merging relies on their order. They can be renamed, nothing more."}
	}
	return ListRules{Add: true, Reorder: true, Switch: true}
}

// flagFor finds a list's flag by name.
func flagFor(vocab, name string) (Flag, bool) {
	for _, f := range RulesFor(vocab).Flags {
		if f.Name == name {
			return f, true
		}
	}
	return Flag{}, false
}

// FlagFor finds a list's flag by name.
func FlagFor(vocab, name string) (Flag, bool) { return flagFor(vocab, name) }

// NewKey makes a key for something the owner adds: the custom prefix, then the label as a slug, then
// a number if that is taken.
func NewKey(label string, taken func(key string) bool) string {
	base := Slug(label)
	if base == "" {
		base = "item"
	}
	if len(base) > 40 {
		base = strings.TrimRight(base[:40], "_")
	}
	key := CustomPrefix + base
	for n := 2; taken(key); n++ {
		key = fmt.Sprintf("%s%s_%d", CustomPrefix, base, n)
	}
	return key
}

// OptionNameTaken reports whether a list already has a choice that this name would be confused with:
// one with the same label (ignoring case), or one stored under that very word. except names the choice
// being renamed, which may keep its own name.
func (m *Meta) OptionNameTaken(vocab, label, except string) bool {
	o, ok := m.OptionByLabel(vocab, label)
	return ok && o.Key != except
}

// FieldNameTaken reports whether another field already has this label, ignoring case.
func (m *Meta) FieldNameTaken(label, except string) bool {
	want := strings.ToLower(strings.TrimSpace(label))
	for _, f := range m.Fields {
		if f.Key != except && strings.ToLower(strings.TrimSpace(f.Label)) == want {
			return true
		}
	}
	return false
}

// ViewNameTaken reports whether another view already has this label, ignoring case.
func (m *Meta) ViewNameTaken(label, except string) bool {
	want := strings.ToLower(strings.TrimSpace(label))
	for _, v := range m.Views {
		if v.Key != except && strings.ToLower(strings.TrimSpace(v.Label)) == want {
			return true
		}
	}
	return false
}

// CheckAdmin checks what Validate leaves alone: that everything has a name and is of a kind rolly
// knows. The admin rules call both before every save.
func (m *Meta) CheckAdmin() error {
	for key, v := range m.Vocabs {
		if strings.TrimSpace(v.Label) == "" {
			return fmt.Errorf("the list %q needs a name", key)
		}
		for _, o := range v.Options {
			if strings.TrimSpace(o.Label) == "" || o.Key == "" {
				return fmt.Errorf("a choice in %q needs a name", v.Label)
			}
		}
	}
	for _, f := range m.Fields {
		if strings.TrimSpace(f.Label) == "" {
			return fmt.Errorf("the field %q needs a name", f.Key)
		}
		if !f.System && !knownType(f.Type) {
			return fmt.Errorf("the field %q has a kind rolly does not know: %q", f.Label, f.Type)
		}
		if f.Layer != LayerRecord && f.Layer != LayerMine {
			return fmt.Errorf("the field %q has an unknown layer %q", f.Label, f.Layer)
		}
		if f.AgentAccess != AccessNone && f.AgentAccess != AccessRead && f.AgentAccess != AccessWrite {
			return fmt.Errorf("the field %q has an unknown agent setting %q", f.Label, f.AgentAccess)
		}
	}
	for _, v := range m.Views {
		if strings.TrimSpace(v.Label) == "" {
			return fmt.Errorf("the view %q needs a name", v.Key)
		}
	}
	return nil
}
