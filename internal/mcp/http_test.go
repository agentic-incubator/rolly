package mcp

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
)

// served puts the door behind a test server on this computer's own address.
func served(t *testing.T) (*door, *httptest.Server) {
	t.Helper()
	d := newDoor(t)
	hosts := map[string]bool{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		HTTP{Server: d.srv, Hosts: hosts}.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	hosts[strings.TrimPrefix(ts.URL, "http://")] = true
	return d, ts
}

type httpReply struct {
	status int
	header http.Header
	body   string
	reply  reply
}

// post sends one request to the door. A header set to "" is left out.
func post(t *testing.T, ts *httptest.Server, method, secret, body string, headers map[string]string) httpReply {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+Path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	set := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	if secret != "" {
		set["Authorization"] = "Bearer " + secret
	}
	for k, v := range headers {
		set[k] = v
	}
	for k, v := range set {
		switch {
		case v == "":
		case k == "Host":
			req.Host = v
		default:
			req.Header.Set(k, v)
		}
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	out := httpReply{status: res.StatusCode, header: res.Header, body: string(raw)}
	_ = json.Unmarshal(raw, &out.reply)
	return out
}

func modernHeaders(method, name string) map[string]string {
	h := map[string]string{"MCP-Protocol-Version": ModernVersion, "Mcp-Method": method}
	if name != "" {
		h["Mcp-Name"] = name
	}
	return h
}

func TestTheHTTPDoorChecksWhoIsKnocking(t *testing.T) {
	d, ts := served(t)
	ping := legacy(1, "ping", nil)
	own := ts.URL

	for name, c := range map[string]struct {
		method, secret, body string
		headers              map[string]string
		status               int
		says                 string
	}{
		"no token":                 {"POST", "", ping, nil, 401, "needs a token"},
		"a token rolly never made": {"POST", "rolly_made-up-for-this-test", ping, nil, 401, "needs a token"},
		"not a bearer token":       {"POST", "", ping, map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte("a:b"))}, 401, "needs a token"},
		"a browser's session":      {"POST", "", ping, map[string]string{"Cookie": "rolly_session_7655=anything"}, 401, "needs a token"},
		"the token in the address": {"POST", "", ping, nil, 401, "needs a token"},
		"another host's name":      {"POST", d.write, ping, map[string]string{"Host": "rolly.example.com"}, 403, "own address"},
		"a page on another site":   {"POST", d.write, ping, map[string]string{"Origin": "https://example.com"}, 403, "another site"},
		"a page on another port":   {"POST", d.write, ping, map[string]string{"Origin": "http://127.0.0.1:1"}, 403, "another site"},
		"a cross-site fetch":       {"POST", d.write, ping, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403, "another site"},
		"a same-site fetch":        {"POST", d.write, ping, map[string]string{"Sec-Fetch-Site": "same-site"}, 403, "another site"},
		"GET":                      {"GET", d.write, "", nil, 405, "POST"},
		"DELETE":                   {"DELETE", d.write, "", nil, 405, "POST"},
		"a browser's preflight":    {"OPTIONS", "", "", map[string]string{"Origin": own, "Access-Control-Request-Method": "POST"}, 405, "POST"},
		"a form":                   {"POST", d.write, ping, map[string]string{"Content-Type": "text/plain"}, 415, "JSON"},
		"no content type":          {"POST", d.write, ping, map[string]string{"Content-Type": ""}, 415, "JSON"},
		"too much":                 {"POST", d.write, `{"pad":"` + strings.Repeat("x", MaxMessageBytes) + `"}`, nil, 413, "too large"},
	} {
		got := post(t, ts, c.method, c.secret, c.body, c.headers)
		if got.status != c.status || !strings.Contains(got.body, c.says) {
			t.Errorf("%s: status %d, want %d; body %q should say %q", name, got.status, c.status, got.body, c.says)
		}
		if got.header.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s: rolly must never tell a browser that another site may read its answers", name)
		}
		if got.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: answers must not be kept by anything in between", name)
		}
	}
	if got := post(t, ts, "POST", "", ping, nil); got.header.Get("WWW-Authenticate") != `Bearer realm="rolly"` {
		t.Errorf("a 401 should say how to sign in: %q", got.header.Get("WWW-Authenticate"))
	}
	if got := post(t, ts, "GET", d.write, "", nil); got.header.Get("Allow") != "POST" {
		t.Errorf("a 405 should say what is allowed: %q", got.header.Get("Allow"))
	}
	// A token in the address is never read, so it cannot end up in a log or a browser's history.
	req, _ := http.NewRequest("POST", ts.URL+Path+"?token="+d.write+"&access_token="+d.write, strings.NewReader(ping))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 401 {
		t.Errorf("a token in the address must not work: %d", res.StatusCode)
	}

	// The right token, from a program (no Origin) or from rolly's own address, is let in.
	for name, headers := range map[string]map[string]string{"a program": nil, "rolly's own origin": {"Origin": own, "Sec-Fetch-Site": "same-origin"}} {
		if got := post(t, ts, "POST", d.write, ping, headers); got.status != 200 || got.reply.Error != nil {
			t.Errorf("%s with a good token: %d %s", name, got.status, got.body)
		}
	}
	if got := post(t, ts, "POST", d.read, ping, nil); got.status != 200 {
		t.Errorf("a reading token may connect: %d", got.status)
	}
	if err := d.svc.RevokeToken(d.ctx, core.Owner, d.writer.ID); err != nil {
		t.Fatal(err)
	}
	if got := post(t, ts, "POST", d.write, ping, nil); got.status != 401 {
		t.Errorf("a revoked token: %d", got.status)
	}
	for _, secret := range []string{d.write, d.read} {
		if strings.Contains(d.log.String(), secret) {
			t.Error("a token's secret reached the log")
		}
	}
}

