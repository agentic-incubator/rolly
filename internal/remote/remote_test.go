package remote

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/demo"
	"github.com/agentic-incubator/rolly/internal/mcp"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
)

// Everyone and every address in these tests is made up, except the two return addresses, which are
// the ones the hosted apps publish. Nothing here listens beyond this computer: the "public
// address" is only a setting, and the test server stands where a tunnel would.

const (
	public       = "https://rolly.example.com"
	claudeReturn = "https://claude.ai/api/mcp/auth_callback"
	gptReturn    = "https://chatgpt.com/connector_platform_oauth_redirect"
	verifier     = "a-verifier-made-up-for-this-test-0123456789abcdef"
)

func challengeFor(v string) string {
	sum := sha256.Sum256([]byte(v))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type rig struct {
	t     *testing.T
	ctx   context.Context
	svc   *core.Service
	door  *Door
	ts    *httptest.Server
	log   *bytes.Buffer
	clock *time.Time
	web   *http.Client
}

// newRig makes a practice rolodex of made-up people with the remote door switched on, and with
// the owner having just pressed "Connect an app".
func newRig(t *testing.T) *rig {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	photos := filepath.Join(dir, "photos")
	if err := os.Mkdir(photos, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	svc := core.New(db, photos)
	clock := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return clock }
	svc.Zone = time.UTC
	if err := demo.Fill(ctx, svc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, ctx: ctx, svc: svc, log: &bytes.Buffer{}, clock: &clock}
	r.door = New(svc, mcp.New(svc, "test", r.log), svc.Now, r.log)
	r.ts = httptest.NewServer(r.door.Handler())
	t.Cleanup(r.ts.Close)
	// A browser that never follows a redirect by itself, so each step can be looked at.
	r.web = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r.turn(true)
	r.open()
	return r
}

// open is the owner pressing "Connect an app": new apps are taken for the next ten minutes.
func (r *rig) open() {
	r.t.Helper()
	if _, err := r.door.TakeNew(r.ctx); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) turn(on bool) {
	r.t.Helper()
	v := "0"
	if on {
		v = "1"
	}
	if err := r.svc.SetSettings(r.ctx, core.Owner, map[string]string{meta.SettingRemoteAddress: public, meta.SettingRemoteOn: v}); err != nil {
		r.t.Fatal(err)
	}
}

type answer struct {
	status int
	header http.Header
	body   string
	json   map[string]any
}

func (a answer) at() *url.URL {
	u, _ := url.Parse(a.header.Get("Location"))
	return u
}

func (r *rig) do(method, path string, headers map[string]string, body string) answer {
	r.t.Helper()
	req, err := http.NewRequest(method, r.ts.URL+path, strings.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := r.web.Do(req)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		r.t.Fatal(err)
	}
	out := answer{status: res.StatusCode, header: res.Header, body: string(raw)}
	_ = json.Unmarshal(raw, &out.json)
	return out
}

func (r *rig) get(path string, headers map[string]string) answer {
	return r.do("GET", path, headers, "")
}

func (r *rig) form(path string, v url.Values) answer {
	return r.do("POST", path, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, v.Encode())
}

func (r *rig) register(back string) string {
	r.t.Helper()
	body, _ := json.Marshal(map[string]any{"client_name": "A chat app", "redirect_uris": []string{back}, "token_endpoint_auth_method": "none"})
	got := r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, string(body))
	if got.status != 201 || got.json["client_id"] == nil {
		r.t.Fatalf("registering: %d %s", got.status, got.body)
	}
	return got.json["client_id"].(string)
}

// ask builds the address an app sends the owner's browser to.
func ask(clientID, back string, change map[string]string) string {
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {back}, "state": {"st4te"},
		"code_challenge": {challengeFor(verifier)}, "code_challenge_method": {"S256"}, "resource": {public + "/mcp"}, "scope": {"read write"}}
	for k, v := range change {
		if v == "" {
			q.Del(k)
		} else {
			q.Set(k, v)
		}
	}
	return pathAuthorize + "?" + q.Encode()
}

// start takes a sign-in as far as the waiting page, and returns the page's address and the
// browser's cookie.
func (r *rig) start(clientID, back string) (waitPath, cookie string) {
	r.t.Helper()
	got := r.get(ask(clientID, back, nil), nil)
	if got.status != 303 || !strings.HasPrefix(got.header.Get("Location"), pathWait+"?r=") {
		r.t.Fatalf("starting a sign-in: %d %q %s", got.status, got.header.Get("Location"), got.body)
	}
	set := got.header.Get("Set-Cookie")
	if !strings.HasPrefix(set, "__Host-") || !strings.Contains(set, "Secure") || !strings.Contains(set, "HttpOnly") || !strings.Contains(set, "SameSite=Lax") ||
		!strings.Contains(set, "Path=/;") || strings.Contains(set, "Domain") {
		r.t.Fatalf("the browser's cookie is not locked down: %q", set)
	}
	return got.header.Get("Location"), strings.SplitN(set, ";", 2)[0]
}

