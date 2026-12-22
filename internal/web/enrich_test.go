package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/hunter"
)

func TestFillingGapsFromTheScreen(t *testing.T) {
	var lookups atomic.Int32
	pretend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/account" {
			_, _ = io.WriteString(w, `{"data":{"plan_name":"Free","requests":{"credits":{"remaining":50}}}}`)
			return
		}
		lookups.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(pretend.Close)
	dir := t.TempDir()
	s := newSite(t, func(c *Config) { c.HunterKeys = hunter.Keys{Dir: dir}; c.HunterURL = pretend.URL })

	const ask = `{"want":["role"],"who":{"q":"Almond"}}`
	// Not set up: a preview says who, and nothing can be started.
	var p enrich.Preview
	s.call("POST", "/api/enrich/preview", ask, &p)
	if p.Ready == 0 || lookups.Load() != 0 {
		t.Fatalf("preview %+v, %d sent", p, lookups.Load())
	}
	if res := s.send(s.in, "POST", "/api/enrich/runs", ask, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("started without Hunter: %d", res.StatusCode)
	}
	if res := s.send(s.out, "POST", "/api/enrich/runs", ask, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("started by a stranger: %d", res.StatusCode)
	}
	s.call("PUT", "/api/admin/hunter", `{"key":"pretend-key-123"}`, nil)
	var state enrichState
	s.call("POST", "/api/enrich/runs", ask, &state)
	for end := time.Now().Add(20 * time.Second); state.Run == nil || state.Run.Working; {
		if time.Now().After(end) {
			t.Fatal("the run did not finish")
		}
		time.Sleep(50 * time.Millisecond)
		state = enrichState{}
		s.call("GET", "/api/enrich", "", &state)
	}
	if state.Run.State != core.RunDone || int(lookups.Load()) != p.Ready {
		t.Errorf("%s after %d lookups, want %d: %s", state.Run.State, lookups.Load(), p.Ready, strings.TrimSpace(state.Run.Note))
	}
}
