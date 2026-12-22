// Package hunter talks to Hunter.io, a paid service that fills gaps about a person (ADR-008). It has
// one fixed address, sends the key in a header, follows no redirect, and never repeats the server's
// words or the key in an error.
package hunter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Address is where Hunter answers. Only tests use another one.
const Address = "https://api.hunter.io/v2"

const maxAnswer = 1 << 20

// What can go wrong, in words the owner can act on.
var (
	ErrBadKey      = errors.New("Hunter did not accept the key. Check that you copied all of it") //nolint:staticcheck // Hunter is a name
	ErrNoCredits   = errors.New("your Hunter account is out of credits. Waiting will not help: see your plan at hunter.io")
	ErrTooFast     = errors.New("Hunter says rolly is asking too fast. Wait a minute and try again") //nolint:staticcheck // Hunter is a name
	ErrUnavailable = errors.New("rolly could not reach Hunter. Check your internet connection and try again")
	ErrRefused     = errors.New("Hunter refused the request")                        //nolint:staticcheck // Hunter is a name
	ErrNotFound    = errors.New("Hunter knows nothing about them")                   //nolint:staticcheck // Hunter is a name
	ErrClaimed     = errors.New("this person asked Hunter to stop using their data") //nolint:staticcheck // Hunter is a name
)

// Policy is how patient rolly is when the network is busy.
type Policy struct {
	Retries     int           // tries after the first
	FirstWait   time.Duration // doubled after each try
	LongestWait time.Duration
	Timeout     time.Duration // for one try
}

// DefaultPolicy is what rolly starts with.
var DefaultPolicy = Policy{Retries: 3, FirstWait: 2 * time.Second, LongestWait: 60 * time.Second, Timeout: 20 * time.Second}

// Client asks Hunter.
type Client struct {
	Key     string
	Policy  Policy
	BaseURL string // empty means Address
	// Wait pauses between tries. Nil means a real pause; tests give a pretend clock.
	Wait func(context.Context, time.Duration) error
}

// Account is what Hunter says about the key's account.
type Account struct {
	Plan      string  `json:"plan"`
	ResetDate string  `json:"reset_date"` // when the credits come back
	Used      float64 `json:"used"`
	Available float64 `json:"available"`
	Remaining float64 `json:"remaining"`
}

// Account reads the plan and the credits left. Hunter does not charge for it, and nothing about any
// person is sent.
func (c *Client) Account(ctx context.Context) (Account, error) {
	var out struct {
		Data struct {
			Plan     string `json:"plan_name"`
			Reset    string `json:"reset_date"`
			Requests struct {
				Credits *struct {
					Used      float64 `json:"used"`
					Available float64 `json:"available"`
					Remaining float64 `json:"remaining"`
				} `json:"credits"`
			} `json:"requests"`
		} `json:"data"`
	}
	if _, err := c.get(ctx, "/account", &out); err != nil {
		return Account{}, err
	}
	cr := out.Data.Requests.Credits
	if cr == nil {
		return Account{}, fmt.Errorf("%w: its answer did not say how many credits are left", ErrRefused)
	}
	return Account{Plan: clip(out.Data.Plan), ResetDate: clip(out.Data.Reset),
		Used: cr.Used, Available: cr.Available, Remaining: cr.Remaining}, nil
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 60 {
		return string(r[:60])
	}
	return s
}

// get asks once, then again after growing waits while waiting can help.
func (c *Client) get(ctx context.Context, path string, out any) (credits float64, err error) {
	wait := c.Policy.FirstWait
	for try := 0; ; try++ {
		var after time.Duration
		after, credits, err = c.once(ctx, path, out)
		again := errors.Is(err, ErrUnavailable) || errors.Is(err, ErrTooFast)
		if err == nil || !again || try >= c.Policy.Retries {
			return credits, err
		}
		pause := min(wait, c.Policy.LongestWait)
		// Each wait varies a little, so retries do not arrive in step.
		pause += time.Duration((rand.Float64() - 0.5) * 0.4 * float64(pause)) //nolint:gosec // jitter, not a secret
		if after > 0 {
			if after > c.Policy.LongestWait {
				return credits, err
			}
			pause = after
		}
		if werr := c.pause(ctx, pause); werr != nil {
			return credits, err
		}
		wait *= 2
	}
}

func (c *Client) pause(ctx context.Context, d time.Duration) error {
	if c.Wait != nil {
		return c.Wait(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// once makes one request. after is how long Hunter asked us to wait, if it did.
func (c *Client) once(ctx context.Context, path string, out any) (after time.Duration, credits float64, err error) {
	ctx, cancel := context.WithTimeout(ctx, c.Policy.Timeout)
	defer cancel()
	base := c.BaseURL
	if base == "" {
		base = Address
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: the request could not be made", ErrRefused)
	}
	req.Header.Set("X-API-KEY", c.Key)
	req.Header.Set("Accept", "application/json")
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, 0, ErrUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n > 0 && n < 1<<20 {
		after = time.Duration(n) * time.Second
	}
	if n, err := strconv.ParseFloat(resp.Header.Get("X-Credits-Used"), 64); err == nil && n > 0 && n < 100 {
		credits = n
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return after, credits, ErrBadKey
	case resp.StatusCode == http.StatusForbidden:
		// Hunter uses 403 for "too fast", and also to say a free plan has nothing left to spend.
		if errorID(resp.Body) == "free_credit_restricted" {
			return after, credits, ErrNoCredits
		}
		return after, credits, ErrTooFast
	case resp.StatusCode == http.StatusNotFound:
		return after, credits, ErrNotFound
	case resp.StatusCode == http.StatusUnavailableForLegalReasons:
		return after, credits, ErrClaimed
	case resp.StatusCode == http.StatusTooManyRequests:
		return after, credits, ErrNoCredits
	case resp.StatusCode >= 500:
		return after, credits, ErrUnavailable
	case resp.StatusCode != http.StatusOK:
		return after, credits, fmt.Errorf("%w (error %d)", ErrRefused, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(out); err != nil {
		return 0, credits, fmt.Errorf("%w: rolly could not read its answer", ErrRefused)
	}
	return 0, credits, nil
}
