package hunter

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const answer = `{"data":{"plan_name":"Free","reset_date":"2030-01-04","requests":{"credits":{"used":2,"available":50,"remaining":48}}}}`

// pretend answers each request with the next status, and records the waits between them.
func pretend(t *testing.T, retryAfter string, statuses ...int) (*Client, *int, *[]time.Duration) {
	t.Helper()
	calls, waits := new(int), new([]time.Duration)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "pretend-key" || r.URL.RawQuery != "" || r.URL.Path != "/account" {
			t.Errorf("asked %s with the wrong key or address", r.URL)
		}
		status := statuses[min(*calls, len(statuses)-1)]
		*calls++
		if status != http.StatusOK {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"errors":[{"details":"server words"}]}`)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(ts.Close)
	c := &Client{Key: "pretend-key", Policy: DefaultPolicy, BaseURL: ts.URL,
		Wait: func(_ context.Context, d time.Duration) error { *waits = append(*waits, d); return nil }}
	return c, calls, waits
}

func TestTheAccountIsRead(t *testing.T) {
	c, _, _ := pretend(t, "", 200)
	got, err := c.Account(context.Background())
	want := Account{Plan: "Free", ResetDate: "2030-01-04", Used: 2, Available: 50, Remaining: 48}
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestWaitingOnlyWhenItCanHelp(t *testing.T) {
	for _, test := range []struct {
		status, calls int
		want          error
	}{
		{500, 4, ErrUnavailable}, {403, 4, ErrTooFast},
		{401, 1, ErrBadKey}, {429, 1, ErrNoCredits}, {400, 1, ErrRefused}, {302, 1, ErrRefused},
	} {
		c, calls, _ := pretend(t, "", test.status)
		_, err := c.Account(context.Background())
		if !errors.Is(err, test.want) || *calls != test.calls {
			t.Errorf("status %d: %d calls, %v", test.status, *calls, err)
		}
		if err != nil && (strings.Contains(err.Error(), "server words") || strings.Contains(err.Error(), "pretend-key")) {
			t.Errorf("status %d: the error repeats what it should not: %v", test.status, err)
		}
	}
}

func TestTheWaitsGrowAndHunterCanName(t *testing.T) {
	c, _, waits := pretend(t, "", 503, 503, 200)
	if _, err := c.Account(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, want := range []time.Duration{2 * time.Second, 4 * time.Second} {
		if got := (*waits)[i]; got < want*8/10 || got > want*12/10 {
			t.Errorf("wait %d was %v, want about %v", i, got, want)
		}
	}
	c, _, waits = pretend(t, "7", 503, 200)
	if _, err := c.Account(context.Background()); err != nil || (*waits)[0] != 7*time.Second {
		t.Errorf("Retry-After was not followed: %v %v", *waits, err)
	}
	c, calls, _ := pretend(t, "3600", 503)
	if _, err := c.Account(context.Background()); err == nil || *calls != 1 {
		t.Errorf("a wait past the longest one should stop: %d calls", *calls)
	}
}

func TestTheKeyFile(t *testing.T) {
	k := Keys{Dir: t.TempDir()}
	if _, from, err := k.Load(); from != FromNowhere || err != nil {
		t.Fatal(from, err)
	}
	for _, bad := range []string{"", "short", "two words here", "has\nnewline-in-it"} {
		if k.Save(bad) == nil {
			t.Errorf("%q was saved", bad)
		}
	}
	if err := k.Save("  pretend-key-123 \n"); err != nil {
		t.Fatal(err)
	}
	if key, from, _ := k.Load(); key != "pretend-key-123" || from != FromFile {
		t.Error(key, from)
	}
	info, err := os.Stat(filepath.Join(k.Dir, KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the key file is %v", info.Mode().Perm())
	}
	if key, from, _ := (Keys{Dir: k.Dir, Env: "from-the-env"}).Load(); key != "from-the-env" || from != FromEnv {
		t.Error("the environment should win:", key, from)
	}
	if err := k.Remove(); err != nil || k.Remove() != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(k.Dir); len(left) != 0 {
		t.Error("something was left behind:", left)
	}
}
