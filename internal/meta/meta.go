// Package meta holds the metadata the owner manages: lists of choices, fields, saved views and
// settings. See docs/adr/ADR-006-layers-metadata-journal.md.
//
// The rolodex page had these typed into its code. Here they are rows in the database. The rule that
// keeps that safe: logic reads what a choice means (its rank and its flags), never its label, so the
// owner can rename "Warm" to anything and nothing breaks.
package meta

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// The lists every rolly has. An owner can add more.
const (
	VocabCloseness = "closeness"
	VocabStatus    = "status"
	VocabChannel   = "channel"
	VocabType      = "interaction_type"
	VocabSource    = "source"
	VocabEvidence  = "evidence_level"
)

// Flags in an option's meaning. Logic asks for these, never for a label.
const (
	FlagDefault      = "default"        // the choice used when nothing is set
	FlagUnrated      = "unrated"        // closeness: means "no rating yet"
	FlagWarm         = "counts_as_warm" // closeness: warm or closer
	FlagBlocksInvite = "blocks_invite"  // status: do not offer the newsletter invite
	FlagNoLookup     = "no_lookup"      // status: never send this person to a lookup service
	FlagInvited      = "invited"        // status: the invite was sent
	FlagOptedIn      = "opted_in"       // status: subscribed
	FlagKnown        = "known"          // evidence level: an interaction was found
	FlagCore         = "core"           // source: counts as a core source
	FlagInviteLog    = "invite_log"     // interaction type: used when the owner says "I sent it"
	KeyChannel       = "channel"        // interaction type: the channel this kind implies (a channel key)
	FlagYouHelped    = "you_helped"     // interaction type: the owner helped this person
	FlagTheyHelped   = "they_helped"    // interaction type: this person helped the owner
)

// Field types.
const (
	TypeText        = "text"
	TypeLongText    = "long_text"
	TypeList        = "list"       // a list of short texts
	TypeEmails      = "email_list" // a list of email addresses, kept in lower case
	TypeLinks       = "link_list"  // a list of web links; one LinkedIn profile is never listed twice
	TypeChoice      = "choice"     // one choice from a list
	TypeMultiChoice = "multi_choice"
	TypeDate        = "date"
	TypeNumber      = "number"
	TypeBool        = "bool"
)

// Field layers: a record field comes from imports and can be corrected by the owner; a mine field is
// the owner's own mark.
const (
	LayerRecord = "record"
	LayerMine   = "mine"
)

// What happens to a field when two people are merged.
const (
	MergeKeep    = "keep"     // the main record's value stays
	MergeFill    = "fill"     // an empty value is filled from the other record
	MergeUnion   = "union"    // lists are combined
	MergeMinRank = "min_rank" // the choice with the lower rank wins
	MergeAlias   = "alias"    // the other record's value becomes an extra search name
)

// Agent access to a field.
const (
	AccessNone  = "none"
	AccessRead  = "read"
	AccessWrite = "write"
)

// Option is one choice in a list.
type Option struct {
	Key     string         `json:"key"`
	Label   string         `json:"label"`
	Short   string         `json:"short_label,omitempty"`
	Rank    int            `json:"rank"`
	Active  bool           `json:"active"`
	Meaning map[string]any `json:"meaning,omitempty"`
}

// Flag reports whether the option's meaning has the flag set to true.
func (o Option) Flag(name string) bool {
	b, _ := o.Meaning[name].(bool)
	return b
}

// Str returns a text value from the option's meaning, or "".
func (o Option) Str(name string) string {
	s, _ := o.Meaning[name].(string)
	return s
}

// ShortLabel returns the short label, or the label when there is none.
func (o Option) ShortLabel() string {
	if o.Short != "" {
		return o.Short
	}
	return o.Label
}

// Vocab is a list of choices.
type Vocab struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	System  bool     `json:"system"`
	Options []Option `json:"options"`
}

