package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/datadir"
	"github.com/agentic-incubator/rolly/internal/store"
)

// makeToken makes a token in a practice rolodex, the way the set-up screens do.
func makeToken(t *testing.T, dir, name, scope string) (core.Token, string) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	tok, secret, err := core.New(db, filepath.Join(dir, "photos")).CreateToken(ctx, core.Owner, name, scope)
	if err != nil {
		t.Fatal(err)
	}
	return tok, secret
}

// mcp runs `rolly mcp` with a token in its environment and lines on its standard input.
func (w *world) mcp(secret, input string, args ...string) (stdout, stderr string, code int) {
	w.t.Helper()
	old := stdin
	stdin = strings.NewReader(input)
	defer func() { stdin = old }()
	env := datadir.Env{Home: w.env.Home, Cwd: w.env.Cwd, Getenv: func(k string) string {
		if k == tokenEnv {
			return secret
		}
		return w.env.Getenv(k)
	}}
	var out, errOut bytes.Buffer
	code = run(context.Background(), append([]string{"mcp"}, args...), &out, &errOut, env)
	return out.String(), errOut.String(), code
}

func TestMCPSpeaksOnlyTheProtocolOnStandardOutput(t *testing.T) {
	w := newWorld(t)
	w.ok("demo", "practice")
	dir := filepath.Join(w.cwd, "practice")
	_, secret := makeToken(t, dir, "Desk helper", core.ScopeWrite)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_contacts","arguments":{"query":"ada"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"log_interaction","arguments":{"contact_id":"d01","text":"Checked in about the launch","type":"email"}}}`,
	}, "\n") + "\n"
	out, errOut, code := w.mcp(secret, input, "--data-dir", dir)
	if code != exitOK {
		t.Fatalf("rolly mcp: exit %d\n%s", code, errOut)
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("three requests should get three lines, got %d:\n%s", len(lines), out)
	}
	for i, line := range lines {
		var msg struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      int             `json:"id"`
			Result  json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &msg); err != nil || msg.JSONRPC != "2.0" || msg.ID != i+1 || msg.Result == nil {
			t.Errorf("line %d of standard output is not the reply to request %d: %q", i+1, i+1, line)
		}
	}
	wantAll(t, lines[0], `"protocolVersion":"2025-11-25"`, `"name":"rolly"`)
	wantAll(t, lines[1], "Ada Example", "ROLLY_DATA")
	wantAll(t, lines[2], `\"changed\": true`)
	// What a person needs to know goes to standard error, without the secret or anyone's details.
	wantAll(t, errOut, `ready for the token "Desk helper"`, "read and make changes", dir)
	for _, private := range []string{secret, "Ada", "launch"} {
		if strings.Contains(errOut, private) || (private == secret && strings.Contains(out, private)) {
			t.Errorf("%q was printed", private)
		}
	}
	// The change is in the rolodex, under the token's name.
	wantAll(t, w.ok("show", "--data-dir", dir, "d01"), "Checked in about the launch")
}

func TestMCPWillNotStartWithoutAWorkingToken(t *testing.T) {
	w := newWorld(t)
	w.ok("demo", "practice")
	dir := filepath.Join(w.cwd, "practice")
	tok, secret := makeToken(t, dir, "Old helper", core.ScopeRead)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n"

	// A reading token starts, and says so.
	out, errOut, code := w.mcp(secret, list, "--data-dir", dir)
	if code != exitOK || strings.Contains(out, "log_interaction") || !strings.Contains(out, "search_contacts") {
		t.Errorf("a reading token: exit %d\n%s", code, out)
	}
	wantAll(t, errOut, "read only")

	for name, c := range map[string]struct{ secret, says string }{
		"no token":                 {"", "needs a token, in the setting ROLLY_TOKEN"},
		"a token rolly never made": {core.TokenPrefix + "made-up-for-this-test", "does not work"},
	} {
		out, errOut, code := w.mcp(c.secret, list, "--data-dir", dir)
		if code != exitFailure || out != "" || !strings.Contains(errOut, c.says) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", name, code, out, errOut)
		}
		if c.secret != "" && strings.Contains(errOut, c.secret) {
			t.Errorf("%s: the token was printed", name)
		}
	}
	// Revoked: it no longer starts.
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := core.New(db, filepath.Join(dir, "photos")).RevokeToken(ctx, core.Owner, tok.ID); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if out, errOut, code := w.mcp(secret, list, "--data-dir", dir); code != exitFailure || out != "" || !strings.Contains(errOut, "revoked") {
		t.Errorf("a revoked token: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	// With no rolodex to open it says so and makes nothing.
	if out, errOut, code := w.mcp(secret, list, "--data-dir", filepath.Join(w.cwd, "nowhere")); code != exitFailure || out != "" || errOut == "" {
		t.Errorf("no data folder: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, _, code := w.mcp(secret, list, "extra"); code != exitUsage {
		t.Errorf("rolly mcp with a stray word: exit %d", code)
	}
}
