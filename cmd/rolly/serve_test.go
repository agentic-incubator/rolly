package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedBuffer lets the test read what rolly has printed while rolly is still running.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestDemoMakesAPracticeRolodexAndLeavesTheSettingsAlone(t *testing.T) {
	w := newWorld(t)
	out := w.ok("demo", "practice")
	dir := filepath.Join(w.cwd, "practice")
	wantAll(t, out, "made-up people", dir, "rolly serve --data-dir "+dir, "were not touched")
	if _, err := os.Stat(w.env.ConfigPath()); !os.IsNotExist(err) {
		t.Errorf("demo wrote the settings file: %v", err)
	}
	wantAll(t, w.ok("find", "--data-dir", dir, "ada"), "Ada Example")
	// The practice people have a history with a shape, so the pattern reports have something to say.
	wantAll(t, w.ok("insights"), "going_cold", "Going cold", "give_and_take", "rolly insights <name>")
	wantAll(t, w.ok("insights", "--data-dir", dir, "going_cold"), "Going cold (worked out for ", "Person", "Days since", "Finn Almond", "Close", "140", " shown.")
	wantAll(t, w.ok("insights", "--data-dir", dir, "give_and_take", "--limit", "1"), "Ines Almond", "1 of 2 shown.", "rolly insights give_and_take --offset 1")
	wantAll(t, w.ok("insights", "--data-dir", dir, "--json", "channel_mix"), `"key": "channel_mix"`, `"columns"`, `"rows"`)
	if _, errOut, code := w.rolly("insights", "--data-dir", dir, "everything"); code != exitFailure || !strings.Contains(errOut, "no report") {
		t.Errorf("an unknown report: exit %d, %s", code, errOut)
	}
	for _, args := range [][]string{{"insights", "a", "b"}, {"insights", "--limit", "0"}, {"insights", "--offset", "-1"}, {"insights", "--wat"}} {
		if _, _, code := w.rolly(args...); code != exitUsage {
			t.Errorf("rolly %v: exit %d, want a usage error", args, code)
		}
	}
	// It never writes into a folder that is already there.
	if _, errOut, code := w.rolly("demo", "practice"); code != exitFailure || !strings.Contains(errOut, "already there") {
		t.Errorf("a second demo into the same folder: exit %d, %s", code, errOut)
	}
	if _, _, code := w.rolly("demo"); code != exitUsage {
		t.Errorf("demo with no folder: exit %d", code)
	}
}

func TestServeAnswersOnThisComputerOnlyAndStopsCleanly(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.cwd, "practice")
	w.ok("demo", "practice")

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var out, errOut lockedBuffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"serve", "--data-dir", dir, "--port", "0"}, &out, &errOut, w.env) }()

	link := regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/#key=([A-Za-z0-9_-]{20,})`)
	var m []string
	for i := 0; i < 200 && m == nil; i++ {
		time.Sleep(25 * time.Millisecond)
		m = link.FindStringSubmatch(out.String())
	}
	if m == nil {
		t.Fatalf("rolly serve printed no sign-in link:\n%s%s", out.String(), errOut.String())
	}
	wantAll(t, out.String(), "this computer only", dir, "Ctrl+C")
	if strings.Contains(strings.ToLower(out.String()), "remote door") {
		t.Errorf("the remote door is off, and rolly serve mentions it:\n%s", out.String())
	}
	base := "http://127.0.0.1:" + m[1]
	// It says where agents connect, and that address wants a token.
	wantAll(t, out.String(), "AI agents on this computer can connect at "+base+"/mcp with a token")
	if res, err := http.Post(base+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)); err != nil || res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the agents' door without a token: %v %v", res, err)
	} else {
		_ = res.Body.Close()
	}

	res, err := http.Get(base + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(page), "<title>rolly</title>") {
		t.Errorf("the page: %d", res.StatusCode)
	}
	if res, err = http.Get(base + "/api/people"); err != nil || res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the list without signing in: %v %v", res, err)
	}
	if res != nil {
		_ = res.Body.Close()
	}
	// It listens on 127.0.0.1 and nowhere else: this computer's other addresses do not answer.
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() || ipn.IP.To4() == nil {
			continue
		}
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(ipn.IP.String(), m[1]), 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Errorf("rolly answers on %s, which other computers can reach", ipn.IP)
		}
	}
	// A second rolly on the same port says so in plain words.
	if _, second, code := w.rolly("serve", "--data-dir", dir, "--port", m[1]); code != exitFailure || !strings.Contains(second, "could not start on port") {
		t.Errorf("a second rolly on the same port: exit %d, %s", code, second)
	}

	stop()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("rolly serve stopped with exit %d: %s", code, errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("rolly serve did not stop")
	}
	if res, err := http.Get(base + "/"); err == nil {
		_ = res.Body.Close()
		t.Error("rolly still answers after it was stopped")
	}
	wantAll(t, out.String(), "rolly has stopped")
}