// Field describes one piece of data about a person.
type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"`
	Layer       string `json:"layer"`
	VocabKey    string `json:"vocab_key,omitempty"`
	OnMerge     string `json:"on_merge"`
	AgentAccess string `json:"agent_access"`
	Searchable  bool   `json:"searchable"`
	System      bool   `json:"system"`
	Rank        int    `json:"rank"`
	Active      bool   `json:"active"`
	// OnCard and Exported are switches for the fields the owner adds: shown on the card, and given a
	// column in the Excel file. The built-in fields have fixed places in both.
	OnCard   bool `json:"on_card"`
	Exported bool `json:"exported"`
}

// IsList reports whether the field holds a list of values.
func (f Field) IsList() bool {
	switch f.Type {
	case TypeList, TypeEmails, TypeLinks, TypeMultiChoice:
		return true
	}
	return false
}

// View is a saved filter.
type View struct {
	Key    string          `json:"key"`
	Label  string          `json:"label"`
	Filter json.RawMessage `json:"filter"`
	Sort   string          `json:"sort,omitempty"`
	Rank   int             `json:"rank"`
	System bool            `json:"system"`
	Active bool            `json:"active"` // shown in the filter menu
}

// Meta is all of the metadata, loaded.
type Meta struct {
	Vocabs   map[string]*Vocab `json:"vocabs"`
	Fields   []Field           `json:"fields"`
	Views    []View            `json:"views"`
	Settings map[string]string `json:"settings"`
}

// Vocab returns a list by key, or an empty one.
func (m *Meta) Vocab(key string) *Vocab {
	if v := m.Vocabs[key]; v != nil {
		return v
	}
	return &Vocab{Key: key}
}

// Option finds a choice by key.
func (m *Meta) Option(vocab, key string) (Option, bool) {
	for _, o := range m.Vocab(vocab).Options {
		if o.Key == key {
			return o, true
		}
	}
	return Option{}, false
}

// OptionByLabel finds a choice by its label, ignoring case and outer spaces. It also accepts the key.
func (m *Meta) OptionByLabel(vocab, label string) (Option, bool) {
	want := strings.ToLower(strings.TrimSpace(label))
	for _, o := range m.Vocab(vocab).Options {
		if strings.ToLower(o.Label) == want || o.Key == want {
			return o, true
		}
	}
	return Option{}, false
}

// Default returns the key of the list's default choice, or "".
func (m *Meta) Default(vocab string) string {
	for _, o := range m.Vocab(vocab).Options {
		if o.Flag(FlagDefault) {
			return o.Key
		}
	}
	return ""
}

// HasFlag reports whether the choice with this key has the flag.
func (m *Meta) HasFlag(vocab, key, flag string) bool {
	o, ok := m.Option(vocab, key)
	return ok && o.Flag(flag)
}

// Rank returns the rank of a choice, and false when the key is unknown.
func (m *Meta) Rank(vocab, key string) (int, bool) {
	o, ok := m.Option(vocab, key)
	return o.Rank, ok
}

// Label returns a choice's label, or the key itself when the choice is unknown.
func (m *Meta) Label(vocab, key string) string {
	if o, ok := m.Option(vocab, key); ok {
		return o.Label
	}
	return key
}

// Field finds a field by key.
func (m *Meta) Field(key string) (Field, bool) {
	for _, f := range m.Fields {
		if f.Key == key {
			return f, true
		}
	}
	return Field{}, false
}

// Setting returns a setting, or "".
func (m *Meta) Setting(key string) string { return m.Settings[key] }

// DefaultColdDays is how long with nothing logged counts as "going cold" until the owner says
// otherwise. MinColdDays and MaxColdDays are the limits the setting is kept within.
const (
	DefaultColdDays = 90
	MinColdDays     = 7
	MaxColdDays     = 3650
)

// DefaultMeaningURL is where Ollama listens on this computer.
const DefaultMeaningURL = "http://127.0.0.1:11434/v1"

// ColdDays is how many days with nothing logged before a warm person counts as going cold.
func (m *Meta) ColdDays() int {
	n, err := strconv.Atoi(strings.TrimSpace(m.Settings[SettingColdDays]))
	if err != nil || n < MinColdDays || n > MaxColdDays {
		return DefaultColdDays
	}
	return n
}

