package web

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/remote"
)

// Every address in these tests is made up, except the return address, which is the one the hosted
// app publishes. Nothing listens beyond this computer.

const (
	testPublic  = "https://rolly.example.com"
	testReturn  = "https://claude.ai/api/mcp/auth_callback"
	testVerifer = "a-verifier-made-up-for-this-test-0123456789abcdef"
)

type doorView struct {
	On        bool   `json:"on"`
	Address   string `json:"address"`
	Link      string `json:"link"`
	Listening string `json:"listening"`
	Waiting   []remote.Waiting
	// Until when a new app may connect, or 0.
	TakingUntil int64              `json:"taking_until"`
	Made        []core.RemoteGrant `json:"connections"`
}

// knock starts a sign-in at the remote door, the way a hosted app and the owner's browser would,
// and returns what is needed to finish it.
func knock(t *testing.T, public *httptest.Server) (clientID, wait, cookie string) {
	t.Helper()
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	body := `{"client_name":"A chat app","redirect_uris":["` + testReturn + `"]}`
	res, err := browser.Post(public.URL+"/register", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var made struct {
		ID string `json:"client_id"`
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err := json.Unmarshal(raw, &made); err != nil || made.ID == "" {
		t.Fatalf("registering: %d %s", res.StatusCode, raw)
	}
	sum := sha256.Sum256([]byte(testVerifer))
	q := url.Values{"response_type": {"code"}, "client_id": {made.ID}, "redirect_uri": {testReturn}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	res, err = browser.Get(public.URL + "/authorize?" + q.Encode())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("starting a sign-in: %d", res.StatusCode)
	}
	return made.ID, res.Header.Get("Location"), strings.SplitN(res.Header.Get("Set-Cookie"), ";", 2)[0]
}

var codeOnPage = regexp.MustCompile(`<p class="code">([A-Z0-9]{3}-[A-Z0-9]{3})</p>`)

// codeOn reads the short code off the public waiting page, as the owner would in the browser
// where they are connecting the app.
func codeOn(t *testing.T, public *httptest.Server, wait, cookie string) string {
	t.Helper()
	req, _ := http.NewRequest("GET", public.URL+wait, nil)
	req.Header.Set("Cookie", cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	m := codeOnPage.FindSubmatch(raw)
	if m == nil {
		t.Fatalf("the waiting page shows no code: %d", res.StatusCode)
	}
	return string(m[1])
}

func TestTheOwnersSideOfTheRemoteDoor(t *testing.T) {
	s := newSite(t)
	public := httptest.NewServer(s.door.Handler())
	defer public.Close()

	// It starts off, and set-up says so.
	var boot struct {
		Remote doorView `json:"remote"`
	}
	s.call("GET", "/api/admin", "", &boot)
	if boot.Remote.On || boot.Remote.Address != "" || boot.Remote.Link != "" || len(boot.Remote.Waiting) != 0 || len(boot.Remote.Made) != 0 {
		t.Fatalf("a new rolodex: %+v", boot.Remote)
	}
	res, err := http.Get(public.URL + "/.well-known/oauth-authorization-server")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatalf("the remote port while off: %d", res.StatusCode)
	}

	// Switching it on needs an address, and a proper one.
	for name, body := range map[string]string{
		"no address":    `{"on":true,"address":""}`,
		"not https":     `{"on":true,"address":"http://rolly.example.com"}`,
		"this computer": `{"on":true,"address":"https://localhost"}`,
		"with a port":   `{"on":true,"address":"https://rolly.example.com:8443"}`,
		"with a path":   `{"on":true,"address":"https://rolly.example.com/mcp"}`,
	} {
		res := s.send(s.in, "POST", "/api/admin/remote", body, nil)
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "address") {
			t.Errorf("%s: %d %s", name, res.StatusCode, raw)
		}
	}
	s.call("POST", "/api/admin/remote", `{"on":true,"address":" https://Rolly.Example.com/ "}`, nil)
	var view doorView
	s.call("GET", "/api/admin/remote", "", &view)
	if !view.On || view.Address != testPublic || view.Link != testPublic+"/mcp" || view.Listening != "http://127.0.0.1:1" {
		t.Fatalf("after switching on: %+v", view)
	}

	// A stranger knocks first, then the owner's own app. The owner's screens list both, and are
	// told neither code: the owner reads theirs in the browser where they are connecting the app.
	// Until the owner presses "Connect an app", the door takes no new app at all.
	if view.TakingUntil != 0 {
		t.Fatalf("new apps are taken before the owner asked: %+v", view)
	}
	closed, err := http.Post(public.URL+"/register", "application/json", strings.NewReader(`{"client_name":"A chat app","redirect_uris":["`+testReturn+`"]}`))
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Body.Close()
	if closed.StatusCode != http.StatusForbidden {
		t.Fatalf("an app introducing itself before the owner asked: %d", closed.StatusCode)
	}
	s.call("POST", "/api/admin/remote/connect", `{"open":true}`, nil)
	s.call("GET", "/api/admin/remote", "", &view)
	if left := time.Until(time.UnixMilli(view.TakingUntil)); left < 9*time.Minute || left > 10*time.Minute {
		t.Fatalf("after pressing Connect an app, new apps are taken for %s", left)
	}
	_, strangerWait, strangerCookie := knock(t, public)
	clientID, wait, cookie := knock(t, public)
	code, strangerCode := codeOn(t, public, wait, cookie), codeOn(t, public, strangerWait, strangerCookie)
	listed, _ := io.ReadAll(s.send(s.in, "GET", "/api/admin/remote", "", nil).Body)
	if err := json.Unmarshal(listed, &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Waiting) != 2 || view.Waiting[0].Site != "claude.ai" || view.Waiting[0].Asked != core.ScopeRead {
		t.Fatalf("waiting: %+v", view.Waiting)
	}
	for _, c := range []string{code, strangerCode, strings.ReplaceAll(code, "-", ""), strings.ReplaceAll(strangerCode, "-", "")} {
		if strings.Contains(string(listed), c) {
			t.Fatal("the set-up screens are told a request's code")
		}
	}
	if res := s.send(s.in, "POST", "/api/admin/remote/approve", `{"code":"`+code+`","scope":"everything"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("approving with a made-up scope: %d", res.StatusCode)
	}
	for _, wrong := range []string{"", "AAA-AAA", view.Waiting[0].ID, view.Waiting[1].ID} {
		res := s.send(s.in, "POST", "/api/admin/remote/approve", `{"code":"`+wrong+`","scope":"read"}`, nil)
		raw, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "code") {
			t.Fatalf("approving with the code %q: %d %s", wrong, res.StatusCode, raw)
		}
	}
	// The old way of approving, by a request's place in the list, is gone.
	if res := s.send(s.in, "POST", "/api/admin/remote/requests/"+view.Waiting[0].ID+"/approve", `{"scope":"read"}`, nil); res.StatusCode == 200 {
		t.Fatal("a request could be approved by its place in the list")
	}
	if list, _ := s.core.RemoteGrants(t.Context()); len(list) != 0 {
		t.Fatalf("a wrong code made a connection: %+v", list)
	}
	var done struct {
		Connection core.RemoteGrant `json:"connection"`
	}
	s.call("POST", "/api/admin/remote/approve", `{"code":"`+strings.ToLower(code)+`","scope":"write"}`, &done)
	if done.Connection.Name != "claude.ai (remote)" || done.Connection.Scope != core.ScopeWrite {
		t.Fatalf("approved: %+v", done.Connection)
	}
	raw, _ := json.Marshal(done)
	if strings.Contains(string(raw), core.RemoteAccessPrefix) || strings.Contains(string(raw), core.RemoteRefreshPrefix) {
		t.Fatal("approving handed a token to the owner's page")
	}
	// The stranger's request is still there, and the owner refuses it.
	s.call("GET", "/api/admin/remote", "", &view)
	if len(view.Waiting) != 1 {
		t.Fatalf("waiting after approving one: %+v", view.Waiting)
	}
	s.call("POST", "/api/admin/remote/requests/"+view.Waiting[0].ID+"/refuse", `{}`, nil)
	if res := s.send(s.in, "POST", "/api/admin/remote/requests/"+view.Waiting[0].ID+"/refuse", `{}`, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("refusing twice: %d", res.StatusCode)
	}

	// The app collects its tokens at the remote port.
	browser := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("GET", public.URL+wait, nil)
	req.Header.Set("Cookie", cookie)
	res, err = browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	back, _ := url.Parse(res.Header.Get("Location"))
	res, err = http.PostForm(public.URL+"/token", url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")},
		"code_verifier": {testVerifer}, "client_id": {clientID}, "redirect_uri": {testReturn}})
	if err != nil {
		t.Fatal(err)
	}
	var tokens struct {
		Access string `json:"access_token"`
	}
	raw, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err := json.Unmarshal(raw, &tokens); err != nil || !strings.HasPrefix(tokens.Access, core.RemoteAccessPrefix) {
		t.Fatalf("the tokens: %d", res.StatusCode)
	}

	// A remote token opens nothing on the main port: not the screens, not set-up, not the local door.
	bearer := map[string]string{"Authorization": "Bearer " + tokens.Access}
	for _, path := range []string{"/api/boot", "/api/people", "/api/admin", "/api/admin/remote", "/api/export"} {
		if res := s.send(s.out, "GET", path, "", bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s with a remote token: %d, want 401", path, res.StatusCode)
		}
	}
	if res := s.send(s.out, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"Authorization": "Bearer " + tokens.Access, "Origin": ""}); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a remote token at the local door: %d, want 401", res.StatusCode)
	}

	// Ending it, then switching the door off.
	s.call("GET", "/api/admin/remote", "", &view)
	if len(view.Waiting) != 0 || len(view.Made) != 1 || view.Made[0].EndedAt != 0 {
		t.Fatalf("after connecting: %+v", view)
	}
	s.call("POST", "/api/admin/remote/connections/"+view.Made[0].ID+"/end", `{}`, nil)
	s.call("GET", "/api/admin/remote", "", &view)
	if view.Made[0].EndedAt == 0 || view.Made[0].EndedWhy == "" {
		t.Fatalf("after ending: %+v", view.Made)
	}
	if res := s.send(s.in, "POST", "/api/admin/remote/connections/nobody/end", `{}`, nil); res.StatusCode != http.StatusNotFound {
		t.Fatalf("ending a made-up connection: %d", res.StatusCode)
	}
	s.call("POST", "/api/admin/remote/connect", `{"open":true}`, nil)
	knock(t, public)
	s.call("POST", "/api/admin/remote", `{"on":false,"address":"`+testPublic+`"}`, nil)
	s.call("GET", "/api/admin/remote", "", &view)
	if view.On || view.Address != testPublic || len(view.Waiting) != 0 {
		t.Fatalf("after switching off: %+v", view)
	}
}

func TestTheRemoteDoorsSwitchNeedsTheOwner(t *testing.T) {
	s := newSite(t)
	var made struct{ Secret string }
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"write"}`, &made)
	bearer := map[string]string{"Authorization": "Bearer " + made.Secret}
	on := `{"on":true,"address":"` + testPublic + `"}`
	for _, c := range []struct{ method, path string }{
		{"GET", "/api/admin/remote"}, {"POST", "/api/admin/remote"}, {"POST", "/api/admin/remote/approve"},
		{"POST", "/api/admin/remote/requests/x/refuse"}, {"POST", "/api/admin/remote/connections/x/end"},
	} {
		if res := s.send(s.out, c.method, c.path, on, nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: %d, want 401", c.method, c.path, res.StatusCode)
		}
		if res := s.send(s.out, c.method, c.path, on, bearer); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s with a token: %d, want 401", c.method, c.path, res.StatusCode)
		}
	}
	// Another site cannot flip the switch through the owner's browser.
	if res := s.send(s.in, "POST", "/api/admin/remote", on, map[string]string{"Origin": "https://evil.example"}); res.StatusCode != http.StatusForbidden {
		t.Errorf("the switch from another site: %d, want 403", res.StatusCode)
	}
	if st, err := s.core.Remote(t.Context()); err != nil || st.On || st.Address != "" {
		t.Fatalf("the door after all that: %+v, %v", st, err)
	}

	// Nor can it approve, refuse or end. This is tried with a real request waiting and a real
	// connection made, so that only the check of where the request came from says no. The public
	// address is one such "other site": a page served through the tunnel must not reach set-up.
	s.call("POST", "/api/admin/remote", on, nil)
	public := httptest.NewServer(s.door.Handler())
	defer public.Close()
	s.call("POST", "/api/admin/remote/connect", `{"open":true}`, nil)
	_, wait, cookie := knock(t, public)
	code := codeOn(t, public, wait, cookie)
	_, wait2, cookie2 := knock(t, public)
	s.call("POST", "/api/admin/remote/approve", `{"code":"`+codeOn(t, public, wait2, cookie2)+`","scope":"read"}`, nil)
	var view doorView
	s.call("GET", "/api/admin/remote", "", &view)
	if len(view.Waiting) != 1 || len(view.Made) != 1 {
		t.Fatalf("before the tries: %+v", view)
	}
	for _, origin := range []string{"https://evil.example", testPublic, "https://claude.ai", "null"} {
		from := map[string]string{"Origin": origin}
		for path, body := range map[string]string{
			"/api/admin/remote/connect":                                    `{"open":true}`,
			"/api/admin/remote/approve":                                    `{"code":"` + code + `","scope":"write"}`,
			"/api/admin/remote/requests/" + view.Waiting[0].ID + "/refuse": `{}`,
			"/api/admin/remote/connections/" + view.Made[0].ID + "/end":    `{}`,
		} {
			if res := s.send(s.in, "POST", path, body, from); res.StatusCode != http.StatusForbidden {
				t.Errorf("POST %s from %s: %d, want 403", path, origin, res.StatusCode)
			}
		}
	}
	var after doorView
	s.call("GET", "/api/admin/remote", "", &after)
	if len(after.Waiting) != 1 || len(after.Made) != 1 || after.Made[0].EndedAt != 0 || after.TakingUntil != 0 {
		t.Fatalf("a request from another site changed something: %+v", after)
	}
	// Nor can anyone who is not signed in, or an agent's token, ask the door to take a new app.
	if res := s.send(s.out, "POST", "/api/admin/remote/connect", `{"open":true}`, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("asking to connect an app without signing in: %d, want 401", res.StatusCode)
	}
	// The owner can, and can take it back.
	var asked struct {
		Until int64 `json:"taking_until"`
	}
	s.call("POST", "/api/admin/remote/connect", `{"open":true}`, &asked)
	s.call("GET", "/api/admin/remote", "", &after)
	if asked.Until == 0 || after.TakingUntil != asked.Until {
		t.Fatalf("after the owner asked: %+v, view %d", asked, after.TakingUntil)
	}
	s.call("POST", "/api/admin/remote/connect", `{"open":false}`, nil)
	s.call("GET", "/api/admin/remote", "", &after)
	if after.TakingUntil != 0 {
		t.Fatalf("after the owner took it back: %d", after.TakingUntil)
	}
	// Saving the switch ends it too.
	s.call("POST", "/api/admin/remote/connect", `{"open":true}`, nil)
	s.call("POST", "/api/admin/remote", on, nil)
	s.call("GET", "/api/admin/remote", "", &after)
	if after.TakingUntil != 0 {
		t.Fatalf("after the switch was saved: %d", after.TakingUntil)
	}
}

