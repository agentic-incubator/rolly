package web

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/vector"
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
	for _, path := range []string{"/api/admin", "/api/admin/setup", "/api/admin/models", "/api/admin/hunter"} {
		if res := s.send(s.out, "GET", path, "", nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without a session: %d, want 401", path, res.StatusCode)
		}
		if res := s.send(s.out, "GET", path, "", bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s with a token: %d, want 401", path, res.StatusCode)
		}
	}
	posts := []string{"/api/admin/hunter/test", "/api/admin/lists", "/api/admin/lists/closeness", "/api/admin/lists/closeness/choices", "/api/admin/lists/closeness/choices/warm",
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
	// A token opens none of the rolodex either: it works at the agents' door and nowhere else.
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
	// It opens on the name and list, the first of its sections.
	if first := regexp.MustCompile(`data-tab="([a-z]+)"`).FindStringSubmatch(string(page)); first == nil || first[1] != "rolodex" {
		t.Errorf("the first section is %v, want rolodex", first)
	}
	// The same sprocket, turning, is the way back.
	if !regexp.MustCompile(`<a class="iconbtn corner second" id="unlocked" href="/" aria-label="Set-up is open\. Back to the rolodex"`).Match(page) {
		t.Error("the set-up page has no named link back to the rolodex")
	}
	// The way in is the sprocket at the end of the rolodex's filter bar. A picture alone says nothing to a screen
	// reader, so the link carries its name.
	res = s.send(s.out, "GET", "/", "", nil)
	home, _ := io.ReadAll(res.Body)
	if !regexp.MustCompile(`<a class="iconbtn" id="setup" href="/admin" aria-label="Set-up"`).Match(home) {
		t.Error("the rolodex page has no named link to the set-up screens")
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
	// A browser sends a .json file as JSON, so the good file goes in that way.
	res = b.send(b.in, "POST", "/api/admin/setup", string(file), nil)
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

// Once the owner has fields of their own, the edit form sends every one of them on each save, set or
// not. A blank must save cleanly, must not show on the card, and must not count as holding something
// (or the field could never be deleted again).
func TestBlankOwnerFieldsSaveCleanly(t *testing.T) {
	s := newSite(t)
	var list struct{ Key string }
	s.call("POST", "/api/admin/lists", `{"label":"Tier"}`, &list)
	s.call("POST", "/api/admin/lists/"+list.Key+"/choices", `{"label":"Gold"}`, nil)
	kinds := []string{"text", "long_text", "date", "number", "bool", "choice", "multi_choice", "list", "link_list", "email_list"}
	blank := map[string]string{"text": `""`, "long_text": `""`, "date": `""`, "number": `null`, "bool": `false`, "choice": `""`,
		"multi_choice": `[]`, "list": `[]`, "link_list": `[]`, "email_list": `[]`}
	for _, layer := range []string{"record", "mine"} {
		keys := map[string]string{}
		for _, kind := range kinds {
			body := `{"label":"` + layer + ` ` + kind + `","type":"` + kind + `","layer":"` + layer + `"`
			if kind == "choice" || kind == "multi_choice" {
				body += `,"list":"` + list.Key + `"`
			}
			var f struct{ Key string }
			s.call("POST", "/api/admin/fields", body+`}`, &f)
			keys[kind] = f.Key
		}
		before := s.card("d02")
		if layer == "record" {
			var parts []string
			for _, kind := range kinds {
				parts = append(parts, `"`+keys[kind]+`":`+blank[kind])
			}
			name, _ := json.Marshal(before.Contact.Fields["name"])
			s.call("POST", "/api/people/d02/edit", `{"fields":{"name":`+string(name)+`,`+strings.Join(parts, ",")+`}}`, nil)
		} else {
			for _, kind := range kinds {
				s.call("POST", "/api/people/d02/mine", `{"field":"`+keys[kind]+`","value":`+blank[kind]+`}`, nil)
			}
		}
		after := s.card("d02")
		for _, kind := range kinds {
			if v, ok := after.Contact.Fields[keys[kind]]; ok {
				t.Errorf("%s %s: a blank was kept as %v", layer, kind, v)
			}
		}
		// Saving the edit form marks a person as edited, as it does on the page. A mark does not.
		if layer == "mine" && after.Contact.Edited != before.Contact.Edited {
			t.Errorf("blank marks changed 'edited' from %v to %v", before.Contact.Edited, after.Contact.Edited)
		}
		var adm struct{ Usage core.Usage }
		s.call("GET", "/api/admin", "", &adm)
		for _, kind := range kinds {
			if n := adm.Usage.Fields[keys[kind]]; n != 0 {
				t.Errorf("%s %s: %d people are counted as holding a blank", layer, kind, n)
			}
			s.call("DELETE", "/api/admin/fields/"+keys[kind], "", nil)
		}
	}
	// Set, then cleared: the value goes, and the field can be deleted again.
	var f struct{ Key string }
	s.call("POST", "/api/admin/fields", `{"label":"Lucky number","type":"number","layer":"mine"}`, &f)
	s.call("POST", "/api/people/d02/mine", `{"field":"`+f.Key+`","value":0}`, nil)
	if v := s.card("d02").Contact.Fields[f.Key]; v != float64(0) {
		t.Errorf("a number of 0 came back as %v", v)
	}
	s.call("POST", "/api/people/d02/mine", `{"field":"`+f.Key+`","value":null}`, nil)
	if v, ok := s.card("d02").Contact.Fields[f.Key]; ok {
		t.Errorf("a cleared number is still %v", v)
	}
	s.call("DELETE", "/api/admin/fields/"+f.Key, "", nil)
}

// Order is changed by sending a place in the list, and rolly's fixed places are refused.
func TestMovingThingsInTheSetUpScreens(t *testing.T) {
	s := newSite(t)
	type adm struct {
		Meta struct {
			Vocabs map[string]struct {
				Options []struct {
					Key  string
					Rank int
				}
			}
			Fields []struct {
				Key  string
				Rank int
			}
			Views []struct {
				Key  string
				Rank int
			}
		}
	}
	first := func(a adm, list string) string {
		best, key := 1<<30, ""
		for _, o := range a.Meta.Vocabs[list].Options {
			if o.Rank < best {
				best, key = o.Rank, o.Key
			}
		}
		return key
	}
	s.call("POST", "/api/admin/lists/channel/choices/email", `{"position":1}`, nil)
	var a adm
	s.call("GET", "/api/admin", "", &a)
	if first(a, "channel") != "email" {
		t.Errorf("the first channel is %q, want email", first(a, "channel"))
	}
	unrated := first(a, "closeness")
	if res := s.send(s.in, "POST", "/api/admin/lists/closeness/choices/"+unrated, `{"position":3}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("moving 'not rated' down: %d, want 400", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/admin/lists/closeness/choices/warm", `{"position":1}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("moving a level above 'not rated': %d, want 400", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/admin/lists/evidence_level/choices/active", `{"position":1}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("reordering the evidence levels: %d, want 400", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/admin/fields/note", `{"position":1}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("moving one of rolly's own fields: %d, want 400", res.StatusCode)
	}
	var one, two struct{ Key string }
	s.call("POST", "/api/admin/fields", `{"label":"One","type":"text","layer":"mine"}`, &one)
	s.call("POST", "/api/admin/fields", `{"label":"Two","type":"text","layer":"mine"}`, &two)
	s.call("POST", "/api/admin/fields/"+two.Key, `{"position":1}`, nil)
	s.call("POST", "/api/admin/views/hidden", `{"position":1}`, nil)
	a = adm{}
	s.call("GET", "/api/admin", "", &a)
	rank := map[string]int{}
	for _, f := range a.Meta.Fields {
		rank[f.Key] = f.Rank
	}
	if rank[two.Key] >= rank[one.Key] {
		t.Errorf("the second field was not moved above the first: %d, %d", rank[two.Key], rank[one.Key])
	}
	for _, v := range a.Meta.Views {
		if (v.Key == "hidden") != (v.Rank == 1) && (v.Key == "hidden" || v.Rank == 1) {
			t.Errorf("the view %q has place %d", v.Key, v.Rank)
		}
	}
	// A rename to a name already taken is refused.
	if res := s.send(s.in, "POST", "/api/admin/fields/"+two.Key, `{"label":"one"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("renaming a field to a taken name: %d, want 400", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/admin/lists/channel/choices/email", `{"label":"Slack"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("renaming a choice to a taken name: %d, want 400", res.StatusCode)
	}
}

// The agents' door and the owner's screens are two separate ways in. A token works at one, a
// signed-in browser at the other, and neither works at both.
func TestTheAgentsDoorIsSeparateFromTheScreens(t *testing.T) {
	s := newSite(t)
	var made struct{ Secret string }
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"write"}`, &made)
	bearer := map[string]string{"Authorization": "Bearer " + made.Secret, "Origin": ""}
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	// An agent is a program: it sends no Origin, which the screens' own rule would refuse.
	res := s.send(s.out, "POST", "/mcp", list, bearer)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(body), `"search_contacts"`) {
		t.Fatalf("a token at the agents' door: %d %s", res.StatusCode, body)
	}
	// The owner's signed-in browser is not an agent. Its session opens nothing here, from rolly's
	// own page or from anywhere else.
	for name, head := range map[string]map[string]string{"own page": nil, "no origin": {"Origin": ""}} {
		if res := s.send(s.in, "POST", "/mcp", list, head); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("a signed-in browser at the agents' door (%s): %d, want 401", name, res.StatusCode)
		}
	}
	// A page on another site is refused before the token is even looked at.
	other := map[string]string{"Authorization": "Bearer " + made.Secret, "Origin": "https://evil.example"}
	if res := s.send(s.out, "POST", "/mcp", list, other); res.StatusCode != http.StatusForbidden {
		t.Errorf("another site with a real token: %d, want 403", res.StatusCode)
	}
	if res := s.send(s.out, "POST", "/mcp", list, map[string]string{"Authorization": "Bearer " + made.Secret, "Origin": "", "Host": "rolly.example.com"}); res.StatusCode != http.StatusForbidden {
		t.Errorf("another host name: %d, want 403", res.StatusCode)
	}
	if res := s.send(s.out, "GET", "/mcp", "", bearer); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp: %d, want 405", res.StatusCode)
	}
	// Only that one address: nothing beside it or below it is an agents' door.
	for _, path := range []string{"/mcp/", "/mcp/tools", "/MCP"} {
		if res := s.send(s.out, "POST", path, list, bearer); res.StatusCode == 200 {
			t.Errorf("POST %s answered a token", path)
		}
	}
	// What an agent changes shows up for the owner, under the token's name.
	note := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"add_note","arguments":{"contact_id":"d03","text":"Asked about the workshop"}}}`
	if res := s.send(s.out, "POST", "/mcp", note, bearer); res.StatusCode != 200 {
		t.Fatalf("add_note: %d", res.StatusCode)
	}
	if got := s.card("d03").Contact.Str("note"); got != "Asked about the workshop" {
		t.Errorf("the note the agent added: %q", got)
	}
}

// The owner sees what agents changed and can take any of it back.
func TestWhatAgentsChangedIsListedAndCanBeUndone(t *testing.T) {
	s := newSite(t)
	var made struct{ Secret string }
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"write"}`, &made)
	bearer := map[string]string{"Authorization": "Bearer " + made.Secret, "Origin": ""}
	tool := func(name, args string) {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
		res := s.send(s.out, "POST", "/mcp", body, bearer)
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || strings.Contains(string(raw), `"isError":true`) {
			t.Fatalf("%s: %d %s", name, res.StatusCode, raw)
		}
	}
	type list struct {
		Changes []core.Activity `json:"changes"`
		More    bool            `json:"more"`
	}
	var boot struct{ Activity list }
	s.call("GET", "/api/admin", "", &boot)
	if len(boot.Activity.Changes) != 0 || boot.Activity.More {
		t.Fatalf("before any agent did anything: %+v", boot.Activity)
	}
	// The owner's own changes are not agents' changes.
	s.call("POST", "/api/people/d03/mine", `{"field":"closeness","value":"warm"}`, nil)

	tool("set_relationship", `{"contact_id":"d03","closeness":"trusted"}`)
	tool("log_interaction", `{"contact_id":"d03","text":"Asked about the workshop","type":"email","date":"2026-12-01"}`)
	s.call("GET", "/api/admin", "", &boot)
	got := boot.Activity.Changes
	if len(got) != 2 {
		t.Fatalf("two changes by the agent, got %d: %+v", len(got), got)
	}
	newest, first := got[0], got[1]
	if newest.Token != "Desk helper" || newest.Contact != "Cleo Demo" || !strings.Contains(newest.What, "Asked about the workshop") || !newest.CanUndo || newest.Undone {
		t.Errorf("the logged interaction: %+v", newest)
	}
	if !strings.Contains(first.What, "Trusted") || !strings.Contains(first.What, "Warm") {
		t.Errorf("the closeness change should name both levels: %q", first.What)
	}
	// Undo the closeness change: it goes back to what the owner had set.
	s.call("POST", "/api/undo", `{"change":`+strconv.FormatInt(first.ID, 10)+`}`, nil)
	if c := s.card("d03").Contact; c.Str("closeness") != "warm" || c.Interactions != 1 {
		t.Errorf("after undoing the closeness change: %q, %d interactions", c.Str("closeness"), c.Interactions)
	}
	s.call("GET", "/api/admin", "", &boot)
	got = boot.Activity.Changes
	if len(got) != 2 || !got[1].Undone || got[1].CanUndo || got[0].Undone {
		t.Errorf("after the undo: %+v", got)
	}
	if res := s.send(s.in, "POST", "/api/undo", `{"change":`+strconv.FormatInt(first.ID, 10)+`}`, nil); res.StatusCode != http.StatusConflict {
		t.Errorf("undoing twice: %d, want 409", res.StatusCode)
	}

	// Older changes come a page at a time.
	for i := 0; i < activityPage+3; i++ {
		tool("add_note", `{"contact_id":"d04","text":"note `+strconv.Itoa(i)+`"}`)
	}
	s.call("GET", "/api/admin", "", &boot)
	if len(boot.Activity.Changes) != activityPage || !boot.Activity.More {
		t.Fatalf("the newest page: %d changes, more=%v", len(boot.Activity.Changes), boot.Activity.More)
	}
	last := boot.Activity.Changes[activityPage-1].ID
	var next list
	s.call("GET", "/api/admin/activity?before="+strconv.FormatInt(last, 10), "", &next)
	if len(next.Changes) != 5 || next.More || next.Changes[0].ID >= last {
		t.Errorf("the older page: %d changes, more=%v", len(next.Changes), next.More)
	}
	for _, bad := range []string{"abc", "0", "-4"} {
		if res := s.send(s.in, "GET", "/api/admin/activity?before="+bad, "", nil); res.StatusCode != http.StatusBadRequest {
			t.Errorf("before=%s: %d, want 400", bad, res.StatusCode)
		}
	}
	// The list is the owner's: not for a signed-out browser, and not for a token.
	for name, c := range map[string]struct {
		client *http.Client
		head   map[string]string
	}{"signed out": {s.out, nil}, "a token": {s.out, bearer}} {
		if res := s.send(c.client, "GET", "/api/admin/activity", "", c.head); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("the activity list for %s: %d, want 401", name, res.StatusCode)
		}
	}
}

// The model list comes from the server at the saved address. A stopped server is told in words.
func TestTheModelListAsksTheSavedAddress(t *testing.T) {
	s := newSite(t)
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = io.WriteString(w, `{"models":[{"name":"pretend-embed","capabilities":["embedding"]}]}`)
		case "/api/show":
			_, _ = io.WriteString(w, `{"model_info":{"bert.embedding_length":384}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	s.call("POST", "/api/admin/settings", `{"values":{"meaning_url":"`+model.URL+`/v1"}}`, nil)
	var got struct {
		Models  []vector.Model
		Problem string
	}
	s.call("GET", "/api/admin/models", "", &got)
	if got.Problem != "" || len(got.Models) != 1 || got.Models[0].Dimensions != 384 {
		t.Errorf("got %+v", got)
	}
	model.Close()
	s.call("GET", "/api/admin/models", "", &got)
	if got.Problem == "" {
		t.Error("a stopped model server was not reported")
	}
}