// Slug turns a label into a key: lower case, letters and digits, words joined by underscores.
func Slug(label string) string {
	var b strings.Builder
	gap := false
	for _, r := range strings.ToLower(strings.TrimSpace(label)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}
			gap = false
			b.WriteRune(r)
		} else {
			gap = true
		}
	}
	return b.String()
}

// Querier is the part of *sql.DB and *sql.Tx that Load needs.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Load reads all of the metadata.
func Load(ctx context.Context, q Querier) (*Meta, error) {
	m := &Meta{Vocabs: map[string]*Vocab{}, Settings: map[string]string{}}

	rows, err := q.QueryContext(ctx, `SELECT key, label, system FROM vocab`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		v := &Vocab{}
		if err := rows.Scan(&v.Key, &v.Label, &v.System); err != nil {
			_ = rows.Close()
			return nil, err
		}
		m.Vocabs[v.Key] = v
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `SELECT vocab_key, key, label, short_label, rank, active, meaning FROM vocab_option ORDER BY vocab_key, rank, key`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var vk, meaning string
		var o Option
		if err := rows.Scan(&vk, &o.Key, &o.Label, &o.Short, &o.Rank, &o.Active, &meaning); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(meaning), &o.Meaning); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("the meaning of choice %s/%s is not valid JSON: %w", vk, o.Key, err)
		}
		if v := m.Vocabs[vk]; v != nil {
			v.Options = append(v.Options, o)
		}
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `SELECT key, label, type, layer, coalesce(vocab_key, ''), on_merge, agent_access, searchable, system, rank, active, on_card, exported FROM field_def ORDER BY rank, key`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var f Field
		if err := rows.Scan(&f.Key, &f.Label, &f.Type, &f.Layer, &f.VocabKey, &f.OnMerge, &f.AgentAccess, &f.Searchable, &f.System, &f.Rank, &f.Active, &f.OnCard, &f.Exported); err != nil {
			_ = rows.Close()
			return nil, err
		}
		m.Fields = append(m.Fields, f)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `SELECT key, label, filter, sort, rank, system, active FROM view_def ORDER BY rank, key`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var v View
		var filter string
		if err := rows.Scan(&v.Key, &v.Label, &filter, &v.Sort, &v.Rank, &v.System, &v.Active); err != nil {
			_ = rows.Close()
			return nil, err
		}
		v.Filter = json.RawMessage(filter)
		m.Views = append(m.Views, v)
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}

	rows, err = q.QueryContext(ctx, `SELECT key, value FROM setting`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			_ = rows.Close()
			return nil, err
		}
		m.Settings[k] = v
	}
	if err := closeRows(rows); err != nil {
		return nil, err
	}
	return m, m.Validate()
}

func closeRows(rows *sql.Rows) error {
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	return rows.Close()
}

// Seed writes the starter set into an empty database. `rolly init` calls it once.
func Seed(ctx context.Context, tx *sql.Tx) error {
	s := Starter()
	if err := s.Validate(); err != nil {
		return fmt.Errorf("the starter set is not valid: %w", err)
	}
	return s.Save(ctx, tx)
}

