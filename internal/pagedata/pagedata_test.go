package pagedata

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Everyone in these tests is made up.

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const twoContacts = `[{"id":"c1","n":"Ada Example","e":["ada@example.com"],"c":"Example Co","r":null,"w":1,
  "p":[["Course One","Spring",["forum"],4,"2026-01-10"],["Course Two",null,null,0,null]]},
 {"id":"c2","n":"Bo Sample","w":3}]`

func TestLoadReadsWhatIsThereAndSaysWhatIsNot(t *testing.T) {
	e, err := Load(folder(t, map[string]string{ContactsFile: twoContacts}))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Contacts) != 2 || e.HasMarks || e.HasLinkedIn || e.HasPhotos {
		t.Fatalf("only the contact list is there: %+v", e)
	}
	ada := e.Contacts[0]
	if ada.Name != "Ada Example" || *ada.Company != "Example Co" || ada.Role != nil || ada.Level != 1 {
		t.Errorf("contact: %+v", ada)
	}
	want := []Membership{{Name: "Course One", Cohort: "Spring", Where: []string{"forum"}, Posts: 4, Last: "2026-01-10"}, {Name: "Course Two"}}
	if !reflect.DeepEqual(ada.Sources, want) {
		t.Errorf("sources: %+v", ada.Sources)
	}
}

func TestLoadRefusesWhatItCannotTrust(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"no contact list": {MarksFile: `{}`},
		"twice the id":    {ContactsFile: `[{"id":"c1","n":"A"},{"id":"c1","n":"B"}]`},
		"no id":           {ContactsFile: `[{"n":"A"}]`},
		"not a list":      {ContactsFile: `{"id":"c1"}`},
		"broken marks":    {ContactsFile: twoContacts, MarksFile: `[1,2]`},
		"broken linkedin": {ContactsFile: twoContacts, LinkedInFile: `{"rows":[]}`},
		"not the page":    {PageFile: `<html><body>hello</body></html>`},
	} {
		if _, err := Load(folder(t, files)); err == nil {
			t.Errorf("%s: Load should fail", name)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("a folder that is not there should fail")
	}
}

func TestContactListFromASavedPage(t *testing.T) {
	page := `<!doctype html><html><body><script type="application/json" id="data">` + twoContacts + `</script><script>var x = 1;</script></body></html>`
	e, err := Load(folder(t, map[string]string{PageFile: page}))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Contacts) != 2 || e.Contacts[1].ID != "c2" {
		t.Errorf("contacts from the page: %+v", e.Contacts)
	}
}

func TestMarksKeepTheDifferenceBetweenClearedAndUntouched(t *testing.T) {
	marks := `{"c1":{"status":"Replied","channels":["Email"],"close":"Warm","hidden":true,"mergedInto":"c2","updatedAt":1770000000000,
	  "log":[{"id":"l1","date":"2026-03-01","type":"Call","text":"Caught up","at":1770000000000,"from":"c9"}],
	  "edit":{"n":"Ada E.","r":null,"e":["a@example.com"],"p":[{"name":"Course One","cohort":"Fall","where":["roster"],"posts":2,"last":"2026-01-01"},["Typed","",["added by you"],0,null]]},
	  "merged":[{"id":"c2","name":"Bo","at":1771000000000,"addedLogIds":["l2"],"noteAdded":"x","channelsAdded":["Call"],"closeBefore":null,"closeAfter":"Close","statusBefore":"Replied","photoAdded":true}]},
	 "u1":{"edit":{"isNew":true,"n":"Eve","e":[],"p":[]}}}`
	e, err := Load(folder(t, map[string]string{ContactsFile: twoContacts, MarksFile: marks}))
	if err != nil {
		t.Fatal(err)
	}
	if got := e.MarkIDs(); !reflect.DeepEqual(got, []string{"c1", "u1"}) {
		t.Errorf("ids: %v", got)
	}
	m := e.Marks["c1"]
	if m.Status != "Replied" || !m.Hidden || m.MergedInto != "c2" || m.Log[0].From != "c9" || int64(m.Log[0].At) != 1770000000000 {
		t.Errorf("mark: %+v", m)
	}
	ed := m.Edit
	if !ed.Has["n"] || !ed.Has["r"] || ed.Has["c"] || ed.Role != "" || ed.Name != "Ada E." || ed.IsNew {
		t.Errorf("the edit should know the role was cleared and the company untouched: %+v", ed)
	}
	want := []Membership{{Name: "Course One", Cohort: "Fall", Where: []string{"roster"}, Posts: 2, Last: "2026-01-01"}, {Name: "Typed", Where: []string{"added by you"}}}
	if !reflect.DeepEqual(ed.Sources, want) {
		t.Errorf("both shapes of a source line should read the same: %+v", ed.Sources)
	}
	r := m.Merged[0]
	if r.CloseBefore != nil || *r.CloseAfter != "Close" || r.StatusAfter != nil || !r.PhotoAdded || r.AddedLogIDs[0] != "l2" {
		t.Errorf("receipt: %+v", r)
	}
	if !e.Marks["u1"].Edit.IsNew {
		t.Error("a person added by hand should be marked as new")
	}
}

func TestLinkedInChunksAndPhotos(t *testing.T) {
	linkedin := `[{"n":1,"rows":[{"n":"Second Chunk","u":"https://www.linkedin.com/in/two/"},{"n":"Ada Newer","u":"https://www.linkedin.com/in/ada/"}]},
	 {"n":0,"rows":[{"n":"Ada Older","u":"https://www.linkedin.com/in/ada/","d":"2025-01-01"}]},
	 {"n":"Loose Row","e":"loose@example.com","file":"ignored.csv"},
	 {"importedAt":1770000000000,"file":"Connections.csv","count":3,"redacted":0,"export":true}]`
	photos := `[{"n":0,"items":[{"s":"ada","u":"data:image/png;base64,AAAA"}]},["Bo-Slug","data:image/jpeg;base64,BBBB"],["only one part"],7]`
	e, err := Load(folder(t, map[string]string{ContactsFile: twoContacts, LinkedInFile: linkedin, PhotosFile: photos}))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range e.LinkedIn {
		names = append(names, r["n"])
	}
	// A loose row first, then the chunks in number order; a later row with the same key replaces the
	// earlier one and keeps its place. The page's note of its last import is not a connection.
	if got := strings.Join(names, "|"); got != "Loose Row|Ada Newer|Second Chunk" {
		t.Errorf("rows: %s", got)
	}
	if _, extra := e.LinkedIn[0]["file"]; extra || len(e.LinkedIn) != 3 {
		t.Errorf("only the parts of a connection should be kept: %v", e.LinkedIn)
	}
	want := []Photo{{Key: "Bo-Slug", URL: "data:image/jpeg;base64,BBBB"}, {Key: "ada", URL: "data:image/png;base64,AAAA"}}
	if !reflect.DeepEqual(e.Photos, want) {
		raw, _ := json.Marshal(e.Photos)
		t.Errorf("photos: %s", raw)
	}
}
