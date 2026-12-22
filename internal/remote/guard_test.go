package remote

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/mcp"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// These tests came out of the security review of the remote door (ADR-007). Each one is something
// a stranger who knows the public address could try.

// A stranger can ask to connect, from their own account at Claude or ChatGPT, as often as they
// like. The owner's screens must not let one of those be approved by mistake.
func TestAStrangersRequestCannotBeApprovedByMistake(t *testing.T) {
	r := newRig(t)
	// Nine requests from a stranger, each named like the owner's own app.
	stranger := r.register(claudeReturn)
	type started struct{ wait, cookie, code string }
	var decoys []started
	for i := 0; i < maxWaiting-1; i++ {
		wait, cookie := r.start(stranger, claudeReturn)
		decoys = append(decoys, started{wait, cookie, r.codeOn(wait, cookie)})
	}
	// Then the owner's own.
	mine := r.register(claudeReturn)
	wait, cookie := r.start(mine, claudeReturn)
	code := r.codeOn(wait, cookie)

	// The owner's screens list all ten, and show no code for any of them.
	list := r.door.Waiting()
	raw, _ := json.Marshal(list)
	if len(list) != maxWaiting {
		t.Fatalf("waiting: %d", len(list))
	}
	seen := map[string]bool{code: true}
	for _, d := range append(decoys, started{code: code}) {
		if strings.Contains(string(raw), d.code) || strings.Contains(string(raw), strings.ReplaceAll(d.code, "-", "")) {
			t.Fatal("the owner's screens are told a request's code")
		}
		seen[d.code] = true
	}
	if len(seen) != maxWaiting {
		t.Fatalf("two waiting requests share a code: %d codes for %d requests", len(seen), maxWaiting)
	}
	// What the screens call a request opens nothing at the remote port.
	for _, w := range list {
		if got := r.get(pathWait+"?r="+url.QueryEscape(w.ID), map[string]string{"Cookie": cookie}); got.status != 410 {
			t.Fatalf("the screens' name for a request worked as its id: %d", got.status)
		}
		if _, err := r.door.Approve(r.ctx, w.ID, core.ScopeRead); !errors.Is(err, ErrWrongCode) {
			t.Fatalf("a request was approved by its place in the list: %v", err)
		}
	}

	// A code that is wrong, empty or half typed approves nothing and uses nothing up.
	for _, typed := range []string{"", "AAA-AAA", code[:3], code + "A", "-", strings.Repeat("A", 500)} {
		if typed == code {
			continue
		}
		if _, err := r.door.Approve(r.ctx, typed, core.ScopeRead); !errors.Is(err, ErrWrongCode) || !errors.Is(err, core.ErrInvalid) {
			t.Fatalf("the code %q: %v", typed, err)
		}
	}
	if n := len(r.door.Waiting()); n != maxWaiting {
		t.Fatalf("wrong codes used up requests: %d left", n)
	}
	if grants, _ := r.svc.RemoteGrants(r.ctx); len(grants) != 0 {
		t.Fatalf("wrong codes made connections: %+v", grants)
	}

	// The owner types their own code, the way a person types: small letters, a space, no dash.
	typed := " " + strings.ToLower(code[:3]) + " " + strings.ToLower(code[4:]) + " "
	grant, err := r.door.Approve(r.ctx, typed, core.ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	// It cannot be approved twice.
	if _, err := r.door.Approve(r.ctx, code, core.ScopeRead); !errors.Is(err, ErrWrongCode) {
		t.Fatalf("approving the same request again: %v", err)
	}
	// Only the owner's browser is sent on. Every stranger's is still waiting, with nothing.
	if got := r.get(wait, map[string]string{"Cookie": cookie}); got.status != 303 || got.at().Query().Get("code") == "" {
		t.Fatalf("the owner's browser after approval: %d", got.status)
	}
	for _, d := range decoys {
		if got := r.get(d.wait, map[string]string{"Cookie": d.cookie}); got.status != 200 || got.header.Get("Location") != "" {
			t.Fatalf("a stranger's browser after the owner approved their own: %d %q", got.status, got.header.Get("Location"))
		}
	}
	if grants, _ := r.svc.RemoteGrants(r.ctx); len(grants) != 1 || grants[0].ID != grant.ID {
		t.Fatalf("connections: %+v", grants)
	}
}

// Every caller arrives through the tunnel, so a limit on an address is a limit for everybody.
// Junk must not use one up and shut a real app out.
func TestJunkDoesNotShutARealAppOut(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	code := r.get(wait, map[string]string{"Cookie": cookie}).at().Query().Get("code")

	// The owner is connecting a second app, and meanwhile a stranger hammers the token address and
	// the registration address with junk.
	r.open()
	for i := 0; i < 300; i++ {
		if got := r.form(pathToken, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"junk"}}); got.status == 429 {
			t.Fatalf("junk request %d at the token address was counted", i)
		}
		for _, junk := range []string{`{"client_name":"x","redirect_uris":["https://evil.example.com/cb"]}`, `{}`, `{"redirect_uris":[]}`, `not json`} {
			if got := r.do("POST", pathRegister, map[string]string{"Content-Type": "application/json"}, junk); got.status != 400 {
				t.Fatalf("junk registration %d, %s: %d", i, junk, got.status)
			}
		}
	}
	// The approved app still collects its tokens, renews them, and a new app can still introduce itself.
	got := r.form(pathToken, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "client_id": {clientID}, "redirect_uri": {claudeReturn}})
	if got.status != 200 {
		t.Fatalf("the approved app after the junk: %d %s", got.status, got.body)
	}
	again := r.form(pathToken, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {got.json["refresh_token"].(string)}, "client_id": {clientID}})
	if again.status != 200 {
		t.Fatalf("renewing after the junk: %d %s", again.status, again.body)
	}
	r.register(gptReturn)
	if grants := mustGrants(t, r); len(grants) != 1 || grants[0].EndedAt != 0 {
		t.Fatalf("the connection: %+v", grants)
	}
}