// Save writes the whole of the metadata, replacing what the database held. The admin rules change
// the Meta in memory, check it with Validate, and then call this, so the database never holds a set
// that does not hang together. The metadata is a hundred rows or so; writing all of it is cheap.
func (m *Meta) Save(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"field_def", "view_def", "vocab_option", "vocab", "setting"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table); err != nil { //nolint:gosec // G202: the table names are the five written just above
			return err
		}
	}
	keys := make([]string, 0, len(m.Vocabs))
	for k := range m.Vocabs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := m.Vocabs[k]
		if _, err := tx.ExecContext(ctx, `INSERT INTO vocab (key, label, system) VALUES (?, ?, ?)`, v.Key, v.Label, v.System); err != nil {
			return err
		}
		for _, o := range v.Options {
			if err := insertOption(ctx, tx, v.Key, o); err != nil {
				return err
			}
		}
	}
	for _, f := range m.Fields {
		var vocab any
		if f.VocabKey != "" {
			vocab = f.VocabKey
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO field_def (key, label, type, layer, vocab_key, on_merge, agent_access, searchable, system, rank, active, on_card, exported) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			f.Key, f.Label, f.Type, f.Layer, vocab, f.OnMerge, f.AgentAccess, f.Searchable, f.System, f.Rank, f.Active, f.OnCard, f.Exported); err != nil {
			return err
		}
	}
	for _, v := range m.Views {
		if _, err := tx.ExecContext(ctx, `INSERT INTO view_def (key, label, filter, sort, rank, system, active) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			v.Key, v.Label, string(v.Filter), v.Sort, v.Rank, v.System, v.Active); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(m.Settings))
	for k := range m.Settings {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?)`, k, m.Settings[k]); err != nil {
			return err
		}
	}
	return nil
}

func insertOption(ctx context.Context, tx *sql.Tx, vocab string, o Option) error {
	meaning := o.Meaning
	if meaning == nil {
		meaning = map[string]any{}
	}
	raw, err := json.Marshal(meaning)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO vocab_option (vocab_key, key, label, short_label, rank, active, meaning) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		vocab, o.Key, o.Label, o.Short, o.Rank, o.Active, string(raw))
	return err
}

// EnsureOption returns the key of the choice with this label, adding the choice to the list if it is
// not there yet. Importers use it: a label the list has never seen becomes a new choice, and the
// importer reports it, instead of the import failing or the value being dropped. The Meta is updated
// in step with the database.
func (m *Meta) EnsureOption(ctx context.Context, tx *sql.Tx, vocab, label string, meaning map[string]any) (key string, added bool, err error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "", false, fmt.Errorf("a choice in the %s list needs a label", vocab)
	}
	if o, ok := m.OptionByLabel(vocab, label); ok {
		return o.Key, false, nil
	}
	v := m.Vocabs[vocab]
	if v == nil {
		return "", false, fmt.Errorf("there is no list called %q", vocab)
	}
	base := Slug(label)
	if base == "" {
		base = "choice"
	}
	key = base
	for n := 2; ; n++ {
		if _, taken := m.Option(vocab, key); !taken {
			break
		}
		key = fmt.Sprintf("%s_%d", base, n)
	}
	rank := 0
	for _, o := range v.Options {
		if o.Rank >= rank {
			rank = o.Rank + 1
		}
	}
	o := Option{Key: key, Label: label, Rank: rank, Active: true, Meaning: meaning}
	if err := insertOption(ctx, tx, vocab, o); err != nil {
		return "", false, err
	}
	v.Options = append(v.Options, o)
	return key, true, nil
}

