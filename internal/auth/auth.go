// Package auth decides who may use rolly's web app. For now that is one thing: the browser session of
// the person who started `rolly serve`. Access tokens for agents come with the agent door.
//
// Listening on this computer only is not enough to be private. Any web page open in the same browser
// can try to call an address on this computer. So the web app asks for a signed-in session on every
// call, and a session is given only to someone who has the sign-in code that `rolly serve` printed in
// its own window.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"sync"
	"time"
)

// SessionLife is how long a session lasts without being used.
const SessionLife = 12 * time.Hour

// maxSessions caps how many sessions are remembered at once. One person needs one or two.
const maxSessions = 32

// Gate holds the sign-in code and the sessions it has given out. Both live in memory only: stopping
// rolly signs everyone out.
type Gate struct {
	code [sha256.Size]byte // the hash of the sign-in code
	text string            // the code itself, shown once in the window that started rolly

	mu       sync.Mutex
	sessions map[[sha256.Size]byte]time.Time // hash of the session token -> last used
	now      func() time.Time
}

func randomText() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// NewGate makes a gate with a fresh sign-in code.
func NewGate(now func() time.Time) (*Gate, error) {
	text, err := randomText()
	if err != nil {
		return nil, err
	}
	return &Gate{code: sha256.Sum256([]byte(text)), text: text, sessions: map[[sha256.Size]byte]time.Time{}, now: now}, nil
}

// Code returns the sign-in code, for the one who started rolly to see.
func (g *Gate) Code() string { return g.text }

// SignIn trades the sign-in code for a session token. A wrong code gets nothing.
func (g *Gate) SignIn(code string) (token string, ok bool) {
	given := sha256.Sum256([]byte(code))
	if subtle.ConstantTimeCompare(given[:], g.code[:]) != 1 {
		return "", false
	}
	token, err := randomText()
	if err != nil {
		return "", false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.sweep()
	if len(g.sessions) >= maxSessions { // make room by dropping the one used longest ago
		var oldest [sha256.Size]byte
		var when time.Time
		for k, t := range g.sessions {
			if when.IsZero() || t.Before(when) {
				oldest, when = k, t
			}
		}
		delete(g.sessions, oldest)
	}
	g.sessions[sha256.Sum256([]byte(token))] = g.now()
	return token, true
}

// Valid reports whether a session token is good, and counts this as a use of it.
func (g *Gate) Valid(token string) bool {
	if token == "" {
		return false
	}
	key := sha256.Sum256([]byte(token))
	g.mu.Lock()
	defer g.mu.Unlock()
	last, ok := g.sessions[key]
	if !ok {
		return false
	}
	if g.now().Sub(last) > SessionLife {
		delete(g.sessions, key)
		return false
	}
	g.sessions[key] = g.now()
	return true
}

// SignOut ends a session.
func (g *Gate) SignOut(token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.sessions, sha256.Sum256([]byte(token)))
}

func (g *Gate) sweep() {
	for k, t := range g.sessions {
		if g.now().Sub(t) > SessionLife {
			delete(g.sessions, k)
		}
	}
}