// A connection that can no longer work must not stay on the owner's list as a working one.
func TestDeadConnectionsAreEnded(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)

	// Approved, and then rolly is stopped before the app collects. The new door has forgotten the
	// sign-in, so nothing would ever end the connection it made.
	wait, cookie := r.start(clientID, claudeReturn)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	restarted := New(r.svc, mcp.New(r.svc, "test", r.log), r.svc.Now, r.log)
	restarted.Tidy(r.ctx)
	if g := mustGrants(t, r); len(g) != 1 || g[0].EndedAt != 0 {
		t.Fatalf("a connection approved a moment ago was ended: %+v", g)
	}
	*r.clock = r.clock.Add(11 * time.Minute)
	restarted.Tidy(r.ctx)
	if g := mustGrants(t, r); len(g) != 1 || g[0].EndedAt == 0 || !strings.Contains(g[0].EndedWhy, "never finished") {
		t.Fatalf("a connection nobody collected, after a restart: %+v", g)
	}

	// The caller hangs up while the door is tidying. The connection is ended all the same.
	r.open()
	wait, cookie = r.start(clientID, claudeReturn)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	*r.clock = r.clock.Add(codeLife + time.Second)
	gone, hangUp := context.WithCancel(r.ctx)
	hangUp()
	r.door.sweep(gone)
	for _, g := range mustGrants(t, r) {
		if g.EndedAt == 0 {
			t.Fatalf("a caller that hung up left a connection open: %+v", g)
		}
	}

	// Connected, used, then left alone for 31 days: it is ended, and says why.
	_, tokens := r.connect(gptReturn, core.ScopeRead)
	if got := r.mcp(tokens["access_token"].(string), rpc("tools/list", nil), nil); got.status != 200 {
		t.Fatalf("a fresh token: %d", got.status)
	}
	*r.clock = r.clock.Add(31 * 24 * time.Hour)
	r.get(pathServerMeta, nil) // any request tidies up
	open := 0
	for _, g := range mustGrants(t, r) {
		if g.EndedAt == 0 {
			open++
		}
		if g.Site == "chatgpt.com" && !strings.Contains(g.EndedWhy, "30 days") {
			t.Fatalf("a connection left for 31 days: %+v", g)
		}
	}
	if open != 0 {
		t.Fatalf("%d connections still listed as working", open)
	}
}

