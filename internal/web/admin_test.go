package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pacphi/rolly/internal/core"
)

// The set-up screens are the owner's. Signed out, nothing is answered, and nothing reads a token.
func TestTheSetUpScreensNeedTheOwner(t *testing.T) {
	s := newSite(t)
	var made struct{ Secret string }
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"write"}`, &made)
	if !strings.HasPrefix(made.Secret, core.TokenPrefix) {
		t.Fatal("no token was made")
	}
	bearer := map[string]string{"Authorization": "Bearer " + made.Secret}
	for _, path := range []string{"/api/admin", "/api/admin/setup"} {
		if res := s.send(s.out, "GET", path, "", nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without a session: %d, want 401", path, res.StatusCode)
		}
		if res := s.send(s.out, "GET", path, "", bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s with a token: %d, want 401", path, res.StatusCode)
		}
	}
	posts := []string{"/api/admin/lists", "/api/admin/lists/closeness", "/api/admin/lists/closeness/choices", "/api/admin/lists/closeness/choices/warm",
		"/api/admin/fields", "/api/admin/fields/note", "/api/admin/views", "/api/admin/views/everyone", "/api/admin/settings", "/api/admin/setup",
		"/api/admin/tokens", "/api/admin/tokens/tok_1/revoke"}
	for _, path := range posts {
		if res := s.send(s.out, "POST", path, `{}`, nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("POST %s without a session: %d, want 401", path, res.StatusCode)
		}
		if res := s.send(s.out, "POST", path, `{}`, bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("POST %s with a token: %d, want 401", path, res.StatusCode)
		}
	}
	for _, path := range []string{"/api/admin/lists/x_tier", "/api/admin/lists/closeness/choices/warm", "/api/admin/fields/x_tier", "/api/admin/views/x_gold"} {
		if res := s.send(s.out, "DELETE", path, "", bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("DELETE %s with a token: %d, want 401", path, res.StatusCode)
		}
	}
	// A token opens none of the rolodex either: the agents' door is a later step.
	for _, path := range []string{"/api/boot", "/api/people", "/api/export"} {
		if res := s.send(s.out, "GET", path, "", bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s with a token: %d, want 401", path, res.StatusCode)
		}
	}
	// Another site cannot change the set-up through the owner's browser.
	if res := s.send(s.in, "POST", "/api/admin/lists", `{"label":"Tier"}`, map[string]string{"Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Errorf("a change from another site: %d, want 403", res.StatusCode)
	}
	// The page itself holds nobody's details and is served like the rolodex's shell.
	res := s.send(s.out, "GET", "/admin", "", nil)
	page, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(page), "/static/admin.js") || strings.Contains(string(page), "example.com") {
		t.Errorf("GET /admin: %d", res.StatusCode)
	}
}

// A list, a field and a view made in the set-up screens show up in the rolodex with no other work:
// on the card, in the view's list, in the menu and in the Excel file.
func TestWhatTheOwnerAddsShowsInTheRolodex(t *testing.T) {
	s := newSite(t)
	var list, gold, tier, birthday, view struct{ Key string }
	s.call("POST", "/api/admin/lists", `{"label":"Tier"}`, &list)
	s.call("POST", "/api/admin/lists/"+list.Key+"/choices", `{"label":"Gold"}`, &gold)
	s.call("POST", "/api/admin/lists/"+list.Key+"/choices", `{"label":"Silver"}`, nil)
	s.call("POST", "/api/admin/fields", `{"label":"Tier","type":"choice","layer":"record","list":"`+list.Key+`"}`, &tier)
	s.call("POST", "/api/admin/fields", `{"label":"Birthday","type":"date","layer":"mine"}`, &birthday)
	for _, key := range []string{list.Key, tier.Key, birthday.Key} {
		if !strings.HasPrefix(key, "x_") {
			t.Fatalf("the key %q is not marked as the owner's", key)
		}
	}
	if res := s.send(s.in, "POST", "/api/admin/lists/"+list.Key+"/choices", `{"label":"gold"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a second Gold: %d, want 400", res.StatusCode)
	}
	// A field's kind is fixed once it is made.
	if res := s.send(s.in, "POST", "/api/admin/fields/"+tier.Key, `{"type":"text"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("changing a field's kind: %d, want 400", res.StatusCode)
	}

	s.call("POST", "/api/people/d01/edit", `{"fields":{"`+tier.Key+`":"`+gold.Key+`"}}`, nil)
	s.call("POST", "/api/people/d01/mine", `{"field":"`+birthday.Key+`","value":"1990-04-12"}`, nil)
	card := s.card("d01")
	if card.Contact.Fields[tier.Key] != gold.Key || card.Contact.Fields[birthday.Key] != "1990-04-12" {
		t.Errorf("the card: tier %v, birthday %v", card.Contact.Fields[tier.Key], card.Contact.Fields[birthday.Key])
	}
	if res := s.send(s.in, "POST", "/api/people/d01/edit", `{"fields":{"`+tier.Key+`":"bronze"}}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a choice the list does not have: %d, want 400", res.StatusCode)
	}

	filter := `{"test":"all_of","of":[{"test":"field","field":"` + tier.Key + `","op":"is","value":"` + gold.Key + `"},{"test":"field","field":"` + birthday.Key + `","op":"before","value":"2000-01-01"}]}`
	s.call("POST", "/api/admin/views", `{"label":"Gold, born before 2000","filter":`+filter+`}`, &view)
	var got core.ListResult
	s.call("GET", "/api/people?view="+view.Key+"&staff=1", "", &got)
	if got.Total != 1 || got.Rows[0].ID != "d01" {
		t.Errorf("the new view lists %d people", got.Total)
	}
	var boot struct {
		Meta struct {
			Views []struct {
				Key    string
				Active bool
			}
			Fields []struct {
				Key    string
				OnCard bool `json:"on_card"`
			}
		}
	}
	s.call("GET", "/api/boot", "", &boot)
	inMenu, onCard := false, false
	for _, v := range boot.Meta.Views {
		inMenu = inMenu || (v.Key == view.Key && v.Active)
	}
	for _, f := range boot.Meta.Fields {
		onCard = onCard || (f.Key == tier.Key && f.OnCard)
	}
	if !inMenu || !onCard {
		t.Errorf("the rolodex page was not told: view %v, field %v", inMenu, onCard)
	}

	res := s.send(s.in, "GET", "/api/export", "", nil)
	raw, _ := io.ReadAll(res.Body)
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var sheets strings.Builder
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "xl/") {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			sheets.Write(b)
		}
	}
	for _, want := range []string{"Tier", "Birthday", "Gold", "1990-04-12"} {
		if !strings.Contains(sheets.String(), ">"+want+"<") {
			t.Errorf("the Excel file has no %q", want)
		}
	}

	// In use, so neither the choice nor the field can be deleted; both can be switched off.
	for _, path := range []string{"/api/admin/lists/" + list.Key + "/choices/" + gold.Key, "/api/admin/fields/" + tier.Key, "/api/admin/lists/" + list.Key} {
		if res := s.send(s.in, "DELETE", path, "", nil); res.StatusCode != http.StatusBadRequest {
			t.Errorf("DELETE %s while in use: %d, want 400", path, res.StatusCode)
		}
	}
	s.call("POST", "/api/admin/views/"+view.Key, `{"active":false}`, nil)
	s.call("DELETE", "/api/admin/views/"+view.Key, "", nil)
	s.call("POST", "/api/admin/lists/"+list.Key+"/choices/"+gold.Key, `{"active":false}`, nil)
	if s.card("d01").Contact.Fields[tier.Key] != gold.Key {
		t.Error("switching a choice off took it away from the person who had it")
	}
	// rolly's own pieces stay.
	for _, path := range []string{"/api/admin/lists/closeness", "/api/admin/fields/note", "/api/admin/views/everyone"} {
		if res := s.send(s.in, "DELETE", path, "", nil); res.StatusCode != http.StatusBadRequest {
			t.Errorf("DELETE %s: %d, want 400", path, res.StatusCode)
		}
	}
	var adm struct {
		Usage core.Usage
	}
	s.call("GET", "/api/admin", "", &adm)
	if adm.Usage.Options[list.Key][gold.Key] != 1 || adm.Usage.Fields[birthday.Key] != 1 {
		t.Errorf("the counts: %+v", adm.Usage)
	}
}

