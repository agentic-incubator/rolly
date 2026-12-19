package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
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

func TestServeNeedsARolodex(t *testing.T) {
	w := newWorld(t)
	if _, errOut, code := w.rolly("serve"); code != exitFailure || !strings.Contains(errOut, "data folder") {
		t.Errorf("serve with no data folder: exit %d, %s", code, errOut)
	}
	if _, _, code := w.rolly("serve", "--port", "99999"); code != exitUsage {
		t.Errorf("serve with a port that cannot be: exit %d", code)
	}
}