func TestTheHandshakeStyleOverHTTP(t *testing.T) {
	d, ts := served(t)
	init := post(t, ts, "POST", d.write, legacy(1, "initialize", map[string]any{"protocolVersion": LatestLegacy}), nil)
	if init.status != 200 || init.reply.Result["protocolVersion"] != LatestLegacy || !strings.HasPrefix(init.header.Get("Content-Type"), "application/json") {
		t.Fatalf("initialize: %d %s", init.status, init.body)
	}
	// Nothing is kept between requests, so no session id is handed out.
	if init.header.Get("Mcp-Session-Id") != "" {
		t.Error("the door should not hand out a session id")
	}
	note := post(t, ts, "POST", d.write, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, map[string]string{"MCP-Protocol-Version": LatestLegacy})
	if note.status != 202 || note.body != "" {
		t.Errorf("a notification: %d %q", note.status, note.body)
	}
	if got := post(t, ts, "POST", d.write, `{"jsonrpc":"2.0","id":1,"result":{}}`, nil); got.status != 202 || got.body != "" {
		t.Errorf("a reply from the client: %d %q", got.status, got.body)
	}
	for version, annotated := range map[string]bool{LatestLegacy: true, "2025-06-18": true, "2024-11-05": false, "": true} {
		list := post(t, ts, "POST", d.write, legacy(2, "tools/list", nil), map[string]string{"MCP-Protocol-Version": version})
		if list.status != 200 || len(toolNames(t, list.reply)) != 17 {
			t.Fatalf("tools/list as %q: %d %s", version, list.status, list.body)
		}
		if _, has := toolEntry(t, list.reply, "get_contact")["annotations"]; has != annotated {
			t.Errorf("as %q: annotations present = %v", version, has)
		}
	}
	call := post(t, ts, "POST", d.write, callLine(3, "search_contacts", map[string]any{"query": "ada"}), map[string]string{"MCP-Protocol-Version": LatestLegacy})
	if text, isError := resultText(t, call.reply); call.status != 200 || isError || !strings.Contains(text, "Ada Example") {
		t.Errorf("tools/call: %d %s", call.status, call.body)
	}
	if got := post(t, ts, "POST", d.write, legacy(4, "tools/list", nil), map[string]string{"MCP-Protocol-Version": "1999-01-01"}); got.status != 400 || got.reply.Error.Code != codeUnsupportedVersion {
		t.Errorf("a version rolly does not speak: %d %s", got.status, got.body)
	}
	for body, code := range map[string]int{`not json`: codeParse, `[1,2]`: codeInvalidRequest, ``: codeInvalidRequest, `{"jsonrpc":"2.0","id":1}`: codeInvalidRequest} {
		if got := post(t, ts, "POST", d.write, body, nil); got.status != 400 || got.reply.Error == nil || got.reply.Error.Code != code {
			t.Errorf("the body %q: %d %s", body, got.status, got.body)
		}
	}
	// A tool that was refused is still a 200: the answer says why.
	if got := post(t, ts, "POST", d.write, callLine(5, "get_contact", map[string]any{"contact_id": "nobody"}), nil); got.status != 200 || got.reply.Result["isError"] != true {
		t.Errorf("a refused tool: %d %s", got.status, got.body)
	}
}

