package auth

import (
	"testing"
	"time"
)

func TestOnlyTheCodeOpensASession(t *testing.T) {
	clock := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	g, err := NewGate(func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Code()) < 30 {
		t.Fatalf("the sign-in code is short: %d characters", len(g.Code()))
	}
	for _, wrong := range []string{"", "nope", g.Code() + "x", g.Code()[1:]} {
		if _, ok := g.SignIn(wrong); ok {
			t.Errorf("the wrong code %q opened a session", wrong)
		}
	}
	token, ok := g.SignIn(g.Code())
	if !ok || token == "" || token == g.Code() {
		t.Fatalf("the right code: ok %v, token %q", ok, token)
	}
	if !g.Valid(token) || g.Valid("") || g.Valid(token+"x") || g.Valid(g.Code()) {
		t.Error("Valid accepts the wrong things")
	}
	// A session that is used stays alive; one left alone runs out.
	clock = clock.Add(SessionLife - time.Minute)
	if !g.Valid(token) {
		t.Error("the session ran out early")
	}
	clock = clock.Add(SessionLife - time.Minute)
	if !g.Valid(token) {
		t.Error("using the session did not keep it alive")
	}
	clock = clock.Add(SessionLife + time.Minute)
	if g.Valid(token) {
		t.Error("the session outlived its time")
	}
	again, _ := g.SignIn(g.Code())
	g.SignOut(again)
	if g.Valid(again) {
		t.Error("signing out left the session open")
	}
}

func TestSessionsAreCapped(t *testing.T) {
	clock := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	g, err := NewGate(func() time.Time { clock = clock.Add(time.Second); return clock })
	if err != nil {
		t.Fatal(err)
	}
	first, _ := g.SignIn(g.Code())
	var last string
	for i := 0; i < maxSessions; i++ {
		last, _ = g.SignIn(g.Code())
	}
	if len(g.sessions) != maxSessions {
		t.Fatalf("%d sessions are held, want %d", len(g.sessions), maxSessions)
	}
	if g.Valid(first) || !g.Valid(last) {
		t.Error("the oldest session should have made room for the newest")
	}
}