func TestServeOpensTheRemoteDoorOnlyWhenItIsSwitchedOn(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.cwd, "practice")
	w.ok("demo", "practice")
	// The switch needs an address first, and a plain one.
	if _, errOut, code := w.rolly("meta", "set", "--data-dir", dir, "remote_on", "1"); code != exitFailure || !strings.Contains(errOut, "public address") {
		t.Fatalf("switching on with no address: exit %d, %s", code, errOut)
	}
	if _, errOut, code := w.rolly("meta", "set", "--data-dir", dir, "remote_address", "http://rolly.example.com"); code != exitFailure || !strings.Contains(errOut, "https") {
		t.Fatalf("an address that is not https: exit %d, %s", code, errOut)
	}
	w.ok("meta", "set", "--data-dir", dir, "remote_address", "https://rolly.example.com")
	w.ok("meta", "set", "--data-dir", dir, "remote_on", "1")
	if _, _, code := w.rolly("serve", "--data-dir", dir, "--remote-port", "99999"); code != exitUsage {
		t.Error("a remote port that is not a port should be a usage error")
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var out, errOut lockedBuffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"serve", "--data-dir", dir, "--port", "0", "--remote-port", "0"}, &out, &errOut, w.env)
	}()
	said := regexp.MustCompile(`open on this computer at (http://127\.0\.0\.1:(\d+)) and answers for https://rolly\.example\.com\.`)
	link := regexp.MustCompile(`http://127\.0\.0\.1:(\d+)/#key=`)
	var m, main []string
	for i := 0; i < 200 && (m == nil || main == nil); i++ {
		time.Sleep(25 * time.Millisecond)
		m, main = said.FindStringSubmatch(out.String()), link.FindStringSubmatch(out.String())
	}
	if m == nil || main == nil {
		t.Fatalf("rolly serve did not say where the remote door is:\n%s%s", out.String(), errOut.String())
	}
	wantAll(t, out.String(), "The remote door is switched ON", "only while a tunnel you run points at that address", "To switch it off")
	if m[2] == main[1] {
		t.Fatal("the remote door shares the main port")
	}
	get := func(url string, head map[string]string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", url, nil)
		for k, v := range head {
			req.Header.Set(k, v)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		return res.StatusCode, string(body)
	}
	// The remote port serves the sign-in files, and none of rolly's screens.
	if code, body := get(m[1]+"/.well-known/oauth-authorization-server", nil); code != 200 || !strings.Contains(body, `"issuer":"https://rolly.example.com"`) {
		t.Errorf("the sign-in file: %d %s", code, body)
	}
	for _, path := range []string{"/", "/admin", "/api/people", "/api/boot", "/static/app.js"} {
		if code, _ := get(m[1]+path, nil); code != http.StatusNotFound {
			t.Errorf("the remote port answers %s: %d", path, code)
		}
	}
	// The main port still works directly, and refuses what came through a tunnel.
	base := "http://127.0.0.1:" + main[1]
	if code, _ := get(base+"/", nil); code != 200 {
		t.Errorf("the main port, directly: %d", code)
	}
	if code, body := get(base+"/", map[string]string{"X-Forwarded-For": "203.0.113.9"}); code != http.StatusForbidden || !strings.Contains(body, "tunnel") {
		t.Errorf("the main port through a tunnel: %d %s", code, body)
	}
	// Like the main port, it listens on 127.0.0.1 and nowhere else.
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok || ipn.IP.IsLoopback() || ipn.IP.To4() == nil {
			continue
		}
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(ipn.IP.String(), m[2]), 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			t.Errorf("the remote door answers on %s, which other computers can reach", ipn.IP)
		}
	}
	stop()
	select {
	case code := <-done:
		if code != exitOK {
			t.Errorf("rolly serve stopped with exit %d: %s", code, errOut.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("rolly serve did not stop")
	}
	if res, err := http.Get(m[1] + "/.well-known/oauth-authorization-server"); err == nil {
		_ = res.Body.Close()
		t.Error("the remote door still answers after rolly was stopped")
	}
}

func TestServeNeedsARolodex(t *testing.T) {
	w := newWorld(t)
	if _, errOut, code := w.rolly("serve"); code != exitFailure || !strings.Contains(errOut, "data folder") {
		t.Errorf("serve with no data folder: exit %d, %s", code, errOut)
	}
	if _, _, code := w.rolly("serve", "--port", "99999"); code != exitUsage {
		t.Errorf("serve with a port that cannot be: exit %d", code)
	}
}

// Meaning-based search from the command line, against a pretend model server on this computer.
func TestEmbedAndSimilar(t *testing.T) {
	w := newWorld(t)
	w.ok("demo", "practice")
	dir := filepath.Join(w.cwd, "practice")

	// Off until a model is named, and it says how to turn it on. Nothing is swapped in.
	wantAll(t, w.ok("embed", "--data-dir", dir, "--status"), "Engine: none", "Meaning-based search is off", "Meaning search")
	for _, args := range [][]string{{"embed", "--data-dir", dir}, {"similar", "--data-dir", dir, "--to", "Founder"}, {"similar", "--data-dir", dir, "d01"}} {
		out, errOut, code := w.rolly(args...)
		if code != exitFailure || !strings.Contains(errOut, "no model is named") || strings.Contains(out, "Ada Example") {
			t.Errorf("rolly %v with no model named: exit %d\n%s%s", args, code, out, errOut)
		}
	}

	model := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Input []string `json:"input"`
		}
		if r.URL.Path != "/v1/embeddings" || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.NotFound(rw, r)
			return
		}
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var out struct {
			Data []item `json:"data"`
		}
		for i, text := range in.Input {
			v := make([]float32, 26)
			for _, c := range strings.ToLower(text) {
				if c >= 'a' && c <= 'z' {
					v[c-'a']++
				}
			}
			out.Data = append(out.Data, item{v, i})
		}
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(out)
	}))
	t.Cleanup(model.Close)

	if _, errOut, code := w.rolly("meta", "set", "--data-dir", dir, "meaning_url", "https://example.com/v1"); code != exitFailure || !strings.Contains(errOut, "on this computer") {
		t.Errorf("an address that is not this computer: exit %d, %s", code, errOut)
	}
	w.ok("meta", "set", "--data-dir", dir, "meaning_url", model.URL+"/v1")
	w.ok("meta", "set", "--data-dir", dir, "meaning_model", "pretend-embed")
	wantAll(t, w.ok("embed", "--data-dir", dir, "--status"), "pretend-embed on this computer", "new or changed since:", "Nothing is indexed yet")
	wantAll(t, w.ok("embed", "--data-dir", dir), "The index is up to date", "pretend-embed", "made or made again:", "already good: 0")
	wantAll(t, w.ok("embed", "--data-dir", dir), "made or made again: 0")
	wantAll(t, w.ok("embed", "--data-dir", dir, "--status"), "The index is up to date.")

	wantAll(t, w.ok("similar", "--data-dir", dir, "--to", "research lead at a lab", "--limit", "3"), `closest in meaning to "research lead at a lab"`, "Score", "Name", "Found with the model pretend-embed")
	like := w.ok("similar", "--data-dir", dir, "d02")
	wantAll(t, like, "People most like Dr. Bram Sample, PhD (d02)", "Best first.")
	if strings.Contains(like, "Gus Hidden") {
		t.Errorf("a hidden person is in the answer:\n%s", like)
	}
	wantAll(t, w.ok("similar", "--data-dir", dir, "--json", "d02"), `"like_id": "d02"`, `"people"`, `"score"`)

	for _, args := range [][]string{{"similar"}, {"similar", "a", "b"}, {"similar", "d01", "--to", "x"}, {"similar", "--limit", "0", "d01"}, {"embed", "extra"}} {
		if _, _, code := w.rolly(args...); code != exitUsage {
			t.Errorf("rolly %v: exit %d, want a usage error", args, code)
		}
	}
	// With the model server gone, the answer is a refusal that says so.
	model.Close()
	if out, errOut, code := w.rolly("similar", "--data-dir", dir, "--to", "Founder"); code != exitFailure || !strings.Contains(errOut, "did not answer") || strings.Contains(out, "Ada Example") {
		t.Errorf("with the model server gone: exit %d\n%s%s", code, out, errOut)
	}
}