// SetOptionMeaning replaces a choice's short label and meaning flags.
func (m *Meta) SetOptionMeaning(ctx context.Context, tx *sql.Tx, vocab, key, short string, meaning map[string]any) error {
	v := m.Vocabs[vocab]
	if v == nil {
		return fmt.Errorf("there is no list called %q", vocab)
	}
	for i := range v.Options {
		if v.Options[i].Key != key {
			continue
		}
		if meaning == nil {
			meaning = map[string]any{}
		}
		raw, err := json.Marshal(meaning)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE vocab_option SET short_label = ?, meaning = ? WHERE vocab_key = ? AND key = ?`, short, string(raw), vocab, key); err != nil {
			return err
		}
		v.Options[i].Short, v.Options[i].Meaning = short, meaning
		return nil
	}
	return fmt.Errorf("the %s list has no choice %q", vocab, key)
}

// MoveOption moves one choice to a new place in its list (1 is the top). The other choices keep their
// order. The list's rank numbers stay the same set, handed out afresh in the new order, so a list
// whose ranks carry meaning keeps the same scale.
func (m *Meta) MoveOption(ctx context.Context, tx *sql.Tx, vocab, key string, position int) error {
	v := m.Vocabs[vocab]
	if v == nil {
		return fmt.Errorf("there is no list called %q", vocab)
	}
	at := -1
	for i, o := range v.Options {
		if o.Key == key {
			at = i
		}
	}
	if at < 0 {
		return fmt.Errorf("the %s list has no choice %q", vocab, key)
	}
	if position < 1 || position > len(v.Options) {
		return fmt.Errorf("the place must be between 1 and %d, the number of choices in the list", len(v.Options))
	}
	ranks := make([]int, len(v.Options))
	for i, o := range v.Options {
		ranks[i] = o.Rank
	}
	sort.Ints(ranks)
	moved := v.Options[at]
	rest := append(append([]Option{}, v.Options[:at]...), v.Options[at+1:]...)
	next := append(append(append([]Option{}, rest[:position-1]...), moved), rest[position-1:]...)
	for i := range next {
		next[i].Rank = ranks[i]
		if _, err := tx.ExecContext(ctx, `UPDATE vocab_option SET rank = ? WHERE vocab_key = ? AND key = ?`, next[i].Rank, vocab, next[i].Key); err != nil {
			return err
		}
	}
	v.Options = next
	return nil
}

// SetSetting stores one setting.
func (m *Meta) SetSetting(ctx context.Context, tx *sql.Tx, key, value string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO setting (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
		return err
	}
	m.Settings[key] = value
	return nil
}

// Validate checks that the metadata hangs together: every field points at a list that exists, every
// list that needs a default has exactly one, and every view's filter can be understood.
func (m *Meta) Validate() error {
	for _, key := range []string{VocabCloseness, VocabStatus, VocabChannel, VocabType, VocabSource, VocabEvidence} {
		if m.Vocabs[key] == nil {
			return fmt.Errorf("the %s list is missing", key)
		}
	}
	for _, key := range []string{VocabCloseness, VocabStatus, VocabEvidence, VocabType} {
		n := 0
		for _, o := range m.Vocabs[key].Options {
			if o.Flag(FlagDefault) {
				n++
			}
		}
		if n != 1 {
			return fmt.Errorf("the %s list needs exactly one default choice, it has %d", key, n)
		}
	}
	for _, o := range m.Vocabs[VocabType].Options {
		if ch := o.Str(KeyChannel); ch != "" {
			if _, ok := m.Option(VocabChannel, ch); !ok {
				return fmt.Errorf("interaction type %q implies the channel %q, which is not in the channel list", o.Key, ch)
			}
		}
	}
	seen := map[string]bool{}
	for _, f := range m.Fields {
		if seen[f.Key] {
			return fmt.Errorf("the field %q is defined twice", f.Key)
		}
		seen[f.Key] = true
		needsVocab := f.Type == TypeChoice || f.Type == TypeMultiChoice
		if needsVocab && m.Vocabs[f.VocabKey] == nil {
			return fmt.Errorf("the field %q needs a list, and %q is not one", f.Key, f.VocabKey)
		}
		if !needsVocab && f.VocabKey != "" {
			return fmt.Errorf("the field %q has a list but is not a choice", f.Key)
		}
		if f.OnMerge == MergeMinRank && f.Type != TypeChoice {
			return fmt.Errorf("the field %q merges by rank but is not a choice", f.Key)
		}
		if f.OnMerge == MergeUnion && !f.IsList() {
			return fmt.Errorf("the field %q merges as a list but is not a list", f.Key)
		}
	}
	for _, key := range SystemFieldKeys {
		if !seen[key] {
			return fmt.Errorf("the built-in field %q is missing", key)
		}
	}
	views := map[string]bool{}
	for _, v := range m.Views {
		if views[v.Key] {
			return fmt.Errorf("the view %q is defined twice", v.Key)
		}
		views[v.Key] = true
		if err := m.ValidateFilter(v.Filter); err != nil {
			return fmt.Errorf("view %q: %w", v.Key, err)
		}
	}
	return nil
}
