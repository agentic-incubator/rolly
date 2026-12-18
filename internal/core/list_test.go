package core

import (
	"errors"
	"strings"
	"testing"

	"github.com/pacphi/rolly/internal/meta"
)

func listNames(t *testing.T, s *Service, q ListQuery) []string {
	t.Helper()
	res, err := s.List(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		names = append(names, r.Name)
	}
	return names
}

func TestListLeavesOutHiddenMergedAndStaffUnlessAsked(t *testing.T) {
	s, _ := imported(t)
	same(t, "everyone", listNames(t, s, ListQuery{}), []string{"Ada Example", "Eve Handmade", "Dee Onlylinked", "Bo Sample"})
	// The staff record is hidden as well, so it shows only in the hidden view, with staff switched on.
	same(t, "hidden, staff left out", listNames(t, s, ListQuery{View: "hidden"}), []string{})
	same(t, "hidden, with staff", listNames(t, s, ListQuery{View: "hidden", IncludeStaff: true}), []string{"Cy Staff"})
	// A merged-away record is found by its name, as the record it was folded into.
	same(t, "search by a merged name", listNames(t, s, ListQuery{Search: "ada b."}), []string{"Ada Example"})
	same(t, "every word must match", listNames(t, s, ListQuery{Search: "ada nobody"}), []string{})
	same(t, "edited or added", listNames(t, s, ListQuery{View: "edited"}), []string{"Eve Handmade", "Bo Sample"})
	if _, err := s.List(t.Context(), ListQuery{View: "no_such_view"}); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrInvalid) {
		t.Errorf("an unknown view: %v", err)
	}
	if _, err := s.List(t.Context(), ListQuery{Sort: "shoe_size"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("an unknown sort order: %v", err)
	}
}

func TestListSortsBlanksLastWhicheverWayItRuns(t *testing.T) {
	s, _ := imported(t)
	// Only Ada and Dee and Bo have a company.
	up := listNames(t, s, ListQuery{Sort: SortCompany})
	down := listNames(t, s, ListQuery{Sort: SortCompany, Reverse: true})
	same(t, "company, A to Z", up, []string{"Ada Example", "Bo Sample", "Dee Onlylinked", "Eve Handmade"})
	same(t, "company, Z to A", down, []string{"Dee Onlylinked", "Bo Sample", "Ada Example", "Eve Handmade"})
	// Closeness runs closest first unless reversed; someone with no rating is last either way.
	closest := listNames(t, s, ListQuery{Sort: SortCloseness})
	if closest[0] != "Eve Handmade" || closest[1] != "Ada Example" {
		t.Errorf("closest first: %v", closest)
	}
	// Paging walks the same order.
	var paged []string
	for off := 0; off < 4; off += 2 {
		paged = append(paged, listNames(t, s, ListQuery{Sort: SortCompany, Offset: off, Limit: 2})...)
	}
	same(t, "two pages", paged, up)
}