func TestTheStatelessStyleOverHTTP(t *testing.T) {
	d, ts := served(t)
	discover := modern(1, "server/discover", nil)
	list := modern(2, "tools/list", nil)
	call := modern(3, "tools/call", map[string]any{"name": "search_contacts", "arguments": map[string]any{"query": "ada"}})

	if got := post(t, ts, "POST", d.write, discover, modernHeaders("server/discover", "")); got.status != 200 || got.reply.Result["resultType"] != "complete" {
		t.Fatalf("server/discover: %d %s", got.status, got.body)
	}
	if got := post(t, ts, "POST", d.write, list, modernHeaders("tools/list", "")); got.status != 200 || len(toolNames(t, got.reply)) != 17 || got.reply.Result["cacheScope"] != "private" {
		t.Fatalf("tools/list: %d %s", got.status, got.body)
	}
	for name, mcpName := range map[string]string{"plain": "search_contacts", "base64": "=?base64?" + base64.StdEncoding.EncodeToString([]byte("search_contacts")) + "?="} {
		got := post(t, ts, "POST", d.write, call, modernHeaders("tools/call", mcpName))
		if text, isError := resultText(t, got.reply); got.status != 200 || isError || !strings.Contains(text, "Ada Example") {
			t.Errorf("tools/call with a %s name header: %d %s", name, got.status, got.body)
		}
	}
	if got := post(t, ts, "POST", d.write, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"_meta":{}}}`, nil); got.status != 202 {
		t.Errorf("a notification: %d", got.status)
	}

	without := func(h map[string]string, key string) map[string]string { h[key] = ""; return h }
	with := func(h map[string]string, key, value string) map[string]string { h[key] = value; return h }
	for name, c := range map[string]struct {
		body    string
		headers map[string]string
	}{
		"no version header":       {list, without(modernHeaders("tools/list", ""), "MCP-Protocol-Version")},
		"a different version":     {list, with(modernHeaders("tools/list", ""), "MCP-Protocol-Version", LatestLegacy)},
		"no method header":        {list, without(modernHeaders("tools/list", ""), "Mcp-Method")},
		"a different method":      {list, modernHeaders("tools/call", "")},
		"no name header":          {call, modernHeaders("tools/call", "")},
		"a different name":        {call, modernHeaders("tools/call", "add_note")},
		"the header but no _meta": {legacy(4, "tools/list", nil), modernHeaders("tools/list", "")},
		"initialize, said modern": {legacy(5, "ping", nil), modernHeaders("ping", "")},
	} {
		got := post(t, ts, "POST", d.write, c.body, c.headers)
		if got.status != 400 || got.reply.Error == nil || got.reply.Error.Code != codeHeaderMismatch || !strings.HasPrefix(got.reply.Error.Message, "Header mismatch") {
			t.Errorf("%s: %d %s", name, got.status, got.body)
		}
	}
	future := legacy(6, "tools/list", map[string]any{"_meta": modernMeta("2030-01-01")})
	if got := post(t, ts, "POST", d.write, future, with(modernHeaders("tools/list", ""), "MCP-Protocol-Version", "2030-01-01")); got.status != 400 || got.reply.Error.Code != codeUnsupportedVersion {
		t.Errorf("a version from the future: %d %s", got.status, got.body)
	}
	if got := post(t, ts, "POST", d.write, modern(7, "ping", nil), modernHeaders("ping", "")); got.status != 404 || got.reply.Error.Code != codeMethodNotFound {
		t.Errorf("a method this revision does not have: %d %s", got.status, got.body)
	}
	if got := post(t, ts, "POST", d.write, modern(8, "tools/call", map[string]any{"name": "no_such", "arguments": map[string]any{}}), modernHeaders("tools/call", "no_such")); got.reply.Error == nil || got.reply.Error.Code != codeInvalidParams {
		t.Errorf("an unknown tool: %d %s", got.status, got.body)
	}
}