// A token's secret is shown once, when it is made, and never again.
func TestATokensSecretIsShownOnce(t *testing.T) {
	s := newSite(t)
	var made struct {
		Token  core.Token
		Secret string
	}
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"read"}`, &made)
	if len(made.Secret) < 40 || made.Token.ID == "" || made.Token.Scope != core.ScopeRead {
		t.Fatalf("the new token: %+v", made.Token)
	}
	if res := s.send(s.in, "POST", "/api/admin/tokens", `{"name":"Desk helper 2","scope":"everything"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a token with a made-up scope: %d, want 400", res.StatusCode)
	}
	for _, path := range []string{"/api/admin", "/api/admin/setup", "/api/boot"} {
		res := s.send(s.in, "GET", path, "", nil)
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || bytes.Contains(raw, []byte(made.Secret)) || bytes.Contains(raw, []byte(strings.TrimPrefix(made.Secret, core.TokenPrefix))) {
			t.Errorf("GET %s: %d, or it holds the secret", path, res.StatusCode)
		}
		if strings.Contains(string(raw), `"hash"`) {
			t.Errorf("GET %s sends the stored form of a token", path)
		}
		if res.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("GET %s may be kept by the browser", path)
		}
	}
	s.call("POST", "/api/admin/tokens/"+made.Token.ID+"/revoke", `{}`, nil)
	var adm struct{ Tokens []core.Token }
	s.call("GET", "/api/admin", "", &adm)
	if len(adm.Tokens) != 1 || adm.Tokens[0].RevokedAt == 0 {
		t.Errorf("after revoking: %+v", adm.Tokens)
	}
	if res := s.send(s.in, "POST", "/api/undo", `{}`, nil); res.StatusCode == 200 {
		t.Error("revoking a token was undone")
	}
}