func TestListCountersAndRows(t *testing.T) {
	s, ctx := imported(t)
	res, err := s.List(ctx, ListQuery{Search: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	// Staff and merged-away records are not people for the counters.
	if res.Total != 1 || res.Stats.Selected != 1 || res.Stats.People != 4 {
		t.Fatalf("counters: total %d, %+v", res.Total, res.Stats)
	}
	row := res.Rows[0]
	if row.Dot != DotMarked || row.Detail != "Last: 2026-03-01 Call · Caught up" || row.Initials != "AE" {
		t.Errorf("row: %+v", row)
	}
	var kinds []string
	for _, tag := range row.Tags {
		kinds = append(kinds, tag.Kind+":"+tag.Label)
	}
	same(t, "tags", kinds, []string{"source:LinkedIn", "closeness:Close", "channel:Email", "channel:Call", "channel:In person"})
	if i, hue := Badge("c1", "Dr. Bo Sample, PhD"); i != "BS" || hue < 0 || hue > 359 {
		t.Errorf("badge: %q %d", i, hue)
	}
}

func TestRevisionMovesWhenSomethingChanges(t *testing.T) {
	s, ctx := imported(t)
	before, err := s.Revision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := s.Revision(ctx); again != before {
		t.Errorf("the revision moved with no change: %d then %d", before, again)
	}
	if _, err := s.SetMine(ctx, Owner, "c1", meta.FieldNote, "a new note"); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.Revision(ctx); after == before {
		t.Error("the revision did not move after a change")
	}
	// And the list shows the change at once: nothing stale is served.
	if c, _ := s.Card(ctx, "c1"); c.Contact.Str(meta.FieldNote) != "a new note" {
		t.Errorf("the card still shows the old note: %q", c.Contact.Str(meta.FieldNote))
	}
}

func TestInviteDraft(t *testing.T) {
	s, ctx := imported(t)
	for k, v := range map[string]string{meta.SettingOwnerName: "Robin", meta.SettingNewsletterName: "Example Letter"} {
		if err := s.SetSetting(ctx, Owner, k, v); err != nil {
			t.Fatal(err)
		}
	}
	card, err := s.Card(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	want := "Hi Ada, it's Robin from Course One Spring. [One personal line, e.g. about: Caught up]\n\n" +
		"I'm starting a short letter called Example Letter.\n\nWant in? [your sign-up link]\n\nNo worries at all if not.\nRobin"
	if !card.Invite.Ready || card.Invite.Text != want {
		t.Errorf("invite: ready %v\n got %q\nwant %q", card.Invite.Ready, card.Invite.Text, want)
	}
	if len(card.History) != 2 || card.History[0].ID != "l1" || card.SavedAt == 0 {
		t.Errorf("card: %d entries, saved at %d", len(card.History), card.SavedAt)
	}
	// With a sign-up link set, the link is used.
	if err := s.SetSetting(ctx, Owner, meta.SettingSignupURL, "https://example.com/letter"); err != nil {
		t.Fatal(err)
	}
	if card, _ = s.Card(ctx, "c1"); !strings.Contains(card.Invite.Text, "Want in? https://example.com/letter\n") {
		t.Errorf("the sign-up link is not in the draft: %q", card.Invite.Text)
	}
	// "I sent it" logs it and the draft goes away; opting in shows as subscribed.
	if _, err := s.MarkInviteSent(ctx, Owner, "c1"); err != nil {
		t.Fatal(err)
	}
	if card, _ = s.Card(ctx, "c1"); card.Invite.Ready || card.Invite.Text != "" || card.Invite.Subscribed {
		t.Errorf("after sending: %+v", card.Invite)
	}
	if _, err := s.SetMine(ctx, Owner, "c1", meta.FieldStatus, "opted_in"); err != nil {
		t.Fatal(err)
	}
	if card, _ = s.Card(ctx, "c1"); !card.Invite.Subscribed || card.Invite.Newsletter != "Example Letter" {
		t.Errorf("after opting in: %+v", card.Invite)
	}
	// Someone with no rating and no history is not offered a draft.
	if dee, _ := s.Card(ctx, mustFind(t, s, "dee onlylinked")); dee.Invite.Ready {
		t.Error("a person with no rating and no history was offered an invite")
	}
	if _, err := s.Card(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a card for nobody: %v", err)
	}
}

func mustFind(t *testing.T, s *Service, words string) string {
	t.Helper()
	res, err := s.List(t.Context(), ListQuery{Search: words})
	if err != nil || len(res.Rows) != 1 {
		t.Fatalf("looking for %q: %v, %d rows", words, err, len(res.Rows))
	}
	return res.Rows[0].ID
}

func TestCutUTF16NeverSplitsACharacter(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{{"hello", 80, "hello"}, {"hello", 3, "hel"}, {"aé😀b", 3, "aé"}, {"aé😀b", 4, "aé😀"}, {"", 5, ""}} {
		if got := cutUTF16(c.in, c.n); got != c.want {
			t.Errorf("cutUTF16(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

func TestMergePreviewSuggestsTheFullerRecord(t *testing.T) {
	s, ctx := imported(t)
	eve, dee := "u1abc", mustFind(t, s, "dee onlylinked")
	// Eve: a rating (2), an email (2). Dee: a note (2), one source (1). Eve holds more.
	pre, err := s.MergePreview(ctx, dee, eve)
	if err != nil {
		t.Fatal(err)
	}
	if pre.Sides[0].Score != 3 || pre.Sides[1].Score != 4 || pre.Suggested != eve {
		t.Errorf("scores %d and %d, suggested %s", pre.Sides[0].Score, pre.Sides[1].Score, pre.Suggested)
	}
	// On a tie the first one picked is kept, as on the page.
	if _, err := s.SetMine(ctx, Owner, dee, meta.FieldChannels, []string{"email"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LogInteraction(ctx, Owner, dee, EntryInput{Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if pre, _ = s.MergePreview(ctx, dee, eve); pre.Suggested != dee {
		t.Errorf("with history on the first record, suggested %s (scores %d, %d)", pre.Suggested, pre.Sides[0].Score, pre.Sides[1].Score)
	}
	for _, pair := range [][2]string{{eve, eve}, {eve, "nobody"}, {eve, "c4"}} {
		if _, err := s.MergePreview(ctx, pair[0], pair[1]); err == nil {
			t.Errorf("a preview of %v was given", pair)
		}
	}
}

func TestExportLayout(t *testing.T) {
	s, ctx := imported(t)
	if err := s.SetSetting(ctx, Owner, meta.SettingTitle, "Example: Rolodex / 2026"); err != nil {
		t.Fatal(err)
	}
	book, err := s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if book.FileName != "Example-Rolodex-2026-"+s.today()+".xlsx" {
		t.Errorf("file name %q", book.FileName)
	}
	var names []string
	for _, sh := range book.Sheets {
		names = append(names, sh.Name)
	}
	same(t, "sheets", names, []string{"Contacts", "Interactions", "Sources", "About"})
	people := book.Sheets[0]
	if len(people.Rows[0]) != 25 || len(people.Widths) != 25 || !people.Filter {
		t.Fatalf("the Contacts sheet has %d columns, %d widths, filter %v", len(people.Rows[0]), len(people.Widths), people.Filter)
	}
	// Five people are held and one was merged away: four rows and the header... plus the hidden one.
	byID := map[string][]any{}
	for _, row := range people.Rows[1:] {
		if len(row) != 25 {
			t.Fatalf("a row has %d cells", len(row))
		}
		byID[row[0].(string)] = row
	}
	if _, there := byID["c4"]; there || len(byID) != 5 || book.Contacts != 5 {
		t.Errorf("rows for %d people (merged-away c4 there: %v), counted %d", len(byID), there, book.Contacts)
	}
	ada := byID["c1"]
	for col, want := range map[int]any{1: "Ada Example", 14: "Close", 15: "Replied", 16: "Email; Call; In person", 17: 2, 18: "2026-03-01", 22: "", 23: "", 24: "Ada B. Example"} {
		if ada[col] != want {
			t.Errorf("Ada, column %d (%v) = %#v, want %#v", col, people.Rows[0][col], ada[col], want)
		}
	}
	if byID["c3"][23] != "yes" || byID["c2"][22] != "yes" || byID["u1abc"][21] != "yes" {
		t.Errorf("flags: hidden %v, edited %v, has photo %v", byID["c3"][23], byID["c2"][22], byID["u1abc"][21])
	}
	if got := book.Sheets[1].Rows; len(got) != 3 || got[1][3] != "Call" || book.Interactions != 2 {
		t.Errorf("interactions: %v", got)
	}
	about := book.Sheets[3].Rows
	if about[0][0] != "Example: Rolodex / 2026 export" || about[2][1] != 5 || !strings.Contains(about[4][1].(string), "keep it private") {
		t.Errorf("about: %v", about)
	}
	// A very long cell is cut to fit a spreadsheet's limit.
	if _, err := s.SetMine(ctx, Owner, "c1", meta.FieldNote, strings.Repeat("long ", 9000)); err != nil {
		t.Fatal(err)
	}
	book, _ = s.Export(ctx)
	for _, row := range book.Sheets[0].Rows {
		if row[0] == "c1" && len(row[19].(string)) != maxCell {
			t.Errorf("the long note is %d characters in the sheet, want %d", len(row[19].(string)), maxCell)
		}
	}
}

func TestFileWord(t *testing.T) {
	for in, want := range map[string]string{"My Rolodex": "My-Rolodex", "  A/B: c  ": "A-B-c", "": "rolly", "***": "rolly", "Zoë's list": "Zoë-s-list"} {
		if got := fileWord(in); got != want {
			t.Errorf("fileWord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckLinkedIn(t *testing.T) {
	if err := CheckLinkedIn("First Name,Last Name,URL\nAda,Example,https://www.linkedin.com/in/ada-example\n"); err != nil {
		t.Errorf("a connections file was refused: %v", err)
	}
	for _, text := range []string{"name,thing\nx,y\n", "First Name,Last Name,URL\n", ""} {
		if err := CheckLinkedIn(text); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q was taken as a connections file: %v", text, err)
		}
	}
}
