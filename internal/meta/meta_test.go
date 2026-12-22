package meta

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/agentic-incubator/rolly/internal/store"
)

func seeded(t *testing.T) (*store.DB, *Meta) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Create(ctx, filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	m, err := Load(ctx, db.Reader())
	if err != nil {
		t.Fatal(err)
	}
	return db, m
}

func labels(v *Vocab) []string {
	var out []string
	for _, o := range v.Options {
		out = append(out, o.Label)
	}
	return out
}

// The starter set must match the lists the rolodex page had in its code, in the same order.
func TestStarterMatchesThePage(t *testing.T) {
	_, m := seeded(t)
	want := map[string][]string{
		VocabChannel:   {"WhatsApp", "Discord", "Teams", "Slack", "Email", "Call", "In person", "LinkedIn"},
		VocabStatus:    {"Not contacted", "Note sent", "Replied", "Invited to newsletter", "Opted in", "Declined", "Do not contact"},
		VocabType:      {"Call", "Video call", "Meetup", "In person", "Email", "Slack DM", "WhatsApp", "Discord", "Teams", "LinkedIn", "Text", "Event", "Intro", "Helped them", "They helped me", "Other"},
		VocabCloseness: {"Not rated", "Never met", "Acquaintance", "Warm", "Close", "Trusted"},
	}
	for vocab, w := range want {
		if got := labels(m.Vocab(vocab)); !reflect.DeepEqual(got, w) {
			t.Errorf("%s = %v\nwant %v", vocab, got, w)
		}
	}

	// The page's log-type-to-channel map.
	implied := map[string]string{"Call": "Call", "Video call": "Call", "In person": "In person", "Meetup": "In person", "Email": "Email",
		"Slack DM": "Slack", "WhatsApp": "WhatsApp", "Discord": "Discord", "Teams": "Teams", "LinkedIn": "LinkedIn"}
	for _, o := range m.Vocab(VocabType).Options {
		got := ""
		if ch := o.Str(KeyChannel); ch != "" {
			got = m.Label(VocabChannel, ch)
		}
		if got != implied[o.Label] {
			t.Errorf("type %q implies channel %q, want %q", o.Label, got, implied[o.Label])
		}
	}

	// "Warm or closer" on the page meant index 3 and up.
	for _, o := range m.Vocab(VocabCloseness).Options {
		if want := o.Rank >= 3; o.Flag(FlagWarm) != want {
			t.Errorf("closeness %q: counts as warm = %v, want %v", o.Label, o.Flag(FlagWarm), want)
		}
	}
	// The four statuses that block a newsletter invite.
	var blocked []string
	for _, o := range m.Vocab(VocabStatus).Options {
		if o.Flag(FlagBlocksInvite) {
			blocked = append(blocked, o.Label)
		}
	}
	if w := []string{"Invited to newsletter", "Opted in", "Declined", "Do not contact"}; !reflect.DeepEqual(blocked, w) {
		t.Errorf("statuses that block an invite = %v, want %v", blocked, w)
	}

	if got := m.Default(VocabStatus); got != "not_contacted" {
		t.Errorf("default status = %q", got)
	}
	if got := m.Default(VocabCloseness); got != "not_rated" {
		t.Errorf("default closeness = %q", got)
	}
	if len(m.Views) != 15 {
		t.Errorf("%d starter views, want the page's 14 and \"Enriched by Hunter\"", len(m.Views))
	}
	var searchable []string
	for _, f := range m.Fields {
		if f.Searchable {
			searchable = append(searchable, f.Key)
		}
	}
	if w := []string{FieldName, FieldEmails, FieldCompany, FieldRole, FieldLocation, FieldChatHandle}; !reflect.DeepEqual(searchable, w) {
		t.Errorf("searchable fields = %v, want %v", searchable, w)
	}
}

// No community of the owner's is typed into the code: the source list starts with LinkedIn alone.
func TestStarterHoldsNoImportedSources(t *testing.T) {
	_, m := seeded(t)
	if got := labels(m.Vocab(VocabSource)); !reflect.DeepEqual(got, []string{"LinkedIn connections"}) {
		t.Errorf("starter sources = %v", got)
	}
}

func TestEnsureOption(t *testing.T) {
	ctx := context.Background()
	db, m := seeded(t)
	var key string
	err := db.Write(ctx, func(tx *sql.Tx) error {
		k, added, err := m.EnsureOption(ctx, tx, VocabSource, "Garden Club", nil)
		if err != nil {
			return err
		}
		if !added || k != "garden_club" {
			t.Errorf("first call: key %q, added %v", k, added)
		}
		key = k
		// The same label again, in another case, is the same choice.
		k2, added2, err := m.EnsureOption(ctx, tx, VocabSource, "  garden club ", nil)
		if err != nil {
			return err
		}
		if added2 || k2 != k {
			t.Errorf("second call: key %q, added %v", k2, added2)
		}
		// A different label that makes the same key gets a key of its own.
		k3, _, err := m.EnsureOption(ctx, tx, VocabSource, "Garden-Club!", nil)
		if err != nil {
			return err
		}
		if k3 == k {
			t.Errorf("two labels share the key %q", k3)
		}
		if _, _, err := m.EnsureOption(ctx, tx, "no_such_list", "X", nil); err == nil {
			t.Error("EnsureOption accepted an unknown list")
		}
		return m.SetOptionMeaning(ctx, tx, VocabSource, k, "Garden", flags(FlagCore))
	})
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := Load(ctx, db.Reader())
	if err != nil {
		t.Fatal(err)
	}
	o, ok := fresh.Option(VocabSource, key)
	if !ok || o.Label != "Garden Club" || o.ShortLabel() != "Garden" || !o.Flag(FlagCore) {
		t.Errorf("after reload: %+v, found %v", o, ok)
	}
}

func TestValidate(t *testing.T) {
	if err := Starter().Validate(); err != nil {
		t.Fatalf("the starter set: %v", err)
	}
	broken := Starter()
	broken.Fields = append(broken.Fields, Field{Key: "mood", Type: TypeChoice, Layer: LayerMine, VocabKey: "no_such_list", OnMerge: MergeKeep, AgentAccess: AccessNone})
	if err := broken.Validate(); err == nil {
		t.Error("a choice field with no list passed")
	}
	twoDefaults := Starter()
	twoDefaults.Vocabs[VocabStatus].Options[1].Meaning = flags(FlagDefault)
	if err := twoDefaults.Validate(); err == nil {
		t.Error("two default statuses passed")
	}
	badChannel := Starter()
	badChannel.Vocabs[VocabType].Options[0].Meaning = viaChannel("carrier_pigeon")
	if err := badChannel.Validate(); err == nil {
		t.Error("an interaction type that implies an unknown channel passed")
	}
	for _, f := range []string{`{"test":"nope"}`, `{"test":"status_flag"}`, `not json`} {
		if err := Starter().ValidateFilter(json.RawMessage(f)); err == nil {
			t.Errorf("filter %s passed", f)
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{"Garden Club": "garden_club", "  In person ": "in_person", "Slack DM": "slack_dm", "Café & Co.": "café_co", "!!!": ""} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}
