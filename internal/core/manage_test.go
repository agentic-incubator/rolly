package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
)

func ptr[T any](v T) *T { return &v }

func mustErr(t *testing.T, what string, err error, want error, words string) {
	t.Helper()
	if err == nil {
		t.Errorf("%s: it was allowed", what)
		return
	}
	if want != nil && !errors.Is(err, want) {
		t.Errorf("%s: got %v, want %v", what, err, want)
	}
	if words != "" && !strings.Contains(err.Error(), words) {
		t.Errorf("%s: the message %q does not say %q", what, err, words)
	}
}

// The promise of build step 5: a field and a choice added by the owner show on the card, in the
// filters and in the Excel file, with no code written for them.
func TestANewFieldAndANewChoiceShowEverywhere(t *testing.T) {
	s, ctx := imported(t)

	tiers, err := s.AddList(ctx, Owner, "Tier")
	if err != nil {
		t.Fatal(err)
	}
	if tiers.Key != "x_tier" || tiers.System {
		t.Fatalf("the new list is %+v", tiers)
	}
	gold, err := s.AddOption(ctx, Owner, tiers.Key, OptionInput{Label: ptr("Gold")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddOption(ctx, Owner, tiers.Key, OptionInput{Label: ptr("Silver")}); err != nil {
		t.Fatal(err)
	}
	tier, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Tier"), Type: meta.TypeChoice, Layer: meta.LayerMine, List: tiers.Key})
	if err != nil {
		t.Fatal(err)
	}
	birthday, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Birthday"), Type: meta.TypeDate, Layer: meta.LayerRecord})
	if err != nil {
		t.Fatal(err)
	}
	nick, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Nickname"), Type: meta.TypeText, Layer: meta.LayerRecord, Searchable: ptr(true)})
	if err != nil {
		t.Fatal(err)
	}
	kids, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Children"), Type: meta.TypeNumber, Layer: meta.LayerMine})
	if err != nil {
		t.Fatal(err)
	}
	vip, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Sends a card"), Type: meta.TypeBool, Layer: meta.LayerMine})
	if err != nil {
		t.Fatal(err)
	}
	same(t, "keys", []string{tier.Key, birthday.Key, nick.Key, kids.Key, vip.Key}, []string{"x_tier", "x_birthday", "x_nickname", "x_children", "x_sends_a_card"})
	if tier.OnMerge != meta.MergeKeep || birthday.OnMerge != meta.MergeFill || tier.AgentAccess != meta.AccessRead {
		t.Errorf("defaults: tier %+v, birthday %+v", tier, birthday)
	}

	// Values go in the same two ways the built-in fields use.
	if _, err := s.SetMine(ctx, Owner, "c2", tier.Key, gold.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", kids.Key, float64(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c1", kids.Key, float64(3)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c1", vip.Key, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveEdit(ctx, Owner, "c2", EditPatch{Fields: map[string]any{birthday.Key: "1990-05-17", nick.Key: "Bobcat"}}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SetMine(ctx, Owner, "c2", tier.Key, "platinum")
	mustErr(t, "a choice that is not in the list", err, ErrInvalid, "")
	_, err = s.SaveEdit(ctx, Owner, "c2", EditPatch{Fields: map[string]any{birthday.Key: "17 May"}})
	mustErr(t, "a date that is not a date", err, ErrInvalid, "YYYY-MM-DD")

	// The card.
	card, err := s.Card(ctx, "c2")
	if err != nil {
		t.Fatal(err)
	}
	f := card.Contact.Fields
	if f[tier.Key] != "gold" || f[birthday.Key] != "1990-05-17" || f[nick.Key] != "Bobcat" {
		t.Errorf("the card's fields: %v", f)
	}
	if n, ok := number(f[kids.Key]); !ok || n != 0 {
		t.Errorf("a number field set to 0 should hold 0, got %v", f[kids.Key])
	}

	// The search box, because the nickname was made searchable.
	if got := mustFind(t, s, "bobcat"); got != "c2" {
		t.Errorf("search by nickname found %q", got)
	}

	// The filters: a view on each kind of comparison.
	view := func(label string, filter string) string {
		t.Helper()
		v, err := s.AddView(ctx, Owner, ViewInput{Label: ptr(label), Filter: json.RawMessage(filter)})
		if err != nil {
			t.Fatalf("view %q: %v", label, err)
		}
		return v.Key
	}
	for _, tc := range []struct {
		label, filter string
		want          []string
	}{
		{"Gold tier", `{"test":"field","field":"x_tier","op":"is","value":"gold"}`, []string{"Bo Sample"}},
		{"Has a tier", `{"test":"field","field":"x_tier","op":"set"}`, []string{"Bo Sample"}},
		{"Born before 2000", `{"test":"field","field":"x_birthday","op":"before","value":"2000-01-01"}`, []string{"Bo Sample"}},
		{"Born after 2000", `{"test":"field","field":"x_birthday","op":"after","value":"2000-01-01"}`, []string{}},
		{"Has children", `{"test":"field","field":"x_children","op":"at_least","value":"1"}`, []string{"Ada Example"}},
		{"Children counted", `{"test":"field","field":"x_children","op":"set"}`, []string{"Ada Example", "Bo Sample"}},
		{"No children", `{"test":"field","field":"x_children","op":"is","value":"0"}`, []string{"Bo Sample"}},
		{"Card list", `{"test":"field","field":"x_sends_a_card","op":"is","value":"true"}`, []string{"Ada Example"}},
		{"Nick has cat", `{"test":"field","field":"x_nickname","op":"contains","value":"CAT"}`, []string{"Bo Sample"}},
		{"Gold with a birthday", `{"test":"all_of","of":[{"test":"field","field":"x_tier","op":"is","value":"gold"},{"test":"field","field":"x_birthday","op":"set"}]}`, []string{"Bo Sample"}},
		{"Gold and known", `{"test":"all_of","of":[{"test":"field","field":"x_tier","op":"is","value":"gold"},{"test":"field","field":"x_sends_a_card","op":"is","value":"true"}]}`, []string{}},
	} {
		got := listNames(t, s, ListQuery{View: view(tc.label, tc.filter)})
		if len(got) != len(tc.want) {
			t.Errorf("view %q lists %v, want %v", tc.label, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("view %q lists %v, want %v", tc.label, got, tc.want)
			}
		}
	}
	// One condition is stored as itself.
	one, err := s.AddView(ctx, Owner, ViewInput{Label: ptr("Just one"), Filter: json.RawMessage(`{"test":"all_of","of":[{"test":"marked"}]}`)})
	if err != nil || string(one.Filter) != `{"test":"marked"}` {
		t.Errorf("a group of one should be stored plain: %s %v", one.Filter, err)
	}

	// The Excel file: the page's 25 columns and the phones first, then the owner's, in their order.
	book, err := s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	people := book.Sheets[0]
	head := people.Rows[0]
	if len(head) != 31 || len(people.Widths) != 31 {
		t.Fatalf("the Contacts sheet has %d columns and %d widths, want 31", len(head), len(people.Widths))
	}
	same(t, "new columns", head[26:], []any{"Tier", "Birthday", "Nickname", "Children", "Sends a card"})
	var bo, ada []any
	for _, row := range people.Rows[1:] {
		switch row[0] {
		case "c2":
			bo = row
		case "c1":
			ada = row
		}
	}
	same(t, "Bo's new cells", bo[26:], []any{"Gold", "1990-05-17", "Bobcat", 0, ""})
	same(t, "Ada's new cells", ada[26:], []any{"", "", "", 3, "yes"})

	// A field taken out of the Excel file, and one switched off, lose their columns and nothing else.
	if _, err := s.UpdateField(ctx, Owner, nick.Key, FieldInput{Exported: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateField(ctx, Owner, vip.Key, FieldInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	book, err = s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "columns after the switches", book.Sheets[0].Rows[0][26:], []any{"Tier", "Birthday", "Children"})
	if mustGet(t, s, ctx, "c1").Fields[vip.Key] != true {
		t.Error("switching a field off lost what it held")
	}
	_, err = s.SetMine(ctx, Owner, "c1", vip.Key, false)
	mustErr(t, "setting a field that is switched off", err, ErrInvalid, "")

	// A new choice in a built-in list is offered at once, and its flag is read by the built-in views.
	signal, err := s.AddOption(ctx, Owner, meta.VocabChannel, OptionInput{Label: ptr("Signal")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldChannels, []string{signal.Key}); err != nil {
		t.Fatal(err)
	}
	pal, err := s.AddOption(ctx, Owner, meta.VocabCloseness, OptionInput{Label: ptr("Old friend"), Flags: map[string]any{meta.FlagWarm: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldCloseness, pal.Key); err != nil {
		t.Fatal(err)
	}
	if warm := listNames(t, s, ListQuery{View: "warm"}); !contains(warm, "Bo Sample") {
		t.Errorf("warm or closer lists %v, want Bo among them: the new level counts as warm", warm)
	}
	card, err = s.Card(ctx, "c2")
	if err != nil {
		t.Fatal(err)
	}
	var tags []string
	for _, tag := range card.Row.Tags {
		tags = append(tags, tag.Label)
	}
	if !contains(tags, "Old friend") || !contains(tags, "Signal") {
		t.Errorf("the row's tags are %v, want the new closeness and the new channel among them", tags)
	}
}

func TestGuardRails(t *testing.T) {
	s, ctx := imported(t)
	list, err := s.AddList(ctx, Owner, "Tier")
	if err != nil {
		t.Fatal(err)
	}
	gold, _ := s.AddOption(ctx, Owner, list.Key, OptionInput{Label: ptr("Gold")})
	silver, _ := s.AddOption(ctx, Owner, list.Key, OptionInput{Label: ptr("Silver")})
	tier, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Tier"), Type: meta.TypeMultiChoice, Layer: meta.LayerMine, List: list.Key})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", tier.Key, []string{gold.Key}); err != nil {
		t.Fatal(err)
	}

	// A choice in use is switched off, not deleted.
	mustErr(t, "deleting a choice in use", s.DeleteOption(ctx, Owner, list.Key, gold.Key), ErrInvalid, "Switch it off")
	if _, err := s.UpdateOption(ctx, Owner, list.Key, gold.Key, OptionInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	// The person who has it keeps it, and can still change the rest of the field around it.
	if _, err := s.SetMine(ctx, Owner, "c2", tier.Key, []string{gold.Key, silver.Key}); err != nil {
		t.Errorf("a person lost the use of a field because one of their choices was switched off: %v", err)
	}
	same(t, "Bo's tiers", mustGet(t, s, ctx, "c2").List(tier.Key), []string{"gold", "silver"})
	// Nobody new can pick it.
	_, err = s.SetMine(ctx, Owner, "c1", tier.Key, []string{gold.Key})
	mustErr(t, "picking a choice that is switched off", err, ErrInvalid, "")
	// A choice nobody uses can go.
	bronze, _ := s.AddOption(ctx, Owner, list.Key, OptionInput{Label: ptr("Bronze")})
	if err := s.DeleteOption(ctx, Owner, list.Key, bronze.Key); err != nil {
		t.Errorf("deleting a choice nobody uses: %v", err)
	}

	// Names stay unique where a lookup goes by name.
	_, err = s.AddOption(ctx, Owner, list.Key, OptionInput{Label: ptr("  gold ")})
	mustErr(t, "two choices with one name", err, ErrInvalid, "already has")
	_, err = s.AddField(ctx, Owner, FieldInput{Label: ptr("tier"), Type: meta.TypeText, Layer: meta.LayerMine})
	mustErr(t, "two fields with one name", err, ErrInvalid, "already a field")
	_, err = s.AddList(ctx, Owner, "TIER")
	mustErr(t, "two lists with one name", err, ErrInvalid, "already a list")

	// A field that holds something, or that a view uses, is not deleted.
	mustErr(t, "deleting a field that holds values", s.DeleteField(ctx, Owner, tier.Key), ErrInvalid, "Switch the field off")
	spare, _ := s.AddField(ctx, Owner, FieldInput{Label: ptr("Spare"), Type: meta.TypeText, Layer: meta.LayerRecord})
	watch, err := s.AddView(ctx, Owner, ViewInput{Label: ptr("Has spare"), Filter: json.RawMessage(`{"test":"field","field":"x_spare","op":"set"}`)})
	if err != nil {
		t.Fatal(err)
	}
	mustErr(t, "deleting a field a view uses", s.DeleteField(ctx, Owner, spare.Key), ErrInvalid, "Has spare")
	mustErr(t, "deleting a list a field uses", s.DeleteList(ctx, Owner, list.Key), ErrInvalid, "Tier")
	if err := s.DeleteView(ctx, Owner, watch.Key); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteField(ctx, Owner, spare.Key); err != nil {
		t.Errorf("deleting an empty field no view uses: %v", err)
	}
	// A choice a view looks for is not deleted either.
	if _, err := s.AddView(ctx, Owner, ViewInput{Label: ptr("Silver"), Filter: json.RawMessage(`{"test":"field","field":"x_tier","op":"is","value":"silver"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", tier.Key, []string{gold.Key}); err != nil {
		t.Fatal(err)
	}
	mustErr(t, "deleting a choice a view looks for", s.DeleteOption(ctx, Owner, list.Key, silver.Key), ErrInvalid, "view")

	// rolly's own things can be renamed and nothing more.
	if _, err := s.UpdateField(ctx, Owner, meta.FieldChatHandle, FieldInput{Label: ptr("Discord handle"), AgentAccess: ptr(meta.AccessNone)}); err != nil {
		t.Errorf("renaming a built-in field: %v", err)
	}
	_, err = s.UpdateField(ctx, Owner, meta.FieldName, FieldInput{Active: ptr(false)})
	mustErr(t, "switching off a built-in field", err, ErrInvalid, "rolly's own")
	mustErr(t, "deleting a built-in field", s.DeleteField(ctx, Owner, meta.FieldName), ErrInvalid, "rolly's own")
	mustErr(t, "moving a built-in field", s.MoveField(ctx, Owner, meta.FieldName, 1), ErrInvalid, "")
	mustErr(t, "deleting a built-in list", s.DeleteList(ctx, Owner, meta.VocabChannel), ErrInvalid, "rolly's own")
	mustErr(t, "deleting a built-in view", s.DeleteView(ctx, Owner, "warm"), ErrInvalid, "Take it off the menu")
	_, err = s.UpdateView(ctx, Owner, "warm", ViewInput{Filter: json.RawMessage(`{"test":"all"}`)})
	mustErr(t, "changing a built-in view's test", err, ErrInvalid, "")
	if _, err := s.UpdateView(ctx, Owner, "warm", ViewInput{Label: ptr("Warm people"), Active: ptr(false)}); err != nil {
		t.Errorf("renaming and hiding a built-in view: %v", err)
	}
	_, err = s.AddOption(ctx, Owner, meta.VocabEvidence, OptionInput{Label: ptr("Rumour")})
	mustErr(t, "adding an evidence level", err, ErrInvalid, "")
	mustErr(t, "reordering the evidence levels", s.MoveOption(ctx, Owner, meta.VocabEvidence, "roster", 1), ErrInvalid, "fixed")
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabEvidence, "roster", OptionInput{Label: ptr("On a list only")}); err != nil {
		t.Errorf("renaming an evidence level: %v", err)
	}
	_, err = s.AddField(ctx, Owner, FieldInput{Label: ptr("Proof"), Type: meta.TypeChoice, Layer: meta.LayerMine, List: meta.VocabEvidence})
	mustErr(t, "a field that picks from the evidence levels", err, ErrInvalid, "")

	// Jobs only one choice can hold are moved, never dropped.
	_, err = s.UpdateOption(ctx, Owner, meta.VocabStatus, "not_contacted", OptionInput{Active: ptr(false)})
	mustErr(t, "switching off where everyone starts", err, ErrInvalid, "Move that")
	_, err = s.UpdateOption(ctx, Owner, meta.VocabStatus, "not_contacted", OptionInput{Flags: map[string]any{meta.FlagDefault: false}})
	mustErr(t, "leaving a list with nowhere to start", err, ErrInvalid, "one choice must be")
	mustErr(t, "deleting where everyone starts", s.DeleteOption(ctx, Owner, meta.VocabStatus, "not_contacted"), ErrInvalid, "")
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabStatus, "note_sent", OptionInput{Flags: map[string]any{meta.FlagDefault: true}}); err != nil {
		t.Fatal(err)
	}
	m, err := s.Meta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if m.Default(meta.VocabStatus) != "note_sent" || m.HasFlag(meta.VocabStatus, "not_contacted", meta.FlagDefault) {
		t.Error("the starting status did not move")
	}
	_, err = s.UpdateOption(ctx, Owner, meta.VocabStatus, "replied", OptionInput{Flags: map[string]any{"made_up": true}})
	mustErr(t, "a flag the list does not have", err, ErrInvalid, "")
	_, err = s.UpdateOption(ctx, Owner, meta.VocabType, "text", OptionInput{Flags: map[string]any{meta.KeyChannel: "carrier_pigeon"}})
	mustErr(t, "an interaction type pointing at a channel that is not there", err, ErrInvalid, "")
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabType, "text", OptionInput{Flags: map[string]any{meta.KeyChannel: "whatsapp"}}); err != nil {
		t.Errorf("pointing an interaction type at a channel: %v", err)
	}
	mustErr(t, "deleting a channel an interaction type switches on", s.DeleteOption(ctx, Owner, meta.VocabChannel, "teams"), ErrInvalid, "")

	// "Not rated" stays first.
	mustErr(t, "moving not-rated down", s.MoveOption(ctx, Owner, meta.VocabCloseness, "not_rated", 3), ErrInvalid, "stays first")
	mustErr(t, "moving a level above not-rated", s.MoveOption(ctx, Owner, meta.VocabCloseness, "warm", 1), ErrInvalid, "stays first")
	if err := s.MoveOption(ctx, Owner, meta.VocabCloseness, "warm", 2); err != nil {
		t.Errorf("moving a closeness level: %v", err)
	}

	// A view must be workable.
	for name, filter := range map[string]string{
		"a field that is not there":    `{"test":"field","field":"x_nope","op":"set"}`,
		"a comparison the kind lacks":  `{"test":"field","field":"x_tier","op":"contains","value":"g"}`,
		"a choice that is not there":   `{"test":"field","field":"x_tier","op":"is","value":"platinum"}`,
		"no value":                     `{"test":"field","field":"name","op":"contains"}`,
		"a test rolly does not know":   `{"test":"mind_reading"}`,
		"a group inside a group":       `{"test":"all_of","of":[{"test":"marked"},{"test":"all_of","of":[{"test":"marked"}]}]}`,
		"an empty group":               `{"test":"all_of","of":[]}`,
		"hidden joined with others":    `{"test":"all_of","of":[{"test":"hidden"},{"test":"marked"}]}`,
		"an argument rolly never read": `{"test":"marked","surprise":1}`,
	} {
		_, err := s.AddView(ctx, Owner, ViewInput{Label: ptr(name), Filter: json.RawMessage(filter)})
		mustErr(t, "a view with "+name, err, ErrInvalid, "")
	}

	// Settings are checked.
	mustErr(t, "a page size of 5", s.SetSettings(ctx, Owner, map[string]string{meta.SettingPageSize: "5"}), ErrInvalid, "")
	mustErr(t, "a link that is not a link", s.SetSettings(ctx, Owner, map[string]string{meta.SettingSignupURL: "javascript:alert(1)"}), ErrInvalid, "")
	mustErr(t, "an empty title", s.SetSettings(ctx, Owner, map[string]string{meta.SettingTitle: " "}), ErrInvalid, "")
	mustErr(t, "a setting that is not there", s.SetSettings(ctx, Owner, map[string]string{"nope": "x"}), ErrNotFound, "")
	// All or nothing: the good one in a bad batch is not stored.
	_ = s.SetSettings(ctx, Owner, map[string]string{meta.SettingOwnerName: "Robin", meta.SettingPageSize: "many"})
	if m, _ := s.Meta(ctx); m.Setting(meta.SettingOwnerName) != "" {
		t.Error("half of a refused batch of settings was stored")
	}
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingOwnerName: " Robin ", meta.SettingPageSize: "50"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Meta(ctx); m.Setting(meta.SettingOwnerName) != "Robin" || m.Setting(meta.SettingPageSize) != "50" {
		t.Errorf("settings: %v", m.Settings)
	}

	// After all of that the metadata still loads, and the cache is whole.
	if _, err := s.Meta(ctx); err != nil {
		t.Fatalf("the metadata no longer loads: %v", err)
	}
	if whole, err := s.CacheIsWhole(ctx); err != nil || !whole {
		t.Errorf("the cache is not whole: %v %v", whole, err)
	}
}

func TestAHistoryEntryKeepsAKindThatWasSwitchedOff(t *testing.T) {
	s, ctx := imported(t)
	it, _, err := s.LogInteraction(ctx, Owner, "c2", EntryInput{Text: "Met at the fair", Type: "event", Date: "2026-11-01"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateOption(ctx, Owner, meta.VocabType, "event", OptionInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateInteraction(ctx, Owner, "c2", it.ID, EntryInput{Text: "Met at the county fair", Type: "event", Date: "2026-11-01"}); err != nil {
		t.Errorf("an entry could not be corrected because its kind was switched off: %v", err)
	}
	_, _, err = s.LogInteraction(ctx, Owner, "c2", EntryInput{Text: "Another", Type: "event"})
	mustErr(t, "logging a kind that is switched off", err, ErrInvalid, "")
	mustErr(t, "deleting a kind that entries use", s.DeleteOption(ctx, Owner, meta.VocabType, "event"), ErrInvalid, "in use")
}

func TestMovingFieldsAndViews(t *testing.T) {
	s, ctx := newService(t)
	for _, label := range []string{"One", "Two", "Three"} {
		if _, err := s.AddField(ctx, Owner, FieldInput{Label: ptr(label), Type: meta.TypeText, Layer: meta.LayerMine}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MoveField(ctx, Owner, "x_three", 1); err != nil {
		t.Fatal(err)
	}
	m, _ := s.Meta(ctx)
	var custom []string
	for i, f := range m.Fields {
		if f.Rank != i+1 {
			t.Errorf("field %s has rank %d at place %d", f.Key, f.Rank, i+1)
		}
		if !f.System {
			custom = append(custom, f.Key)
		} else if len(custom) > 0 {
			t.Errorf("the built-in field %s comes after one of the owner's", f.Key)
		}
	}
	same(t, "the owner's fields", custom, []string{"x_three", "x_one", "x_two"})
	mustErr(t, "a place that is not there", s.MoveField(ctx, Owner, "x_one", 4), ErrInvalid, "")

	if err := s.MoveView(ctx, Owner, "hidden", 1); err != nil {
		t.Fatal(err)
	}
	m, _ = s.Meta(ctx)
	if m.Views[0].Key != "hidden" || m.Views[1].Key != "everyone" || m.Views[0].Rank != 1 || m.Views[len(m.Views)-1].Rank != len(m.Views) {
		t.Errorf("views after the move: %v", m.Views)
	}
}

func TestOnlyTheOwnerManagesTheSetUp(t *testing.T) {
	s, ctx := imported(t)
	agent := Agent("helper", "tok-1", false)
	token, _, err := s.CreateToken(ctx, Owner, "to revoke", ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	setup, _, err := s.ExportSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name, try := range map[string]func() error{
		"add a list":    func() error { _, err := s.AddList(ctx, agent, "Tier"); return err },
		"rename a list": func() error { return s.RenameList(ctx, agent, meta.VocabChannel, "Places") },
		"delete a list": func() error { return s.DeleteList(ctx, agent, meta.VocabChannel) },
		"add a choice": func() error {
			_, err := s.AddOption(ctx, agent, meta.VocabChannel, OptionInput{Label: ptr("Signal")})
			return err
		},
		"change a choice": func() error {
			_, err := s.UpdateOption(ctx, agent, meta.VocabChannel, "call", OptionInput{Label: ptr("Phone")})
			return err
		},
		"delete a choice": func() error { return s.DeleteOption(ctx, agent, meta.VocabChannel, "teams") },
		"move a choice":   func() error { return s.MoveOption(ctx, agent, meta.VocabChannel, "teams", 1) },
		"add a field": func() error {
			_, err := s.AddField(ctx, agent, FieldInput{Label: ptr("Secret"), Type: meta.TypeText, Layer: meta.LayerMine})
			return err
		},
		"change a field": func() error {
			_, err := s.UpdateField(ctx, agent, meta.FieldStaffGroup, FieldInput{AgentAccess: ptr(meta.AccessWrite)})
			return err
		},
		"move a field":   func() error { return s.MoveField(ctx, agent, meta.FieldName, 1) },
		"delete a field": func() error { return s.DeleteField(ctx, agent, meta.FieldNote) },
		"add a view": func() error {
			_, err := s.AddView(ctx, agent, ViewInput{Label: ptr("All"), Filter: json.RawMessage(`{"test":"all"}`)})
			return err
		},
		"change a view":   func() error { _, err := s.UpdateView(ctx, agent, "warm", ViewInput{Label: ptr("W")}); return err },
		"move a view":     func() error { return s.MoveView(ctx, agent, "warm", 1) },
		"delete a view":   func() error { return s.DeleteView(ctx, agent, "warm") },
		"change settings": func() error { return s.SetSettings(ctx, agent, map[string]string{meta.SettingTitle: "Mine now"}) },
		"read a set-up":   func() error { _, err := s.ImportSetup(ctx, agent, setup); return err },
		"make a token":    func() error { _, _, err := s.CreateToken(ctx, agent, "more", ScopeWrite); return err },
		"revoke a token":  func() error { return s.RevokeToken(ctx, agent, token.ID) },
	} {
		if err := try(); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("an agent tried to %s: got %v, want ErrNotAllowed", name, err)
		}
	}
	// Nothing an agent tried left a mark.
	after, _, err := s.ExportSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(setup) {
		t.Error("the set-up changed although every attempt was refused")
	}
	// What agents may do with a field is the owner's switch, and it holds.
	if _, err := s.UpdateField(ctx, Owner, meta.FieldNote, FieldInput{AgentAccess: ptr(meta.AccessRead)}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SetMine(ctx, agent, "c2", meta.FieldNote, "x")
	mustErr(t, "an agent writing a field switched to read-only", err, ErrNotAllowed, "")
}

func TestTokens(t *testing.T) {
	s, ctx := imported(t)
	reader, secret, err := s.CreateToken(ctx, Owner, " Desk helper ", ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	if reader.Name != "Desk helper" || reader.Scope != ScopeRead || !strings.HasPrefix(reader.ID, "tok") {
		t.Errorf("the token is %+v", reader)
	}
	if !strings.HasPrefix(secret, TokenPrefix) || len(secret) < 40 {
		t.Errorf("the secret is %d characters and should start with %q", len(secret), TokenPrefix)
	}
	writer, secret2, err := s.CreateToken(ctx, Owner, "Note taker", ScopeWrite)
	if err != nil {
		t.Fatal(err)
	}
	if secret2 == secret {
		t.Fatal("two tokens share a secret")
	}

	// The database holds a fingerprint, never the secret, and neither does the journal.
	var hash string
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT hash FROM token WHERE id = ?`, reader.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash == secret || strings.Contains(secret, hash) || len(hash) != 64 {
		t.Errorf("what is stored is not a fingerprint: %d characters", len(hash))
	}
	body := strings.TrimPrefix(secret, TokenPrefix)
	for _, q := range []string{`SELECT count(*) FROM token WHERE hash LIKE '%' || ? || '%' OR name LIKE '%' || ? || '%'`, `SELECT count(*) FROM change WHERE detail LIKE '%' || ? || '%' OR actor_name LIKE '%' || ? || '%'`} {
		var n int
		if err := s.db.Reader().QueryRowContext(ctx, q, body, body).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("the secret is in the database: %s", q)
		}
	}

	// A secret says who the agent is and what it may do.
	a, err := s.TokenActor(ctx, secret)
	if err != nil || a.Kind != KindAgent || a.Name != "Desk helper" || a.TokenID != reader.ID || !a.ReadOnly {
		t.Fatalf("the reading token gives %+v %v", a, err)
	}
	_, err = s.AppendNote(ctx, a, "c2", "x")
	mustErr(t, "a reading token writing", err, ErrNotAllowed, "only read")
	b, err := s.TokenActor(ctx, secret2)
	if err != nil || b.ReadOnly || b.TokenID != writer.ID {
		t.Fatalf("the writing token gives %+v %v", b, err)
	}
	if _, err := s.AppendNote(ctx, b, "c2", "Asked about pricing"); err != nil {
		t.Errorf("a writing token could not add a note: %v", err)
	}
	list, err := s.Tokens(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("tokens: %v %v", list, err)
	}
	for _, tok := range list {
		if tok.LastUsedAt == 0 {
			t.Errorf("token %s was used and has no last-used time", tok.Name)
		}
	}

	// Wrong secrets all get the same answer.
	var refusals []string
	for _, bad := range []string{"", "rolly_", secret + "x", strings.ToUpper(secret), "sk-" + body, TokenPrefix + strings.Repeat("a", 300)} {
		_, err := s.TokenActor(ctx, bad)
		if !errors.Is(err, ErrNotAllowed) {
			t.Errorf("the secret %q...: got %v", bad[:min(len(bad), 8)], err)
			continue
		}
		refusals = append(refusals, err.Error())
	}
	_, _, err = s.CreateToken(ctx, Owner, "desk HELPER", ScopeRead)
	mustErr(t, "two working tokens with one name", err, ErrInvalid, "already")
	_, _, err = s.CreateToken(ctx, Owner, "Odd", "everything")
	mustErr(t, "a scope rolly does not have", err, ErrInvalid, "")
	_, _, err = s.CreateToken(ctx, Owner, "  ", ScopeRead)
	mustErr(t, "a token with no name", err, ErrInvalid, "")

	// Revoking stops it at once, and says the same thing as a secret that never existed.
	if err := s.RevokeToken(ctx, Owner, reader.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeToken(ctx, Owner, reader.ID); err != nil {
		t.Errorf("revoking twice: %v", err)
	}
	_, err = s.TokenActor(ctx, secret)
	mustErr(t, "a revoked token", err, ErrNotAllowed, "")
	if err != nil {
		refusals = append(refusals, err.Error())
	}
	for _, r := range refusals {
		if r != refusals[0] {
			t.Errorf("refusals differ, which tells a caller something: %q and %q", r, refusals[0])
		}
	}
	mustErr(t, "revoking a token that is not there", s.RevokeToken(ctx, Owner, "tok-nope"), ErrNotFound, "")
	// The name is free again, the row stays for the journal, and the other token still works.
	if _, _, err := s.CreateToken(ctx, Owner, "Desk helper", ScopeRead); err != nil {
		t.Errorf("a revoked token's name could not be used again: %v", err)
	}
	if list, _ := s.Tokens(ctx); len(list) != 3 || list[len(list)-1].ID != reader.ID || list[len(list)-1].RevokedAt == 0 {
		t.Errorf("after revoking: %+v", list)
	}
	if _, err := s.TokenActor(ctx, secret2); err != nil {
		t.Errorf("revoking one token stopped another: %v", err)
	}
	changes, err := s.Changes(ctx, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	made, revoked := 0, 0
	for _, c := range changes {
		switch c.Action {
		case actTokenCreate:
			made++
		case actTokenRevoke:
			revoked++
		}
	}
	if made != 3 || revoked != 1 {
		t.Errorf("the journal has %d tokens made and %d revoked, want 3 and 1", made, revoked)
	}
	var change int64
	for _, c := range changes {
		if c.Action == actTokenRevoke {
			change = c.ID
		}
	}
	_, err = s.Undo(ctx, Owner, change)
	mustErr(t, "undoing a revoke", err, ErrInvalid, "")
}

func TestSetUpFile(t *testing.T) {
	from, ctx := newService(t)
	list, _ := from.AddList(ctx, Owner, "Tier")
	if _, err := from.AddOption(ctx, Owner, list.Key, OptionInput{Label: ptr("Gold")}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.AddField(ctx, Owner, FieldInput{Label: ptr("Tier"), Type: meta.TypeChoice, Layer: meta.LayerMine, List: list.Key}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.AddField(ctx, Owner, FieldInput{Label: ptr("Birthday"), Type: meta.TypeDate, Layer: meta.LayerRecord, Exported: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.AddView(ctx, Owner, ViewInput{Label: ptr("Gold tier"), Filter: json.RawMessage(`{"test":"field","field":"x_tier","op":"is","value":"gold"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.AddOption(ctx, Owner, meta.VocabChannel, OptionInput{Label: ptr("Signal")}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.AddOption(ctx, Owner, meta.VocabType, OptionInput{Label: ptr("Signal chat"), Flags: map[string]any{meta.KeyChannel: "signal"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.UpdateOption(ctx, Owner, meta.VocabStatus, "replied", OptionInput{Label: ptr("Wrote back"), Flags: map[string]any{meta.FlagDefault: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := from.UpdateView(ctx, Owner, "roster", ViewInput{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	if err := from.SetSettings(ctx, Owner, map[string]string{meta.SettingTitle: "Example rolodex", meta.SettingPageSize: "60"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := from.CreateToken(ctx, Owner, "Helper", ScopeRead); err != nil {
		t.Fatal(err)
	}
	data, name, err := from.ExportSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if name != "rolly-setup-"+from.today()+".json" {
		t.Errorf("the file is called %q", name)
	}
	if strings.Contains(string(data), "token") || strings.Contains(string(data), TokenPrefix) {
		t.Error("the set-up file mentions tokens")
	}

	// Into a rolodex that has people and things of its own.
	to, ctx := imported(t)
	own, err := to.AddField(ctx, Owner, FieldInput{Label: ptr("Mine alone"), Type: meta.TypeText, Layer: meta.LayerMine})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := to.AddOption(ctx, Owner, meta.VocabChannel, OptionInput{Label: ptr("Postcard")}); err != nil {
		t.Fatal(err)
	}
	before, _ := to.Meta(ctx)
	sum, err := to.ImportSetup(ctx, Owner, data)
	if err != nil {
		t.Fatal(err)
	}
	if sum.ListsAdded != 1 || sum.ChoicesAdded != 3 || sum.FieldsAdded != 2 || sum.ViewsAdded != 1 || sum.Settings != 2 || len(sum.Skipped) != 0 {
		t.Errorf("the summary is %+v", sum)
	}
	m, err := to.Meta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := m.Field("x_birthday"); !ok || f.Type != meta.TypeDate || f.Exported || f.System {
		t.Errorf("the birthday field arrived as %+v", f)
	}
	if o, ok := m.Option(meta.VocabType, "signal_chat"); !ok || o.Str(meta.KeyChannel) != "signal" {
		t.Errorf("the new interaction type arrived as %+v", o)
	}
	if m.Default(meta.VocabStatus) != "replied" || m.Label(meta.VocabStatus, "replied") != "Wrote back" {
		t.Error("the starting status and its new name did not arrive")
	}
	if m.Setting(meta.SettingTitle) != "Example rolodex" {
		t.Error("the title did not arrive")
	}
	for _, v := range m.Views {
		if v.Key == "roster" && v.Active {
			t.Error("a view taken off the menu arrived switched on")
		}
	}
	// Nothing that was here is gone: the file only adds and updates.
	if _, ok := m.Field(own.Key); !ok {
		t.Error("a field the file did not mention was removed")
	}
	if _, ok := m.Option(meta.VocabChannel, "postcard"); !ok {
		t.Error("a choice the file did not mention was removed")
	}
	if len(m.Vocab(meta.VocabSource).Options) != len(before.Vocab(meta.VocabSource).Options) {
		t.Error("the sources changed, and the file had none of them")
	}
	if whole, err := to.CacheIsWhole(ctx); err != nil || !whole {
		t.Errorf("the cache is not whole after a set-up file: %v %v", whole, err)
	}
	// The same file again changes nothing and writes nothing.
	last, _ := to.LastChangeID(ctx)
	again, err := to.ImportSetup(ctx, Owner, data)
	if err != nil {
		t.Fatal(err)
	}
	if again.ListsAdded+again.ChoicesAdded+again.FieldsAdded+again.ViewsAdded+again.Changed+again.Settings != 0 {
		t.Errorf("reading the same file twice changed something: %+v", again)
	}
	if now, _ := to.LastChangeID(ctx); now != last {
		t.Error("reading the same file twice wrote to the journal")
	}

	// A file that disagrees about what a field is changes nothing at all.
	var file SetupFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for i := range file.Meta.Fields {
		if file.Meta.Fields[i].Key == "x_birthday" {
			file.Meta.Fields[i].Type = meta.TypeText
		}
	}
	file.Meta.Settings[meta.SettingTitle] = "Should not arrive"
	clash, _ := json.Marshal(file)
	_, err = to.ImportSetup(ctx, Owner, clash)
	mustErr(t, "a file that changes a field's kind", err, ErrInvalid, "different kind")
	if m, _ := to.Meta(ctx); m.Setting(meta.SettingTitle) != "Example rolodex" {
		t.Error("part of a refused file was read")
	}
	// Things rolly cannot place are left out and named.
	file.Meta.Fields = append(file.Meta.Fields[:0:0], meta.Field{Key: "from_the_future", Label: "From the future", Type: meta.TypeText, Layer: meta.LayerMine, AgentAccess: meta.AccessRead, System: true})
	file.Meta.Settings = map[string]string{"theme": "dark"}
	file.Meta.Vocabs = map[string]*meta.Vocab{"moods": {Key: "moods", Label: "Moods"}}
	file.Meta.Views = nil
	odd, _ := json.Marshal(file)
	sum, err = to.ImportSetup(ctx, Owner, odd)
	if err != nil {
		t.Fatal(err)
	}
	if len(sum.Skipped) != 3 || sum.FieldsAdded+sum.ListsAdded+sum.Settings != 0 {
		t.Errorf("unknown built-ins should be skipped and named: %+v", sum)
	}
	for _, bad := range []string{`not json`, `{}`, `{"format":"rolly-setup","version":2,"meta":{}}`, `{"format":"something-else","version":1,"meta":{}}`} {
		_, err := to.ImportSetup(ctx, Owner, []byte(bad))
		mustErr(t, "the file "+bad, err, ErrInvalid, "")
	}
}

func TestUsageCountsHiddenAndMergedPeopleToo(t *testing.T) {
	s, ctx := imported(t)
	f, err := s.AddField(ctx, Owner, FieldInput{Label: ptr("Nickname"), Type: meta.TypeText, Layer: meta.LayerMine})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", f.Key, "Bo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldChannels, []string{"teams"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetHidden(ctx, Owner, "c2", true); err != nil {
		t.Fatal(err)
	}
	u, err := s.Usage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if u.Fields[f.Key] != 1 || u.Options[meta.VocabChannel]["teams"] != 1 {
		t.Errorf("a hidden person's values were not counted: %v %v", u.Fields[f.Key], u.Options[meta.VocabChannel])
	}
	if len(u.Options[meta.VocabSource]) == 0 || len(u.ListFields[meta.VocabChannel]) != 1 {
		t.Errorf("sources %v, fields on the channel list %v", u.Options[meta.VocabSource], u.ListFields[meta.VocabChannel])
	}
	mustErr(t, "deleting a choice only a hidden person has", s.DeleteOption(ctx, Owner, meta.VocabChannel, "teams"), ErrInvalid, "in use")
	mustErr(t, "deleting a field only a hidden person has", s.DeleteField(ctx, Owner, f.Key), ErrInvalid, "")
}

// The metadata is saved whole each time. Saving and loading must give back exactly what was saved.
func TestSavingTheMetadataLosesNothing(t *testing.T) {
	s, ctx := imported(t)
	before, err := s.Meta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Write(ctx, func(tx *sql.Tx) error { return before.Save(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	after, err := s.Meta(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !sameJSON(before, after) {
		t.Error("the metadata changed by being saved")
	}
}