// What a real app may do a little differently from the tests above, without being turned away.
func TestSmallDifferencesBetweenApps(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	// The app names this door with a slash on the end.
	if got := r.get(ask(clientID, claudeReturn, map[string]string{"resource": public + "/mcp/"}), nil); got.status != 303 || !strings.HasPrefix(got.header.Get("Location"), pathWait) {
		t.Fatalf("a resource with a trailing slash: %d %q", got.status, got.header.Get("Location"))
	}
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	code := r.get(wait, map[string]string{"Cookie": cookie}).at().Query().Get("code")
	// The newer rules leave the return address out of the swap. The proof is still checked.
	swap := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {clientID}, "resource": {public + "/mcp/"}}
	swap.Set("code_verifier", "another-verifier-made-up-for-this-test-0123456789")
	if got := r.form(pathToken, swap); got.status != 400 {
		t.Fatalf("a swap with no return address and the wrong proof: %d", got.status)
	}
	swap.Set("code_verifier", verifier)
	got := r.form(pathToken, swap)
	if got.status != 200 {
		t.Fatalf("a swap with no return address: %d %s", got.status, got.body)
	}
	access := got.json["access_token"].(string)
	// The word before the token, in any case.
	for _, word := range []string{"Bearer", "bearer", "BEARER"} {
		head := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": word + " " + access}
		if got := r.do("POST", core.RemotePath, head, rpc("tools/list", nil)); got.status != 200 {
			t.Errorf("%s: %d %s", word, got.status, got.body)
		}
	}
	for _, bad := range []string{access, "Basic " + access, "Bearer", "Bearer" + access} {
		head := map[string]string{"Content-Type": "application/json", "Authorization": bad}
		if got := r.do("POST", core.RemotePath, head, rpc("tools/list", nil)); got.status != 401 {
			t.Errorf("an Authorization of another shape was taken: %d", got.status)
		}
	}
}

// The checks on time, tried without the tidy-up that usually runs first and hides them.
func TestTimeLimitsHoldWithoutTheTidyUp(t *testing.T) {
	r := newRig(t)
	clientID := r.register(claudeReturn)
	wait, cookie := r.start(clientID, claudeReturn)
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatal(err)
	}
	code := r.get(wait, map[string]string{"Cookie": cookie}).at().Query().Get("code")
	*r.clock = r.clock.Add(codeLife + time.Second)
	if _, err := r.door.swapCode(r.ctx, clientID, code, verifier, claudeReturn, true); !errors.Is(err, core.ErrNotAllowed) {
		t.Fatalf("a one-time code after its minute: %v", err)
	}
	if grants := mustGrants(t, r); len(grants) != 1 {
		t.Fatalf("connections: %+v", grants)
	}
	if list, _ := r.svc.RemoteGrants(r.ctx); list[0].LastUsedAt != 0 {
		t.Fatal("a late code was given tokens")
	}
}

// The answers every page and file carries.
func TestTheRemoteDoorsHeaders(t *testing.T) {
	r := newRig(t)
	for _, path := range []string{pathServerMeta, pathResourceMeta, pathStyle, pathWait, "/nothing"} {
		got := r.get(path, nil)
		h := got.header
		csp := h.Get("Content-Security-Policy")
		if h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: headers %v", path, h)
		}
		for _, part := range []string{"default-src 'none'", "frame-ancestors 'none'", "base-uri 'none'", "form-action 'none'"} {
			if !strings.Contains(csp, part) {
				t.Errorf("%s: the content rules lack %q", path, part)
			}
		}
		if h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: the door lets other sites read its answers", path)
		}
	}
	// A browser asks first before a page on another site may call with a token. The door says no.
	if got := r.do("OPTIONS", core.RemotePath, map[string]string{"Origin": "https://claude.ai", "Access-Control-Request-Method": "POST"}, ""); got.status != 405 || got.header.Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("the question a browser asks first: %d", got.status)
	}
}

