package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/hunter"
)

func TestSettingUpHunter(t *testing.T) {
	pretend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "pretend-key-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"plan_name":"Free","requests":{"credits":{"used":0,"available":50,"remaining":50}}}}`)
	}))
	t.Cleanup(pretend.Close)
	dir := t.TempDir()
	s := newSite(t, func(c *Config) { c.HunterKeys = hunter.Keys{Dir: dir}; c.HunterURL = pretend.URL })

	var state hunterState
	s.call("GET", "/api/admin/hunter", "", &state)
	if state.Key != hunter.FromNowhere {
		t.Fatal(state)
	}
	if res := s.send(s.in, "PUT", "/api/admin/hunter", `{}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("turned on without a key: %d", res.StatusCode)
	}
	var got hunterAnswer
	s.call("POST", "/api/admin/hunter/test", `{"key":"a-wrong-key-99"}`, &got)
	if got.Account != nil || got.Problem == "" {
		t.Errorf("a wrong key: %+v", got)
	}
	got = hunterAnswer{}
	s.call("POST", "/api/admin/hunter/test", `{"key":"pretend-key-123"}`, &got)
	if got.Account == nil || got.Account.Remaining != 50 {
		t.Errorf("a right key: %+v", got)
	}
	s.call("PUT", "/api/admin/hunter", `{"key":"pretend-key-123"}`, &state)
	if state.Key != hunter.FromFile {
		t.Fatal(state)
	}
	// The key is never sent back, and the set-up file neither holds it nor turns Hunter on.
	for _, path := range []string{"/api/admin", "/api/admin/hunter", "/api/admin/setup", "/api/boot"} {
		body, _ := io.ReadAll(s.send(s.in, "GET", path, "", nil).Body)
		if strings.Contains(string(body), "pretend-key-123") {
			t.Errorf("%s gives the key away", path)
		}
		if path == "/api/admin/setup" && strings.Contains(string(body), "hunter_") {
			t.Error("the set-up file carries Hunter's settings")
		}
	}
	if res := s.send(s.in, "POST", "/api/admin/settings", `{"values":{"hunter_retries":"9"}}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("9 retries was accepted: %d", res.StatusCode)
	}
	s.call("DELETE", "/api/admin/hunter", "", &state)
	if state.Key != hunter.FromNowhere {
		t.Error("the key is still there")
	}
}