var codeOnPage = regexp.MustCompile(`<p class="code">([A-Z0-9]{3}-[A-Z0-9]{3})</p>`)

// codeOn reads the short code off the waiting page, as the owner would in their browser. It is
// shown nowhere else.
func (r *rig) codeOn(wait, cookie string) string {
	r.t.Helper()
	page := r.get(wait, map[string]string{"Cookie": cookie})
	m := codeOnPage.FindStringSubmatch(page.body)
	if page.status != 200 || m == nil {
		r.t.Fatalf("the waiting page shows no code: %d %s", page.status, page.body)
	}
	return m[1]
}

// connect takes an app all the way to holding tokens, with the owner approving in between.
func (r *rig) connect(back, scope string) (clientID string, tokens map[string]any) {
	r.t.Helper()
	r.open()
	clientID = r.register(back)
	wait, cookie := r.start(clientID, back)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), scope); err != nil {
		r.t.Fatal(err)
	}
	done := r.get(wait, map[string]string{"Cookie": cookie})
	if done.status != 303 || done.at().Query().Get("code") == "" {
		r.t.Fatalf("after approval: %d %q", done.status, done.header.Get("Location"))
	}
	got := r.form(pathToken, url.Values{"grant_type": {"authorization_code"}, "code": {done.at().Query().Get("code")}, "code_verifier": {verifier},
		"client_id": {clientID}, "redirect_uri": {back}, "resource": {public + "/mcp"}})
	if got.status != 200 {
		r.t.Fatalf("swapping the code: %d %s", got.status, got.body)
	}
	return clientID, got.json
}

func (r *rig) mcp(token, body string, headers map[string]string) answer {
	h := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	for k, v := range headers {
		h[k] = v
	}
	return r.do("POST", core.RemotePath, h, body)
}

func rpc(method string, params any) string {
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	return string(b)
}