// The set-up file goes out as a file and comes back in with a backup saved first.
func TestTheSetUpFileRoundTrip(t *testing.T) {
	a, b := newSite(t), newSite(t)
	var list, field struct{ Key string }
	a.call("POST", "/api/admin/lists", `{"label":"Tier"}`, &list)
	a.call("POST", "/api/admin/lists/"+list.Key+"/choices", `{"label":"Gold"}`, nil)
	a.call("POST", "/api/admin/fields", `{"label":"Tier","type":"choice","layer":"mine","list":"`+list.Key+`"}`, &field)
	a.call("POST", "/api/admin/settings", `{"values":{"list_page_size":"50"}}`, nil)
	if res := a.send(a.in, "POST", "/api/admin/settings", `{"values":{"list_page_size":"5"}}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a page size of 5: %d, want 400", res.StatusCode)
	}
	res := a.send(a.in, "GET", "/api/admin/setup", "", nil)
	file, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), core.SetupFilePrefix) {
		t.Fatalf("saving the set-up: %d %v", res.StatusCode, res.Header)
	}
	// The sign-up link is a setting and may be there. No person's name or address is.
	if bytes.Contains(file, []byte("@example.com")) || bytes.Contains(file, []byte("Almond")) {
		t.Error("the set-up file holds people")
	}

	backups := func() int {
		found, _ := filepath.Glob(filepath.Join(b.folders.Backups, "*.zip"))
		return len(found)
	}
	raw := map[string]string{"Content-Type": "application/octet-stream"}
	if res := b.send(b.in, "POST", "/api/admin/setup", `{"format":"something else"}`, raw); res.StatusCode != http.StatusBadRequest || backups() != 0 {
		t.Errorf("a file that is not a set-up file: %d, %d backups", res.StatusCode, backups())
	}
	res = b.send(b.in, "POST", "/api/admin/setup", string(file), raw)
	body, _ := io.ReadAll(res.Body)
	var got struct {
		Summary core.SetupSummary
		Backup  string
	}
	if err := json.Unmarshal(body, &got); err != nil || res.StatusCode != 200 {
		t.Fatalf("reading the set-up: %d %s", res.StatusCode, body)
	}
	if got.Summary.ListsAdded != 1 || got.Summary.FieldsAdded != 1 || got.Summary.ChoicesAdded != 1 || backups() != 1 || got.Backup == "" {
		t.Errorf("reading the set-up: %+v, %d backups", got.Summary, backups())
	}
	var boot struct {
		Meta struct{ Settings map[string]string }
	}
	b.call("GET", "/api/boot", "", &boot)
	if boot.Meta.Settings["list_page_size"] != "50" {
		t.Errorf("the page size came across as %q", boot.Meta.Settings["list_page_size"])
	}
	b.call("POST", "/api/people/d01/mine", `{"field":"`+field.Key+`","value":"gold"}`, nil)
}