// The owner approves by typing a code, so two waiting sign-ins must never be given the same one.
func TestTwoWaitingSignInsNeverShareACode(t *testing.T) {
	r := newRig(t)
	// The code maker is rigged to repeat itself three times before it moves on.
	made := []string{"AAA-AAA", "AAA-AAA", "AAA-AAA", "AAA-AAA", "BBB-BBB"}
	r.door.newCode = func() (string, error) {
		next := made[0]
		if len(made) > 1 {
			made = made[1:]
		}
		return next, nil
	}
	clientID := r.register(claudeReturn)
	wait1, cookie1 := r.start(clientID, claudeReturn)
	wait2, cookie2 := r.start(clientID, claudeReturn)
	first, second := r.codeOn(wait1, cookie1), r.codeOn(wait2, cookie2)
	if first != "AAA-AAA" || second != "BBB-BBB" {
		t.Fatalf("the two codes: %q and %q", first, second)
	}
	// With no code left to give, a third sign-in is turned away, not given a taken one.
	got := r.get(ask(clientID, claudeReturn, nil), nil)
	if q := got.at().Query(); got.status != 303 || q.Get("error") != "server_error" || len(r.door.Waiting()) != 2 {
		t.Fatalf("a sign-in with no code free: %d %q", got.status, got.header.Get("Location"))
	}
}

// The door takes a new app, and starts a sign-in, only in the ten minutes after the owner presses
// "Connect an app". At every other time a stranger who knows the address can start nothing.
func TestNewAppsAreTakenOnlyWhenTheOwnerAsks(t *testing.T) {
	r := newRig(t)
	st, err := r.svc.Remote(r.ctx)
	if err != nil {
		t.Fatal(err)
	}
	asJSON := map[string]string{"Content-Type": "application/json"}
	intro := `{"client_name":"A chat app","redirect_uris":["` + claudeReturn + `"]}`
	closed := func(when string, clientID string, waiting int) {
		t.Helper()
		if until := r.door.TakingNewUntil(st); !until.IsZero() {
			t.Fatalf("%s: new apps are taken until %s", when, until)
		}
		// More tries than any limit allows: a refusal must record nothing and count nothing.
		for i := 0; i < 60; i++ {
			if got := r.do("POST", pathRegister, asJSON, intro); got.status != 403 || got.json["client_id"] != nil || got.json["error"] != "access_denied" {
				t.Fatalf("%s: an app introducing itself: %d %s", when, got.status, got.body)
			}
			got := r.get(ask(clientID, claudeReturn, nil), nil)
			if got.status != 403 || got.header.Get("Location") != "" || got.header.Get("Set-Cookie") != "" || !strings.Contains(got.body, "Connect an app") {
				t.Fatalf("%s: starting a sign-in: %d %q %q", when, got.status, got.header.Get("Location"), got.header.Get("Set-Cookie"))
			}
		}
		if w := r.door.Waiting(); len(w) != waiting {
			t.Fatalf("%s: sign-ins waiting: %+v", when, w)
		}
	}

	// A door that has only just started takes none, whatever was so before.
	fresh := New(r.svc, mcp.New(r.svc, "test", r.log), r.svc.Now, r.log)
	if until := fresh.TakingNewUntil(st); !until.IsZero() {
		t.Fatalf("a door that just started takes new apps until %s", until)
	}

	// The owner connects an app. Approving it ends the time: one press is for one app.
	clientID, tokens := r.connect(claudeReturn, core.ScopeRead)
	closed("after an approval", clientID, 0)

	// The app that was approved is not touched: it looks people up, renews, and finds the door.
	if got := r.mcp(tokens["access_token"].(string), rpc("tools/list", nil), nil); got.status != 200 {
		t.Fatalf("an approved app while no new app is taken: %d", got.status)
	}
	renewed := r.form(pathToken, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens["refresh_token"].(string)}, "client_id": {clientID}})
	if renewed.status != 200 {
		t.Fatalf("a renewal while no new app is taken: %d %s", renewed.status, renewed.body)
	}
	for _, path := range []string{pathResourceMeta, pathServerMeta} {
		if got := r.get(path, nil); got.status != 200 {
			t.Fatalf("GET %s while no new app is taken: %d", path, got.status)
		}
	}
	// Nothing on the remote port can open the time: only the set-up screens can.
	if got := r.do("POST", "/api/admin/remote/connect", asJSON, `{"open":true}`); got.status != 404 {
		t.Fatalf("the remote port answered the set-up screens' address: %d", got.status)
	}
	closed("after the remote port was asked", clientID, 0)

	// The owner presses the button: for ten minutes, and no longer, the door takes new apps. All
	// those refusals used up none of the limits.
	r.open()
	if got := r.do("POST", pathRegister, asJSON, intro); got.status != 201 {
		t.Fatalf("an app introducing itself after the owner asked: %d %s", got.status, got.body)
	}
	*r.clock = r.clock.Add(connectLife - time.Second)
	second := r.register(gptReturn)
	wait, cookie := r.start(second, gptReturn)
	*r.clock = r.clock.Add(2 * time.Second)
	closed("after ten minutes", second, 1)

	// A sign-in that started inside the ten minutes can still be approved and collected after them.
	if _, err := r.door.Approve(r.ctx, r.codeOn(wait, cookie), core.ScopeRead); err != nil {
		t.Fatalf("approving a sign-in that started in time: %v", err)
	}
	done := r.get(wait, map[string]string{"Cookie": cookie})
	swap := r.form(pathToken, url.Values{"grant_type": {"authorization_code"}, "code": {done.at().Query().Get("code")}, "code_verifier": {verifier}, "client_id": {second}})
	if swap.status != 200 {
		t.Fatalf("collecting tokens for a sign-in that started in time: %d %s", swap.status, swap.body)
	}

	// A change of public address ends the time, and changing it back does not bring it back.
	r.open()
	moved := map[string]string{meta.SettingRemoteAddress: "https://elsewhere.example.com", meta.SettingRemoteOn: "1"}
	if err := r.svc.SetSettings(r.ctx, core.Owner, moved); err != nil {
		t.Fatal(err)
	}
	if got := r.do("POST", pathRegister, asJSON, intro); got.status != 403 {
		t.Fatalf("an app introducing itself after the address changed: %d", got.status)
	}
	r.turn(true)
	closed("after the address changed and changed back", second, 0)

	// The owner can take it back early, and cannot ask at all while the door is off.
	r.open()
	r.door.StopTakingNew()
	closed("after the owner stopped it", second, 0)
	if _, err := r.door.TakeNew(r.ctx); err != nil {
		t.Fatal(err)
	}
	r.turn(false)
	if got := r.get(pathServerMeta, nil); got.status != 404 {
		t.Fatalf("the door while it is off: %d", got.status)
	}
	if _, err := r.door.TakeNew(r.ctx); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("asking to connect an app while the door is off: %v", err)
	}
	// Switching the door off ended the time: it does not come back with the door.
	r.turn(true)
	closed("after the door was switched off and on", second, 0)
}