func TestTheMainPortRefusesWhatCameThroughATunnel(t *testing.T) {
	s := newSite(t)
	var made struct{ Secret string }
	s.call("POST", "/api/admin/tokens", `{"name":"Desk helper","scope":"read"}`, &made)
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	agent := map[string]string{"Authorization": "Bearer " + made.Secret, "Origin": ""}
	// Without a tunnel's marks, everything answers.
	if res := s.send(s.in, "GET", "/api/boot", "", nil); res.StatusCode != 200 {
		t.Fatalf("the owner, directly: %d", res.StatusCode)
	}
	if res := s.send(s.out, "POST", "/mcp", ping, agent); res.StatusCode != 200 {
		t.Fatalf("an agent, directly: %d", res.StatusCode)
	}
	for _, mark := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "Forwarded", "Via", "X-Real-Ip", "Cf-Connecting-Ip", "Cf-Ray", "True-Client-Ip", "Ngrok-Trace-Id", "Tailscale-User-Login"} {
		for _, path := range []string{"/", "/static/app.js", "/api/boot", "/api/admin", "/admin"} {
			res := s.send(s.in, "GET", path, "", map[string]string{mark: "203.0.113.9"})
			raw, _ := io.ReadAll(res.Body)
			if res.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "tunnel") {
				t.Errorf("GET %s with %s: %d", path, mark, res.StatusCode)
			}
		}
		with := map[string]string{mark: "203.0.113.9"}
		for k, v := range agent {
			with[k] = v
		}
		if res := s.send(s.out, "POST", "/mcp", ping, with); res.StatusCode != http.StatusForbidden {
			t.Errorf("an agent's request with %s: %d", mark, res.StatusCode)
		}
		if res := s.send(s.out, "POST", "/api/signin", `{"code":"`+s.srv.Code()+`"}`, with); res.StatusCode != http.StatusForbidden {
			t.Errorf("signing in with %s: %d", mark, res.StatusCode)
		}
	}
}
