package core

import (
	"errors"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

func TestImportPageSummary(t *testing.T) {
	s, ctx := newService(t)
	sum, err := s.ImportPage(ctx, writeExport(t, fixtureFiles(t)), MarksFirst)
	if err != nil {
		t.Fatal(err)
	}
	sum.Source = ""
	same(t, "summary", sum, ImportSummary{Kind: "page",
		ContactsInFile: 4, ContactsAdded: 4,
		LinkedInInFile: 3, LinkedInAdded: 3, LinkedInTotal: 3, LinkedInMatched: 2, LinkedInAlone: 1,
		MarksInFile: 7, MarksImported: 6, MarksOrphaned: 1, OrphanIDs: []string{"gone9"},
		PeopleByOwner: 1, Interactions: 3, Merges: 1, OwnPhotos: 1,
		PhotosInFile: 3, PhotosStored: 2, PhotosSkipped: 1,
		ChoicesAdded: map[string][]string{
			meta.VocabSource: {"Course One", "Course Two", "Brand New Group"},
			meta.VocabStatus: {"Some New Status"},
		}})
	runs, err := s.LastImports(ctx, 5)
	if err != nil || len(runs) != 1 || runs[0].Kind != "page" {
		t.Fatalf("the import run was not recorded: %v %v", runs, err)
	}
	if whole, err := s.CacheIsWhole(ctx); err != nil || !whole {
		t.Fatalf("after an import every contact should have a cached picture: %v %v", whole, err)
	}
}

// The page works a person out in a fixed order: the page's record, then LinkedIn fills gaps, then the
// owner's edit, then the owner's marks, then the people merged into them.
func TestImportedPersonMatchesThePage(t *testing.T) {
	s, ctx := imported(t)
	ada := mustGet(t, s, ctx, "c1")
	same(t, "fields", ada.Fields, map[string]any{
		meta.FieldName:        "Ada Example",
		meta.FieldEmails:      []string{"ada@example.com", "ada.li@example.com", "ada.b@example.net"},
		meta.FieldOtherEmails: []string{"Ada.Alt@example.org"},
		meta.FieldCompany:     "Example Co",    // LinkedIn does not replace what the page had
		meta.FieldRole:        "Chief Example", // LinkedIn filled the gap before the merge could
		meta.FieldLocation:    "Springfield",
		meta.FieldChatHandle:  "ada#1",
		meta.FieldLinks:       []string{"https://www.linkedin.com/in/ada-example/", "https://example.com/ada"},
		meta.FieldEvidence:    []string{"Posted in the forum", "Replied to a post"},
		meta.FieldEvidenceLvl: "interaction_found", // the stronger of the two merged records
		meta.FieldOnLinkedIn:  true,
		meta.FieldLIConnected: "2025-03-04",
		meta.FieldStatus:      "replied",
		meta.FieldCloseness:   "close",
		meta.FieldChannels:    []string{"email", "call", "in_person"},
		meta.FieldNote:        "Likes tea\n\n[From Ada B. Example] Met at a meetup",
	})
	same(t, "memberships", ada.Memberships, []Membership{
		{Source: "course_one", Detail: "Spring", SeenIn: []string{"forum", "roster", "chat"}, Posts: 9, LastSeen: "2026-02-01"},
		{Source: "linkedin", Detail: "connected 2025-03-04", SeenIn: []string{"LinkedIn export"}},
		{Source: "course_two", Detail: "Winter", SeenIn: []string{"roster"}},
	})
	same(t, "aliases", ada.Aliases, []string{"Ada B. Example"})
	same(t, "merge receipts", ada.Merged, []MergeReceipt{{ID: "c4", Name: "Ada B. Example", At: 1771000000000, AddedLogIDs: []string{"l2"},
		NoteAdded: "\n\n[From Ada B. Example] Met at a meetup", ChannelsAdded: []string{"in_person"},
		CloseBefore: "warm", CloseAfter: "close", StatusBefore: "replied"}})
	if !ada.Marked || ada.Edited || ada.Interactions != 2 || ada.LastInteraction == nil || ada.LastInteraction.ID != "l1" {
		t.Errorf("marked %v, edited %v, %d interactions, last %+v", ada.Marked, ada.Edited, ada.Interactions, ada.LastInteraction)
	}
	if other := mustGet(t, s, ctx, "c4"); other.MergedInto != "c1" || other.Name() != "Ada B. Example" || other.Str(meta.FieldNote) != "Met at a meetup" {
		t.Errorf("the merged-away record should be kept as it was: %+v", other)
	}
}

func TestImportedEditAndHandAddedPerson(t *testing.T) {
	s, ctx := imported(t)
	bo := mustGet(t, s, ctx, "c2")
	same(t, "edited fields", bo.Fields, map[string]any{
		meta.FieldName: "Bo Sample", meta.FieldEmails: []string{"bo@example.com"}, meta.FieldCompany: "Sample Inc",
		meta.FieldLocation:   "Shelbyville", // not in the edit, so the imported value shows through
		meta.FieldMergeNotes: []string{"Bo S."}, meta.FieldEvidenceLvl: "roster",
		meta.FieldStatus: "not_contacted", meta.FieldCloseness: "not_rated",
	}) // the role was cleared by the edit
	same(t, "edited sources", bo.Memberships, []Membership{
		{Source: "course_one", Detail: "Fall", SeenIn: []string{"roster"}},
		{Source: "brand_new_group", Detail: "2026", SeenIn: []string{"added by you"}},
	})
	if !bo.Edited || bo.AddedByOwner || bo.Marked {
		t.Errorf("edited %v, added by owner %v, marked %v", bo.Edited, bo.AddedByOwner, bo.Marked)
	}

	eve := mustGet(t, s, ctx, "u1abc")
	if !eve.AddedByOwner || eve.Edited || eve.Name() != "Eve Handmade" || eve.Str(meta.FieldCloseness) != "trusted" {
		t.Errorf("the person added by hand came out wrong: %+v", eve)
	}
	same(t, "evidence of a hand-added person", eve.List(meta.FieldEvidence), []string{"Added by you"})
	if eve.Photo == nil || eve.Photo.Origin != photoMine {
		t.Errorf("the owner's own photo should win over an imported one: %+v", eve.Photo)
	}

	dee := mustGet(t, s, ctx, pagerules.ID(liDee))
	same(t, "a LinkedIn-only person", dee.Fields, map[string]any{
		meta.FieldName: "Dee Onlylinked", meta.FieldCompany: "Solo LLC", meta.FieldLinks: []string{"https://www.linkedin.com/in/dee-onlylinked/"},
		meta.FieldEvidence: []string{"On LinkedIn since 2024-11-02"}, meta.FieldEvidenceLvl: "roster",
		meta.FieldOnLinkedIn: true, meta.FieldLIConnected: "2024-11-02", meta.FieldLIHeadline: "Builder of things",
		meta.FieldNote: "From LinkedIn", meta.FieldStatus: "some_new_status", meta.FieldCloseness: "not_rated",
	})
	if dee.Photo == nil || dee.Photo.Origin != photoImport || dee.Photo.Mime != "image/jpeg" {
		t.Errorf("an imported photo should be found by LinkedIn profile name: %+v", dee.Photo)
	}

	cy := mustGet(t, s, ctx, "c3")
	if !cy.Staff || !cy.Hidden || !cy.Fields[meta.FieldOnLinkedIn].(bool) || cy.Str(meta.FieldLIConnected) != "" {
		t.Errorf("staff, hidden, matched to LinkedIn by email with no date: %+v", cy)
	}
}

// "Done means" for this build step: importing again must not lose what the owner did in rolly.
func TestReimportKeepsWhatTheOwnerDid(t *testing.T) {
	s, ctx := imported(t)
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldNote, "Prefers email"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveEdit(ctx, Owner, "c1", EditPatch{Fields: map[string]any{meta.FieldCompany: "Renamed Co"}}); err != nil {
		t.Fatal(err)
	}
	entry, _, err := s.LogInteraction(ctx, Owner, "c1", EntryInput{Type: "email", Text: "Sent the deck"})
	if err != nil {
		t.Fatal(err)
	}
	added, _, err := s.AddContact(ctx, Owner, "Fay Local")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// The page's data has moved on: Ada has a new town and a different note, and there is a new person.
	files := fixtureFiles(t)
	files[pagedata.ContactsFile] = strings.Replace(strings.Replace(fixtureContacts, "Springfield", "Capital City", 1),
		"\n]", `,{"id":"c5","n":"Gil Newcomer","e":["gil@example.com"],"w":3,"p":[["Course Two",null,["roster"],0,null]]}`+"\n]", 1)
	files[pagedata.MarksFile] = strings.Replace(fixtureMarks(t), "Likes tea", "Likes coffee", 1)
	sum, err := s.ImportPage(ctx, writeExport(t, files), MarksFirst)
	if err != nil {
		t.Fatal(err)
	}
	if sum.ContactsAdded != 1 || sum.ContactsUpdated != 4 || sum.MarksImported != 0 || sum.MarksKept != 6 || sum.LinkedInAdded != 0 || sum.Interactions != 0 {
		t.Errorf("second import: %+v", sum)
	}

	ada := mustGet(t, s, ctx, "c1")
	if ada.Str(meta.FieldLocation) != "Capital City" {
		t.Errorf("a field the owner did not edit should follow the import, got %q", ada.Str(meta.FieldLocation))
	}
	if ada.Str(meta.FieldCompany) != "Renamed Co" || !ada.Edited {
		t.Errorf("the owner's edit was lost: %q", ada.Str(meta.FieldCompany))
	}
	if !strings.HasPrefix(ada.Str(meta.FieldNote), "Likes tea") {
		t.Errorf("the owner's note in rolly should be kept over the file's: %q", ada.Str(meta.FieldNote))
	}
	if ada.Interactions != 3 || ada.LastInteraction.ID != entry.ID {
		t.Errorf("history: %d entries, last %+v", ada.Interactions, ada.LastInteraction)
	}
	if got := mustGet(t, s, ctx, "c2").Str(meta.FieldNote); got != "Prefers email" {
		t.Errorf("a note written in rolly was lost: %q", got)
	}
	if mustGet(t, s, ctx, added).Name() != "Fay Local" || mustGet(t, s, ctx, "c5").Name() != "Gil Newcomer" {
		t.Error("a person added in rolly, or the new person in the file, is missing")
	}
	after, err := s.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Contacts != before.Contacts+1 || after.Interactions != before.Interactions || after.Photos != before.Photos || after.LinkedInRows != before.LinkedInRows {
		t.Errorf("counts before %+v, after %+v", before, after)
	}
}

func TestReplaceTakesTheFilesMarks(t *testing.T) {
	s, ctx := imported(t)
	if _, err := s.SetMine(ctx, Owner, "c2", meta.FieldNote, "Written in rolly"); err != nil {
		t.Fatal(err)
	}
	sum, err := s.ImportPage(ctx, writeExport(t, fixtureFiles(t)), MarksReplace)
	if err != nil {
		t.Fatal(err)
	}
	if sum.MarksImported != 6 || sum.MarksKept != 0 {
		t.Errorf("replace: %+v", sum)
	}
	if got := mustGet(t, s, ctx, "c2").Str(meta.FieldNote); got != "" {
		t.Errorf("replace should drop the note written in rolly, got %q", got)
	}
	if ada := mustGet(t, s, ctx, "c1"); ada.Interactions != 2 || len(ada.Merged) != 1 {
		t.Errorf("replace should leave one copy of the file's marks: %d entries, %d merges", ada.Interactions, len(ada.Merged))
	}
	if _, err := s.ImportPage(ctx, writeExport(t, fixtureFiles(t)), "sometimes"); !errors.Is(err, ErrInvalid) {
		t.Errorf("an unknown way to handle marks should be refused, got %v", err)
	}
}

const connections = "Notes:\n\"When exporting your connection data, you may notice that some of the email addresses are missing.\"\n\n" +
	"First Name,Last Name,URL,Email Address,Company,Position,Connected On\n" +
	"Ada,Example,https://www.linkedin.com/in/ada-example,,LinkedIn Co,Chief Example,04 Mar 2025\n" +
	"Hal,\"Newlink, MBA\",https://www.linkedin.com/in/hal-newlink,hal@example.com,Hal Co,Owner,12 Jan 2026\n" +
	",,,,,,\n"

func TestImportLinkedInFile(t *testing.T) {
	s, ctx := imported(t)
	sum, err := s.ImportLinkedIn(ctx, "Connections.csv", connections)
	if err != nil {
		t.Fatal(err)
	}
	if sum.LinkedInInFile != 2 || sum.LinkedInAdded != 1 || sum.LinkedInUpdated != 1 || sum.LinkedInTotal != 4 || sum.LinkedInMatched != 2 || sum.LinkedInAlone != 2 {
		t.Errorf("summary: %+v", sum)
	}
	hal := mustGet(t, s, ctx, pagerules.ID(pagerules.Row{"u": "https://www.linkedin.com/in/hal-newlink/"}))
	if hal.Name() != "Hal Newlink" || hal.Str(meta.FieldCompany) != "Hal Co" || hal.Str(meta.FieldLIConnected) != "2026-01-12" {
		t.Errorf("the new connection came out wrong: %+v", hal.Fields)
	}
	// Importing the same file again changes nothing but the count of rows updated.
	again, err := s.ImportLinkedIn(ctx, "Connections.csv", connections)
	if err != nil || again.LinkedInAdded != 0 || again.LinkedInTotal != 4 {
		t.Errorf("second import: %+v %v", again, err)
	}
	for _, bad := range []string{"name,email\nAda,ada@example.com\n", "First Name,Last Name,URL\n"} {
		if _, err := s.ImportLinkedIn(ctx, "x.csv", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("a file that is not a connections file should be refused, got %v", err)
		}
	}
}

// A connection finds its person again when the contact list changes, unless the owner has written
// something on the connection's own record.
func TestLinkedInConnectionsFindTheirPerson(t *testing.T) {
	s, ctx := newService(t)
	if _, err := s.ImportLinkedIn(ctx, "Connections.csv", connections); err != nil {
		t.Fatal(err)
	}
	adaLI := pagerules.ID(pagerules.Row{"u": "https://www.linkedin.com/in/ada-example/"})
	halLI := pagerules.ID(pagerules.Row{"u": "https://www.linkedin.com/in/hal-newlink/"})
	if _, err := s.SetMine(ctx, Owner, halLI, meta.FieldNote, "Met at a fair"); err != nil {
		t.Fatal(err)
	}
	hal := `[{"id":"c9","n":"Hal Newlink","e":["hal@example.com"],"w":3,"p":[]},` + strings.TrimPrefix(fixtureContacts, "[")
	sum, err := s.ImportPage(ctx, writeExport(t, map[string]string{pagedata.ContactsFile: hal}), MarksFirst)
	if err != nil {
		t.Fatal(err)
	}
	if sum.LinkedInMatched != 1 || sum.LinkedInAlone != 1 || sum.LinkedInHeld != 1 {
		t.Errorf("summary: %+v", sum)
	}
	if _, err := s.Get(ctx, adaLI); !errors.Is(err, ErrNotFound) {
		t.Errorf("the LinkedIn-only record for Ada should be gone once she is in the contact list, got %v", err)
	}
	if ada := mustGet(t, s, ctx, "c1"); ada.Str(meta.FieldRole) != "Chief Example" || ada.Fields[meta.FieldOnLinkedIn] != true {
		t.Errorf("Ada should now carry her LinkedIn details: %+v", ada.Fields)
	}
	if kept := mustGet(t, s, ctx, halLI); kept.Str(meta.FieldNote) != "Met at a fair" || kept.Str(meta.FieldCompany) != "Hal Co" {
		t.Errorf("a connection with the owner's note must stay where it is: %+v", kept.Fields)
	}
}

func TestImportPhotosFile(t *testing.T) {
	s, ctx := imported(t)
	big := photoURL("image/png", make([]byte, 60000))
	photos := []pagedata.Photo{
		{Key: "ADA-Example", URL: photoURL("image/png", pngBytes(t, 33))},
		{Key: "c2", URL: photoURL("image/jpeg", jpegBytes(t))},
		{Key: "too-big", URL: big},
		{Key: "liar", URL: photoURL("image/png", jpegBytes(t))},
		{Key: "", URL: photoURL("image/jpeg", jpegBytes(t))},
	}
	sum, err := s.ImportPhotos(ctx, "photos-thumbs.json", photos)
	if err != nil {
		t.Fatal(err)
	}
	if sum.PhotosInFile != 5 || sum.PhotosStored != 2 || sum.PhotosSkipped != 3 {
		t.Errorf("summary: %+v", sum)
	}
	if ada := mustGet(t, s, ctx, "c1"); ada.Photo == nil || ada.Photo.Mime != "image/png" {
		t.Errorf("a photo filed under a profile name should reach the person with that link: %+v", ada.Photo)
	}
	if bo := mustGet(t, s, ctx, "c2"); bo.Photo == nil || bo.Photo.Mime != "image/jpeg" {
		t.Errorf("a photo filed under a contact id should reach that contact: %+v", bo.Photo)
	}
	if _, err := s.ImportPhotos(ctx, "empty.json", photos[2:]); !errors.Is(err, ErrInvalid) {
		t.Errorf("a file with no usable photos should be refused, got %v", err)
	}
	// A later file replaces the photos it names and leaves the others alone.
	before := mustGet(t, s, ctx, "c1").Photo.File
	later := []pagedata.Photo{{Key: "c2", URL: photoURL("image/png", pngBytes(t, 99))}}
	if sum, err := s.ImportPhotos(ctx, "photos-thumbs.json", later); err != nil || sum.PhotosStored != 1 {
		t.Fatalf("second file: %+v %v", sum, err)
	}
	if bo := mustGet(t, s, ctx, "c2"); bo.Photo == nil || bo.Photo.Mime != "image/png" {
		t.Errorf("the newer photo should replace the older one: %+v", bo.Photo)
	}
	if ada := mustGet(t, s, ctx, "c1"); ada.Photo == nil || ada.Photo.File != before {
		t.Errorf("a photo the later file does not name should stay: %+v", ada.Photo)
	}
}