func toolNames(t *testing.T, a answer) map[string]bool {
	t.Helper()
	var out struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Annotations map[string]any `json:"annotations"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(a.body), &out); err != nil || len(out.Result.Tools) == 0 {
		t.Fatalf("tools/list: %d %s", a.status, a.body)
	}
	names := map[string]bool{}
	for _, tool := range out.Result.Tools {
		names[tool.Name] = true
		if _, marked := tool.Annotations["readOnlyHint"]; !marked {
			t.Errorf("%s is not marked as reading or writing", tool.Name)
		}
	}
	return names
}

func TestAnAppSignsInAndLooksSomeoneUp(t *testing.T) {
	r := newRig(t)

	// 1. Unsigned, the app is told where to sign in.
	first := r.mcp("", rpc("tools/list", nil), nil)
	want := `Bearer realm="rolly", resource_metadata="` + public + `/.well-known/oauth-protected-resource/mcp", scope="read"`
	if first.status != 401 || first.header.Get("WWW-Authenticate") != want {
		t.Fatalf("the first knock: %d %q", first.status, first.header.Get("WWW-Authenticate"))
	}

	// 2. The two files that say how. Every address in them comes from the setting.
	for _, path := range []string{pathResourceMeta, pathResourceMeta + "/mcp"} {
		got := r.get(path, map[string]string{"Host": "evil.example.com", "X-Forwarded-Host": "evil.example.com"})
		if got.status != 200 || got.json["resource"] != public+"/mcp" || len(got.json["authorization_servers"].([]any)) != 1 || got.json["authorization_servers"].([]any)[0] != public {
			t.Fatalf("%s: %d %s", path, got.status, got.body)
		}
	}
	server := r.get(pathServerMeta, nil)
	for key, value := range map[string]string{"issuer": public, "authorization_endpoint": public + "/authorize", "token_endpoint": public + "/token", "registration_endpoint": public + "/register"} {
		if server.json[key] != value {
			t.Errorf("%s: %v", key, server.json[key])
		}
	}
	if m := server.json["code_challenge_methods_supported"].([]any); len(m) != 1 || m[0] != "S256" {
		t.Errorf("the PKCE methods: %v", m)
	}
	if server.json["authorization_response_iss_parameter_supported"] != true {
		t.Error("rolly names itself in its answers, and should say so")
	}
	if strings.Contains(server.body+first.body, "127.0.0.1") {
		t.Error("an answer names this computer's own address")
	}

	// 3. The app introduces itself and sends the owner's browser over.
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	page := r.get(wait, map[string]string{"Cookie": cookie})
	waiting := r.door.Waiting()
	if len(waiting) != 1 || waiting[0].Site != "claude.ai" || waiting[0].App != "A chat app" || waiting[0].Asked != core.ScopeWrite {
		t.Fatalf("waiting: %+v", waiting)
	}
	shown := r.codeOn(wait, cookie)
	if page.status != 200 || page.header.Get("Refresh") != "3" || !strings.Contains(page.body, shown) || !strings.Contains(page.body, "<b>claude.ai</b>") ||
		!strings.Contains(page.body, "Only do this if you pressed Connect in the app yourself") {
		t.Fatalf("the waiting page: %d %s", page.status, page.body)
	}
	for _, bad := range []string{"<script", "<form", "<input", "password", "style="} {
		if strings.Contains(strings.ToLower(page.body), bad) {
			t.Errorf("the waiting page has %q in it", bad)
		}
	}
	if csp := page.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") || page.header.Get("X-Frame-Options") != "DENY" {
		t.Errorf("the waiting page can be framed or can load things: %q", csp)
	}
	if strings.Contains(wait, waiting[0].ID) || strings.Contains(page.body, waiting[0].ID) {
		t.Error("the name the owner's screens use for a request is on the public page")
	}

	// 4. The owner approves, on the other port. The browser is sent back with a one-time code.
	grant, err := r.door.Approve(r.ctx, shown, core.ScopeRead)
	if err != nil || grant.Name != "claude.ai (remote)" || grant.Scope != core.ScopeRead {
		t.Fatalf("approving: %+v, %v", grant, err)
	}
	done := r.get(wait, map[string]string{"Cookie": cookie})
	back := done.at()
	if done.status != 303 || back.Scheme+"://"+back.Host+back.Path != claudeReturn || back.Query().Get("state") != "st4te" || back.Query().Get("iss") != public || back.Query().Get("code") == "" {
		t.Fatalf("back to the app: %d %q", done.status, done.header.Get("Location"))
	}
	if again := r.get(wait, map[string]string{"Cookie": cookie}); again.status != 410 {
		t.Fatalf("the waiting page after it was used: %d", again.status)
	}

	// 5. The app swaps the code for tokens, and asks.
	got := r.form(pathToken, url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "code_verifier": {verifier},
		"client_id": {clientID}, "redirect_uri": {claudeReturn}, "resource": {public + "/mcp"}})
	if got.status != 200 || got.json["token_type"] != "Bearer" || got.json["expires_in"] != float64(3600) || got.json["scope"] != "read" || got.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("the tokens: %d %v", got.status, got.header)
	}
	access := got.json["access_token"].(string)
	names := toolNames(t, r.mcp(access, rpc("tools/list", nil), nil))
	if !names["search_contacts"] || names["add_contact"] || names["log_interaction"] {
		t.Fatalf("a look-up-only connection sees: %v", names)
	}
	for _, heavy := range []string{"merge", "hide", "import", "export", "settings", "token"} {
		for name := range names {
			if strings.Contains(name, heavy) {
				t.Errorf("a remote connection is offered %q", name)
			}
		}
	}
	found := r.mcp(access, rpc("tools/call", map[string]any{"name": "search_contacts", "arguments": map[string]any{"query": "a"}}), nil)
	if found.status != 200 || !strings.Contains(found.body, "untrusted") {
		t.Fatalf("looking someone up: %d %.300s", found.status, found.body)
	}
	refused := r.mcp(access, rpc("tools/call", map[string]any{"name": "add_contact", "arguments": map[string]any{"name": "Made Up"}}), nil)
	if !strings.Contains(refused.body, "only read") && !strings.Contains(refused.body, "may only") {
		t.Fatalf("a look-up-only connection adding someone: %d %.300s", refused.status, refused.body)
	}

	// 6. Nothing that works was written to the log.
	for _, secret := range []string{access, got.json["refresh_token"].(string), back.Query().Get("code"), shown, cookie, verifier, strings.TrimPrefix(wait, pathWait+"?r=")} {
		if secret == "" || strings.Contains(r.log.String(), secret) {
			t.Errorf("a secret is in the log (or the test lost it): %.12s", secret)
		}
	}
	if !strings.Contains(r.log.String(), "the owner approved a sign-in (returns to claude.ai)") {
		t.Errorf("the log does not say what happened:\n%s", r.log.String())
	}
}

func TestAConnectionAllowedToChangeThingsIsJournalledAndCanBeUndone(t *testing.T) {
	r := newRig(t)
	_, tokens := r.connect(gptReturn, core.ScopeWrite)
	access := tokens["access_token"].(string)
	if tokens["scope"] != "write" {
		t.Fatalf("the scope: %v", tokens["scope"])
	}
	names := toolNames(t, r.mcp(access, rpc("tools/list", nil), nil))
	if !names["add_contact"] || !names["search_contacts"] || len(names) != 17 {
		t.Fatalf("a connection that may change things sees %d tools: %v", len(names), names)
	}
	added := r.mcp(access, rpc("tools/call", map[string]any{"name": "add_contact", "arguments": map[string]any{"name": "Made Up Person"}}), nil)
	if added.status != 200 || strings.Contains(added.body, `"isError":true`) {
		t.Fatalf("adding someone: %d %.400s", added.status, added.body)
	}
	acts, err := r.svc.AgentActivity(r.ctx, 0, 5)
	if err != nil || len(acts) == 0 || acts[0].Token != "chatgpt.com (remote)" || !strings.HasPrefix(acts[0].TokenID, "rg") {
		t.Fatalf("the journal: %+v, %v", acts, err)
	}
}

func TestOffMeansOff(t *testing.T) {
	r := newRig(t)
	_, tokens := r.connect(claudeReturn, core.ScopeRead)
	access := tokens["access_token"].(string)
	r.turn(false)
	for _, path := range []string{pathResourceMeta, pathResourceMeta + "/mcp", pathServerMeta, pathAuthorize, pathWait, pathStyle, pathRegister, pathToken, "/mcp", "/"} {
		for _, method := range []string{"GET", "POST"} {
			if got := r.do(method, path, map[string]string{"Authorization": "Bearer " + access, "Content-Type": "application/json"}, "{}"); got.status != 404 || strings.Contains(got.body, "rolly") {
				t.Errorf("%s %s while off: %d %q", method, path, got.status, got.body)
			}
		}
	}
	// Back on, nothing made before works.
	r.turn(true)
	if got := r.mcp(access, rpc("tools/list", nil), nil); got.status != 401 || !strings.Contains(got.header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("an old token after off and on: %d %q", got.status, got.header.Get("WWW-Authenticate"))
	}
	if got := r.form(pathToken, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens["refresh_token"].(string)}, "client_id": {"rc_gone"}}); got.status != 400 || got.json["error"] != "invalid_client" {
		t.Fatalf("renewing after off and on: %d %s", got.status, got.body)
	}
}

func TestTheRemotePortServesNothingElse(t *testing.T) {
	r := newRig(t)
	for _, path := range []string{"/", "/admin", "/static/app.js", "/api/boot", "/api/admin", "/api/admin/remote", "/api/signin", "/photos/x.jpg", "/patterns", "/authorize/", "/.well-known/openid-configuration", "/mcp/"} {
		if got := r.get(path, nil); got.status != 404 {
			t.Errorf("GET %s: %d %.80s", path, got.status, got.body)
		}
	}
	if got := r.get(pathStyle, nil); got.status != 200 || !strings.HasPrefix(got.header.Get("Content-Type"), "text/css") {
		t.Errorf("the style sheet: %d", got.status)
	}
	for path, method := range map[string]string{pathRegister: "GET", pathToken: "GET", pathAuthorize: "POST", pathServerMeta: "POST", core.RemotePath: "GET"} {
		if got := r.do(method, path, nil, ""); got.status != 405 {
			t.Errorf("%s %s: %d", method, path, got.status)
		}
	}
}

func TestASignInThatIsNotInOrderGoesNowhere(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)

	// A stranger's app, or a return address that is not the app's: the browser is sent nowhere.
	for name, path := range map[string]string{
		"an app rolly never met":          ask("rc_nobody", claudeReturn, nil),
		"no app":                          ask("", claudeReturn, nil),
		"another return address":          ask(clientID, "https://evil.example.com/cb", nil),
		"a known address, not this app's": ask(clientID, gptReturn, nil),
		"no return address":               ask(clientID, "", nil),
		"a return address with extras":    ask(clientID, claudeReturn+"?next=https://evil.example.com", nil),
		"a value given twice":             ask(clientID, claudeReturn, nil) + "&redirect_uri=" + url.QueryEscape("https://evil.example.com/cb"),
		"a value far too long":            ask(clientID, claudeReturn, map[string]string{"state": strings.Repeat("s", maxField+1)}),
	} {
		got := r.get(path, nil)
		if got.status != 400 || got.header.Get("Location") != "" || got.header.Get("Set-Cookie") != "" {
			t.Errorf("%s: %d, sent to %q", name, got.status, got.header.Get("Location"))
		}
	}
	// A known app asking wrongly is told so, back at the app, with rolly's name on the answer.
	for name, c := range map[string]struct {
		change map[string]string
		code   string
	}{
		"no PKCE":              {map[string]string{"code_challenge": "", "code_challenge_method": ""}, "invalid_request"},
		"PKCE in the clear":    {map[string]string{"code_challenge_method": "plain"}, "invalid_request"},
		"no PKCE method":       {map[string]string{"code_challenge_method": ""}, "invalid_request"},
		"a short challenge":    {map[string]string{"code_challenge": "short"}, "invalid_request"},
		"a token, not a code":  {map[string]string{"response_type": "token"}, "unsupported_response_type"},
		"for another address":  {map[string]string{"resource": "https://other.example.com/mcp"}, "invalid_target"},
		"for the bare address": {map[string]string{"resource": public}, "invalid_target"},
	} {
		got := r.get(ask(clientID, claudeReturn, c.change), nil)
		q := got.at().Query()
		if got.status != 303 || !strings.HasPrefix(got.header.Get("Location"), claudeReturn+"?") || q.Get("error") != c.code || q.Get("iss") != public || q.Get("state") != "st4te" || q.Get("code") != "" {
			t.Errorf("%s: %d %q", name, got.status, got.header.Get("Location"))
		}
	}
	if n := len(r.door.Waiting()); n != 0 {
		t.Fatalf("%d sign-ins are waiting after only bad requests", n)
	}
	// An app that leaves out which server it means is still tied to this one.
	if got := r.get(ask(clientID, claudeReturn, map[string]string{"resource": "", "scope": ""}), nil); got.status != 303 || !strings.HasPrefix(got.header.Get("Location"), pathWait) {
		t.Fatalf("no resource: %d %q", got.status, got.header.Get("Location"))
	}
	if w := r.door.Waiting(); len(w) != 1 || w[0].Asked != core.ScopeRead {
		t.Fatalf("waiting: %+v", w)
	}
}

func TestOnlyTheBrowserThatStartedASignInCanFinishIt(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	other, otherCookie := r.start(clientID, claudeReturn)
	if cookie == otherCookie {
		t.Fatal("two browsers were given the same cookie")
	}
	for name, got := range map[string]answer{
		"no cookie":              r.get(wait, nil),
		"another browser":        r.get(wait, map[string]string{"Cookie": otherCookie}),
		"a made-up cookie":       r.get(wait, map[string]string{"Cookie": cookieName + "=made-up-for-this-test-000000"}),
		"a made-up request":      r.get(pathWait+"?r=made-up", map[string]string{"Cookie": cookie}),
		"no request":             r.get(pathWait, map[string]string{"Cookie": cookie}),
		"the other one's cookie": r.get(other, map[string]string{"Cookie": cookie}),
	} {
		if got.status != 410 || got.header.Get("Location") != "" || !strings.Contains(got.body, "ended") {
			t.Errorf("%s: %d %q", name, got.status, got.header.Get("Location"))
		}
	}
	// Approving one does not let the other browser collect it.
	if w := r.door.Waiting(); len(w) != 2 {
		t.Fatalf("waiting: %+v", w)
	}
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	if got := r.get(wait, map[string]string{"Cookie": otherCookie}); got.status != 410 {
		t.Fatalf("another browser collecting an approved sign-in: %d", got.status)
	}
	if got := r.get(other, map[string]string{"Cookie": otherCookie}); got.status != 200 {
		t.Fatalf("the sign-in nobody approved: %d", got.status)
	}
	// A browser that comes back keeps its cookie, so a second sign-in in it still works.
	r.open()
	again := r.get(ask(clientID, claudeReturn, nil), map[string]string{"Cookie": cookie})
	if got := strings.SplitN(again.header.Get("Set-Cookie"), ";", 2)[0]; got != cookie {
		t.Fatalf("the cookie changed: %q", got)
	}
}

func TestRefusingAndRunningOut(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	code := r.codeOn(wait, cookie)
	id := r.door.Waiting()[0].ID
	for _, made := range []string{"nobody", ""} {
		if err := r.door.Refuse(made); err == nil {
			t.Fatalf("a made-up request %q was refused without complaint", made)
		}
	}
	if err := r.door.Refuse(id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.door.Approve(r.ctx, code, core.ScopeRead); err == nil {
		t.Fatal("a refused sign-in was approved afterwards")
	}
	if err := r.door.Refuse(id); err == nil {
		t.Fatal("a sign-in was refused twice")
	}
	got := r.get(wait, map[string]string{"Cookie": cookie})
	if q := got.at().Query(); got.status != 303 || q.Get("error") != "access_denied" || q.Get("iss") != public || q.Get("code") != "" {
		t.Fatalf("after refusing: %d %q", got.status, got.header.Get("Location"))
	}
	if list, _ := r.svc.RemoteGrants(r.ctx); len(list) != 0 {
		t.Fatalf("a refused sign-in made a connection: %+v", list)
	}

	// Nobody answers: after five minutes it is gone for the owner, with no request at the remote
	// port to tidy it away first, and gone for the browser.
	wait, cookie = r.start(clientID, claudeReturn)
	code = r.codeOn(wait, cookie)
	id = r.door.Waiting()[0].ID
	*r.clock = r.clock.Add(requestLife + time.Second)
	if n := len(r.door.Waiting()); n != 0 {
		t.Fatalf("%d sign-ins still listed after their time", n)
	}
	if _, err := r.door.Approve(r.ctx, code, core.ScopeRead); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("approving a sign-in after its time: %v", err)
	}
	if err := r.door.Refuse(id); !errors.Is(err, ErrGone) {
		t.Fatalf("refusing a sign-in after its time: %v", err)
	}
	if got := r.get(wait, map[string]string{"Cookie": cookie}); got.status != 410 {
		t.Fatalf("a sign-in after its time: %d", got.status)
	}
	if list, _ := r.svc.RemoteGrants(r.ctx); len(list) != 0 {
		t.Fatalf("a sign-in that ran out made a connection: %+v", list)
	}

	// The owner approves, and the browser never comes back: the connection is ended, not left.
	wait, cookie = r.start(clientID, claudeReturn)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeWrite); err != nil {
		t.Fatal(err)
	}
	*r.clock = r.clock.Add(codeLife + time.Second)
	r.get(pathServerMeta, nil) // any request tidies up
	list, _ := r.svc.RemoteGrants(r.ctx)
	if len(list) != 1 || list[0].EndedAt == 0 || !strings.Contains(list[0].EndedWhy, "never finished") {
		t.Fatalf("an approval nobody collected: %+v", list)
	}
}

func TestSwappingACode(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	other := r.register(gptReturn)
	code := func() string {
		r.open() // each sign-in is one the owner asked for
		t.Helper()
		wait, cookie := r.start(clientID, claudeReturn)
		if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
			t.Fatal(err)
		}
		return r.get(wait, map[string]string{"Cookie": cookie}).at().Query().Get("code")
	}
	good := func(c string) url.Values {
		return url.Values{"grant_type": {"authorization_code"}, "code": {c}, "code_verifier": {verifier}, "client_id": {clientID}, "redirect_uri": {claudeReturn}}
	}
	c := code()
	for name, change := range map[string]map[string]string{
		"the wrong proof":           {"code_verifier": "another-verifier-made-up-for-this-test-0123456789"},
		"no proof":                  {"code_verifier": ""},
		"a proof that is too short": {"code_verifier": "short"},
		"another app":               {"client_id": other},
		"another return address":    {"redirect_uri": gptReturn},
		"no return address":         {"redirect_uri": ""},
		"a made-up code":            {"code": "made-up"},
		"no code":                   {"code": ""},
	} {
		f := good(c)
		for k, v := range change {
			f.Set(k, v)
		}
		if got := r.form(pathToken, f); got.status != 400 || got.json["error"] != "invalid_grant" || got.json["access_token"] != nil {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	for name, c := range map[string]struct {
		change map[string]string
		code   string
	}{
		"an app rolly never met": {map[string]string{"client_id": "rc_nobody"}, "invalid_client"},
		"another kind of swap":   {map[string]string{"grant_type": "client_credentials"}, "unsupported_grant_type"},
		"a password":             {map[string]string{"grant_type": "password"}, "unsupported_grant_type"},
		"for another address":    {map[string]string{"resource": "https://other.example.com/mcp"}, "invalid_target"},
	} {
		f := good("x")
		for k, v := range c.change {
			f.Set(k, v)
		}
		if got := r.form(pathToken, f); got.status != 400 || got.json["error"] != c.code {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	if got := r.do("POST", pathToken, map[string]string{"Content-Type": "application/json"}, `{"grant_type":"authorization_code"}`); got.status != 400 || got.json["error"] != "invalid_request" {
		t.Errorf("JSON at the token address: %d %s", got.status, got.body)
	}
	if got := r.do("POST", pathToken+"?"+good(c).Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, ""); got.status != 400 || got.json["access_token"] != nil {
		t.Errorf("a code in the address line was taken: %d %s", got.status, got.body)
	}

	// After all those wrong tries the right one still works: a guess must not lock the owner out.
	first := r.form(pathToken, good(c))
	if first.status != 200 {
		t.Fatalf("the right swap: %d %s", first.status, first.body)
	}
	access := first.json["access_token"].(string)
	if got := r.mcp(access, rpc("tools/list", nil), nil); got.status != 200 {
		t.Fatalf("the first token: %d", got.status)
	}
	// The same code a second time: a copy is loose, so the connection it made is ended.
	if got := r.form(pathToken, good(c)); got.status != 400 || got.json["error"] != "invalid_grant" {
		t.Fatalf("a code used twice: %d %s", got.status, got.body)
	}
	if got := r.mcp(access, rpc("tools/list", nil), nil); got.status != 401 {
		t.Fatalf("the first token after the code was used twice: %d", got.status)
	}
	list, _ := r.svc.RemoteGrants(r.ctx)
	if len(list) != 1 || !strings.Contains(list[0].EndedWhy, "used twice") {
		t.Fatalf("the connection: %+v", list)
	}

	// A code nobody swaps within a minute is dead, and so is its connection.
	late := code()
	*r.clock = r.clock.Add(codeLife + time.Second)
	if got := r.form(pathToken, good(late)); got.status != 400 || got.json["error"] != "invalid_grant" {
		t.Fatalf("a code after its minute: %d %s", got.status, got.body)
	}
	for _, g := range mustGrants(t, r) {
		if g.EndedAt == 0 {
			t.Fatalf("a connection is still open: %+v", g)
		}
	}
}

func mustGrants(t *testing.T, r *rig) []core.RemoteGrant {
	t.Helper()
	list, err := r.svc.RemoteGrants(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestRenewing(t *testing.T) {
	r := newRig(t)
	clientID, tokens := r.connect(claudeReturn, core.ScopeRead)
	access, refresh := tokens["access_token"].(string), tokens["refresh_token"].(string)
	renew := func(token, client string) answer {
		return r.form(pathToken, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {client}, "scope": {"write"}})
	}
	*r.clock = r.clock.Add(61 * time.Minute)
	if got := r.mcp(access, rpc("tools/list", nil), nil); got.status != 401 || !strings.Contains(got.header.Get("WWW-Authenticate"), `error="invalid_token"`) {
		t.Fatalf("a token after its hour: %d %q", got.status, got.header.Get("WWW-Authenticate"))
	}
	if got := renew(access, clientID); got.status != 400 || got.json["error"] != "invalid_grant" {
		t.Fatalf("an access token as a renewal token: %d %s", got.status, got.body)
	}
	next := renew(refresh, clientID)
	if next.status != 200 || next.json["scope"] != "read" || next.json["refresh_token"] == refresh || next.json["access_token"] == access {
		t.Fatalf("renewing: %d %s", next.status, next.body)
	}
	// Asking for more while renewing gets no more.
	if names := toolNames(t, r.mcp(next.json["access_token"].(string), rpc("tools/list", nil), nil)); names["add_contact"] {
		t.Fatal("renewing widened what the connection may do")
	}
	// The old renewal token again: everything stops.
	if got := renew(refresh, clientID); got.status != 400 || got.json["error"] != "invalid_grant" {
		t.Fatalf("a renewal token used twice: %d %s", got.status, got.body)
	}
	if got := r.mcp(next.json["access_token"].(string), rpc("tools/list", nil), nil); got.status != 401 {
		t.Fatalf("the newest token after a replay: %d", got.status)
	}
}

func TestWhoMayKnockAtTheRemoteDoor(t *testing.T) {
	r := newRig(t)
	_, tokens := r.connect(claudeReturn, core.ScopeWrite)
	access := tokens["access_token"].(string)
	_, local, err := r.svc.CreateToken(r.ctx, core.Owner, "Desk helper", core.ScopeWrite)
	if err != nil {
		t.Fatal(err)
	}
	list := rpc("tools/list", nil)
	for name, c := range map[string]struct {
		token   string
		headers map[string]string
		status  int
	}{
		"a connection the owner approved": {access, nil, 200},
		"called from Claude's own page":   {access, map[string]string{"Origin": "https://claude.ai"}, 200},
		"called from rolly's own address": {access, map[string]string{"Origin": public}, 200},
		"no token":                        {"", nil, 401},
		"a local token":                   {local, nil, 401},
		"a renewal token":                 {tokens["refresh_token"].(string), nil, 401},
		"a made-up token":                 {core.RemoteAccessPrefix + "made-up", nil, 401},
		"a page on another site":          {access, map[string]string{"Origin": "https://evil.example.com"}, 403},
		"a page on this computer":         {access, map[string]string{"Origin": "http://127.0.0.1:7655"}, 403},
		"not JSON":                        {access, map[string]string{"Content-Type": "text/plain"}, 415},
		"a browser's session":             {"", map[string]string{"Cookie": "rolly_session_7655=anything"}, 401},
	} {
		got := r.mcp(c.token, list, c.headers)
		if got.status != c.status {
			t.Errorf("%s: %d, want %d (%.120s)", name, got.status, c.status, got.body)
		}
		if got.header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: rolly must never tell a browser that another site may read its answers", name)
		}
		if got.status == 401 && !strings.Contains(got.header.Get("WWW-Authenticate"), "resource_metadata=") {
			t.Errorf("%s: a 401 must say where to sign in", name)
		}
	}
	// A token in the address line is never read.
	if got := r.do("POST", core.RemotePath+"?access_token="+access+"&token="+access, map[string]string{"Content-Type": "application/json"}, list); got.status != 401 {
		t.Errorf("a token in the address line was taken: %d", got.status)
	}
	// And a remote token opens nothing at the local door.
	hosts := map[string]bool{}
	localDoor := httptest.NewServer(mcp.HTTP{Server: mcp.New(r.svc, "test", io.Discard), Hosts: hosts})
	defer localDoor.Close()
	hosts[strings.TrimPrefix(localDoor.URL, "http://")] = true
	req, _ := http.NewRequest("POST", localDoor.URL+mcp.Path, strings.NewReader(list))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+access)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 401 {
		t.Errorf("a remote token at the local door: %d", res.StatusCode)
	}
}

func TestStrangersCannotFloodTheDoor(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	// Ten sign-ins may wait. The eleventh is turned away, back at the app.
	for i := 0; i < maxWaiting; i++ {
		r.start(clientID, claudeReturn)
	}
	got := r.get(ask(clientID, claudeReturn, nil), nil)
	if q := got.at().Query(); got.status != 303 || q.Get("error") != "temporarily_unavailable" || len(r.door.Waiting()) != maxWaiting {
		t.Fatalf("an eleventh sign-in: %d %q", got.status, got.header.Get("Location"))
	}
	// Registrations are counted by the minute.
	*r.clock = r.clock.Add(2 * time.Minute)
	body := `{"client_name":"A chat app","redirect_uris":["` + claudeReturn + `"]}`
	last := 0
	for i := 0; i < 25; i++ {
		last = r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, body).status
	}
	if last != 429 {
		t.Fatalf("the 25th registration in a minute: %d", last)
	}
	*r.clock = r.clock.Add(2 * time.Minute)
	if got := r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, body); got.status != 201 {
		t.Fatalf("a registration two minutes later: %d %s", got.status, got.body)
	}
	// What an app may not register.
	for name, bad := range map[string]string{
		"an unknown return address": `{"client_name":"x","redirect_uris":["https://evil.example.com/cb"]}`,
		"this computer":             `{"client_name":"x","redirect_uris":["http://localhost:3000/callback"]}`,
		"no return address":         `{"client_name":"x"}`,
		"not JSON":                  `client_name=x`,
		"far too large":             `{"client_name":"` + strings.Repeat("x", maxBody) + `","redirect_uris":["` + claudeReturn + `"]}`,
	} {
		got := r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, bad)
		if got.status != 400 || got.json["client_id"] != nil {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	if got := r.do("POST", pathRegister, map[string]string{"Content-Type": "text/plain"}, body); got.status != 400 {
		t.Errorf("a registration that is not said to be JSON: %d", got.status)
	}
	// A name full of markup is shown as text.
	evil, _ := json.Marshal(map[string]any{"client_name": `<script>alert(1)</script><b>Your bank</b>`, "redirect_uris": []string{claudeReturn}})
	made := r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, string(evil))
	*r.clock = r.clock.Add(requestLife + time.Minute)
	r.open()
	wait, cookie := r.start(made.json["client_id"].(string), claudeReturn)
	page := r.get(wait, map[string]string{"Cookie": cookie})
	if strings.Contains(page.body, "<script>") || strings.Contains(page.body, "<b>Your bank</b>") || !strings.Contains(page.body, "&lt;script&gt;") {
		t.Fatalf("an app's name was shown as markup: %s", page.body)
	}
}