// A full list of apps makes room for a new one by forgetting the oldest app that has no working
// connection. A flood of introductions can therefore push out an app whose sign-in is still
// waiting. That must end as a plain refusal, never as a half-made connection.
func TestAnAppPushedOutMidSignInIsNotConnected(t *testing.T) {
	r := newRig(t)
	pushed := r.register(claudeReturn)
	wait, cookie := r.start(pushed, claudeReturn)
	code := r.codeOn(wait, cookie)
	for i := 0; i < core.MaxRemoteClients; i++ {
		if i%20 == 0 {
			*r.clock = r.clock.Add(61 * time.Second) // stay under the count of introductions a minute
		}
		r.register(gptReturn)
	}
	if _, err := r.svc.RemoteClientByID(r.ctx, pushed); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("the app that was pushed out: %v", err)
	}
	g, err := r.door.Approve(r.ctx, code, core.ScopeWrite)
	if err == nil || !errors.Is(err, core.ErrNotFound) || !strings.Contains(err.Error(), "app") {
		t.Fatalf("approving a sign-in whose app was pushed out: %+v, %v", g, err)
	}
	if list := mustGrants(t, r); len(list) != 0 {
		t.Fatalf("a connection was made for an app rolly no longer knows: %+v", list)
	}
	// Its page does not go back to the app with a code, and a second try fares no better.
	if got := r.get(wait, map[string]string{"Cookie": cookie}); got.status == 303 {
		t.Fatalf("the waiting page sent the browser on: %q", got.header.Get("Location"))
	}
	if _, err := r.door.Approve(r.ctx, code, core.ScopeRead); err == nil {
		t.Fatal("a second try was approved")
	}
	if list := mustGrants(t, r); len(list) != 0 {
		t.Fatalf("a connection was made on the second try: %+v", list)
	}
}
