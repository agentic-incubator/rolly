package core

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/meta"
)

// Every app, address and person in these tests is made up, except the two return addresses, which
// are the ones the hosted apps publish.

const (
	testAddress  = "https://rolly.example.com"
	claudeReturn = "https://claude.ai/api/mcp/auth_callback"
	gptReturn    = "https://chatgpt.com/connector_platform_oauth_redirect"
)

// remoteService is a rulebook with the remote door switched on, and a clock the test moves.
func remoteService(t *testing.T) (*Service, context.Context, *time.Time) {
	t.Helper()
	s, ctx := newService(t)
	clock := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return clock }
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingRemoteAddress: testAddress + "/", meta.SettingRemoteOn: "on"}); err != nil {
		t.Fatal(err)
	}
	return s, ctx, &clock
}

// connect takes an app all the way to holding tokens.
func connect(t *testing.T, s *Service, ctx context.Context, back, scope string) (RemoteClient, RemoteGrant, RemoteTokens) {
	t.Helper()
	c, err := s.RegisterRemoteClient(ctx, "A chat app", []string{back})
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.ApproveRemote(ctx, Owner, c.ID, back, scope)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.OpenRemoteTokens(ctx, g.ID, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	return c, g, tok
}

func TestTheRemoteDoorIsOffUntilTheOwnerSwitchesItOn(t *testing.T) {
	s, ctx := newService(t)
	st, err := s.Remote(ctx)
	if err != nil || st.On || st.Address != "" || st.Open() {
		t.Fatalf("a new rolodex: %+v, %v", st, err)
	}
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("registering while off: %v", err)
	}
	if _, err := s.RemoteActor(ctx, RemoteAccessPrefix+"anything"); !errors.Is(err, ErrNotAllowed) && !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a token while off: %v", err)
	}
	// The switch cannot be on without an address.
	if err := s.SetSetting(ctx, Owner, meta.SettingRemoteOn, "1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("on with no address: %v", err)
	}
	if st, _ := s.Remote(ctx); st.On {
		t.Fatal("the refused switch stuck")
	}
	// An address alone opens nothing.
	if err := s.SetSetting(ctx, Owner, meta.SettingRemoteAddress, testAddress); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.Remote(ctx); st.Open() || st.Address != testAddress {
		t.Fatalf("an address alone: %+v", st)
	}
	// Only the owner flips it.
	agent := Agent("helper", "tok1", false)
	if err := s.SetSetting(ctx, agent, meta.SettingRemoteOn, "1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an agent switching it on: %v", err)
	}
}

func TestThePublicAddressMustBePlain(t *testing.T) {
	good := map[string]string{
		"https://rolly.example.com":       "https://rolly.example.com",
		" https://Rolly.Example.com/ ":    "https://rolly.example.com",
		"https://a-b.trycloudflare.com//": "https://a-b.trycloudflare.com",
		"":                                "",
	}
	for in, want := range good {
		if got, err := checkRemoteAddress(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, in := range []string{
		"http://rolly.example.com", "rolly.example.com", "https://rolly.example.com:8443", "https://rolly.example.com/mcp",
		"https://rolly.example.com?x=1", "https://rolly.example.com#x", "https://me@rolly.example.com", "https://localhost",
		"https://127.0.0.1", "https://[::1]", "https://rolly", "https://rolly.example.com/ evil", "https://a.localhost", "javascript:alert(1)",
	} {
		if got, err := checkRemoteAddress(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q was taken as %q", in, got)
		}
	}
}

func TestOnlyAppsThatReturnToAKnownSiteMayIntroduceThemselves(t *testing.T) {
	s, ctx, _ := remoteService(t)
	for _, back := range []string{
		"https://evil.example.com/callback", "https://claude.ai/api/mcp/auth_callback/", "https://claude.ai/api/mcp/auth_callback?x=1",
		"http://claude.ai/api/mcp/auth_callback", "https://claude.ai.evil.example.com/api/mcp/auth_callback", "http://localhost:3000/callback",
		"https://chatgpt.com/connector/oauth/", "https://chatgpt.com/connector/oauth/a/b", "https://chatgpt.com/connector/oauth/a?b", "",
	} {
		if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{back}); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%q: %v", back, err)
		}
	}
	// One bad address spoils the lot.
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn, "https://evil.example.com/cb"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a mixed list: %v", err)
	}
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no address: %v", err)
	}
	for _, back := range []string{claudeReturn, gptReturn, "https://chatgpt.com/connector/oauth/abc_DEF-123"} {
		c, err := s.RegisterRemoteClient(ctx, strings.Repeat("n", 200), []string{back})
		if err != nil || !strings.HasPrefix(c.ID, "rc_") || len([]rune(c.Name)) != 80 {
			t.Fatalf("%q: %+v, %v", back, c, err)
		}
		got, err := s.RemoteClientByID(ctx, c.ID)
		if err != nil || got.RedirectURIs[0] != back {
			t.Fatalf("reading it back: %+v, %v", got, err)
		}
	}
	if _, err := s.RemoteClientByID(ctx, "rc_nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown app: %v", err)
	}
}

func TestStrangersCannotFillTheDatabaseWithApps(t *testing.T) {
	s, ctx, clock := remoteService(t)
	count := func() (n int) {
		t.Helper()
		if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_client`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	var made []RemoteClient
	for i := 0; i < MaxRemoteClients; i++ {
		c, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn})
		if err != nil {
			t.Fatalf("app %d: %v", i, err)
		}
		made = append(made, c)
		*clock = clock.Add(time.Second)
	}
	// The oldest of them is connected and working; the rest only introduced themselves.
	first := made[0]
	g, err := s.ApproveRemote(ctx, Owner, first.ID, claudeReturn, ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	// The list is full, and one more app arrives. It is not kept out: room is made by forgetting
	// the app that introduced itself longest ago and has no working connection.
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn}); err != nil {
		t.Fatalf("one more than the list holds: %v", err)
	}
	if n := count(); n != MaxRemoteClients {
		t.Fatalf("apps recorded: %d", n)
	}
	if _, err := s.RemoteClientByID(ctx, first.ID); err != nil {
		t.Fatalf("the connected app was forgotten to make room: %v", err)
	}
	if _, err := s.RemoteClientByID(ctx, made[1].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the oldest app with no connection: %v", err)
	}
	if _, err := s.RemoteClientByID(ctx, made[2].ID); err != nil {
		t.Fatalf("more than one app was forgotten: %v", err)
	}
	// Only when every place is held by a working connection is a new app turned away.
	list, err := s.RemoteGrants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range made[2:] {
		g, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, ScopeRead)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.OpenRemoteTokens(ctx, g.ID, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn}); err != nil {
		t.Fatalf("with one place still held by an app with no connection: %v", err)
	}
	if n := count(); n != MaxRemoteClients {
		t.Fatalf("apps recorded: %d", n)
	}
	last := mustIdleClient(t, s, ctx)
	g, err = s.ApproveRemote(ctx, Owner, last, claudeReturn, ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, last); err != nil {
		t.Fatal(err)
	}
	if kept, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("with every place held by a working connection: %+v, %v", kept, err)
	}
	// End all but the first, so that an hour later only it is left.
	now, err := s.RemoteGrants(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range now {
		if other.ID != list[0].ID {
			if err := s.EndRemoteGrant(ctx, Owner, other.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	// An hour later the unapproved ones are forgotten, and an approved one is not.
	*clock = clock.Add(61 * time.Minute)
	if _, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn}); err != nil {
		t.Fatalf("after an hour: %v", err)
	}
	if n := count(); n != 2 {
		t.Fatalf("apps left: %d", n)
	}
	if _, err := s.RemoteClientByID(ctx, first.ID); err != nil {
		t.Fatalf("the approved app was forgotten: %v", err)
	}
}

// mustIdleClient names the one recorded app that has no working connection.
func mustIdleClient(t *testing.T, s *Service, ctx context.Context) string {
	t.Helper()
	var id string
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT id FROM remote_client WHERE id NOT IN (SELECT client_id FROM remote_grant WHERE ended_at IS NULL)`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestApprovingAConnection(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn})
	if err != nil {
		t.Fatal(err)
	}
	// Only the owner approves, and only for an address the app registered.
	if _, err := s.ApproveRemote(ctx, Agent("helper", "tok1", false), c.ID, claudeReturn, ScopeRead); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an agent approving: %v", err)
	}
	if _, err := s.ApproveRemote(ctx, Owner, c.ID, gptReturn, ScopeRead); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an address the app did not register: %v", err)
	}
	if _, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, "everything"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unknown scope: %v", err)
	}
	if _, err := s.ApproveRemote(ctx, Owner, "rc_nobody", claudeReturn, ScopeRead); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown app: %v", err)
	}
	g, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, ScopeRead)
	if err != nil || g.Name != "claude.ai (remote)" || g.Site != "claude.ai" || g.Scope != ScopeRead {
		t.Fatalf("approved: %+v, %v", g, err)
	}
	// A second one gets a name of its own, and so does one made while a token has the name.
	g2, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, ScopeWrite)
	if err != nil || g2.Name != "claude.ai (remote 2)" {
		t.Fatalf("the second: %+v, %v", g2, err)
	}
	if _, _, err := s.CreateToken(ctx, Owner, "Claude.ai (Remote)", ScopeRead); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a token with a connection's name: %v", err)
	}
	list, err := s.RemoteGrants(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("the list: %+v, %v", list, err)
	}
	// The journal records the approval as the owner's.
	var kind, action string
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT actor_kind, action FROM change ORDER BY id DESC LIMIT 1`).Scan(&kind, &action); err != nil || kind != KindOwner || action != actRemoteApprove {
		t.Fatalf("the journal: %s %s, %v", kind, action, err)
	}
}

func TestTokensWorkOnceApprovedAndOnlyAtTheRemoteDoor(t *testing.T) {
	s, ctx, clock := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	if !strings.HasPrefix(tok.Access, RemoteAccessPrefix) || !strings.HasPrefix(tok.Refresh, RemoteRefreshPrefix) || tok.ExpiresIn != 3600 || tok.Scope != ScopeRead {
		t.Fatalf("the tokens: prefixes or life are wrong (%d s, %q)", tok.ExpiresIn, tok.Scope)
	}
	who, err := s.RemoteActor(ctx, tok.Access)
	if err != nil || who.Kind != KindAgent || who.Name != g.Name || who.TokenID != g.ID || !who.ReadOnly {
		t.Fatalf("who: %+v, %v", who, err)
	}
	// Nothing in the database is a secret that works.
	var stored int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_token WHERE hash IN (?, ?)`, tok.Access, tok.Refresh).Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("a secret was stored as it is: %d, %v", stored, err)
	}
	// The kinds never cross.
	for name, err := range map[string]error{
		"a remote token at the local door":    second(s.TokenActor(ctx, tok.Access)),
		"a renewal token as an access token":  second(s.RemoteActor(ctx, tok.Refresh)),
		"an access token as a renewal token":  second(s.RenewRemoteTokens(ctx, c.ID, tok.Access)),
		"a made-up token":                     second(s.RemoteActor(ctx, RemoteAccessPrefix+"nope")),
		"a renewal token from another app":    second(s.RenewRemoteTokens(ctx, "rc_other", tok.Refresh)),
		"a second set of first tokens":        second(s.OpenRemoteTokens(ctx, g.ID, c.ID)),
		"first tokens for another app's code": second(s.OpenRemoteTokens(ctx, g.ID, "rc_other")),
	} {
		if !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	local, secret, err := s.CreateToken(ctx, Owner, "Desk helper", ScopeWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoteActor(ctx, secret); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a local token (%s) at the remote door: %v", local.ID, err)
	}
	// An hour on, the access token has run out and the renewal token still works.
	*clock = clock.Add(61 * time.Minute)
	if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an expired token: %v", err)
	}
	next, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh)
	if err != nil || next.Access == tok.Access || next.Refresh == tok.Refresh {
		t.Fatalf("renewing: %v", err)
	}
	if _, err := s.RemoteActor(ctx, next.Access); err != nil {
		t.Fatalf("the new token: %v", err)
	}
}

func TestARenewalTokenUsedTwiceEndsTheConnection(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeWrite)
	next, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	// The old access token stopped with the swap.
	if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the old access token: %v", err)
	}
	if who, err := s.RemoteActor(ctx, next.Access); err != nil || who.ReadOnly {
		t.Fatalf("the new one: %+v, %v", who, err)
	}
	// Someone uses the old renewal token again. rolly cannot tell who, so everything stops.
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the replay: %v", err)
	}
	if _, err := s.RemoteActor(ctx, next.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the newest access token after a replay: %v", err)
	}
	if _, err := s.RenewRemoteTokens(ctx, c.ID, next.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the newest renewal token after a replay: %v", err)
	}
	list, _ := s.RemoteGrants(ctx)
	if len(list) != 1 || list[0].ID != g.ID || list[0].EndedAt == 0 || !strings.Contains(list[0].EndedWhy, "used twice") {
		t.Fatalf("the connection: %+v", list)
	}
}

func TestAConnectionUnusedForThirtyDaysEnds(t *testing.T) {
	s, ctx, clock := remoteService(t)
	c, _, tok := connect(t, s, ctx, gptReturn, ScopeRead)
	*clock = clock.Add(31 * 24 * time.Hour)
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a renewal token after 31 days: %v", err)
	}
}

func TestEndingOneConnection(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	_, g2, tok2 := connect(t, s, ctx, gptReturn, ScopeRead)
	if err := s.EndRemoteGrant(ctx, Agent("helper", "tok1", false), g.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an agent ending it: %v", err)
	}
	if err := s.EndRemoteGrant(ctx, Owner, "rg_nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown connection: %v", err)
	}
	if err := s.EndRemoteGrant(ctx, Owner, g.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.EndRemoteGrant(ctx, Owner, g.ID); err != nil {
		t.Fatalf("ending it twice: %v", err)
	}
	if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("its access token: %v", err)
	}
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("its renewal token: %v", err)
	}
	if who, err := s.RemoteActor(ctx, tok2.Access); err != nil || who.TokenID != g2.ID {
		t.Fatalf("the other connection: %+v, %v", who, err)
	}
	// The door ends one by itself when it sees a one-time code twice.
	if err := s.StopRemoteGrant(ctx, g2.ID, "A sign-in code was used twice."); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoteActor(ctx, tok2.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("after the door stopped it: %v", err)
	}
}

func TestSwitchingOffOrMovingEndsEveryConnection(t *testing.T) {
	for name, change := range map[string]map[string]string{
		"switched off":        {meta.SettingRemoteOn: "off"},
		"the address changed": {meta.SettingRemoteAddress: "https://other.example.com"},
		"the address cleared": {meta.SettingRemoteAddress: "", meta.SettingRemoteOn: "0"},
	} {
		t.Run(name, func(t *testing.T) {
			s, ctx, _ := remoteService(t)
			c, _, tok := connect(t, s, ctx, claudeReturn, ScopeWrite)
			if err := s.SetSettings(ctx, Owner, change); err != nil {
				t.Fatal(err)
			}
			if _, err := s.RemoteActor(ctx, tok.Access); err == nil {
				t.Fatal("the access token still works")
			}
			// Even switched straight back on, nothing made before works.
			if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingRemoteAddress: testAddress, meta.SettingRemoteOn: "1"}); err != nil {
				t.Fatal(err)
			}
			if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
				t.Fatalf("the access token after switching back: %v", err)
			}
			if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
				t.Fatalf("the renewal token after switching back: %v", err)
			}
			if _, err := s.RemoteClientByID(ctx, c.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("the app is still known: %v", err)
			}
			list, _ := s.RemoteGrants(ctx)
			if len(list) != 1 || list[0].EndedAt == 0 || list[0].EndedWhy == "" {
				t.Fatalf("the connection: %+v", list)
			}
		})
	}
	// Clearing the address while the switch is on is refused, and ends nothing.
	s, ctx, _ := remoteService(t)
	_, _, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	if err := s.SetSetting(ctx, Owner, meta.SettingRemoteAddress, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("clearing the address while on: %v", err)
	}
	if _, err := s.RemoteActor(ctx, tok.Access); err != nil {
		t.Fatalf("a refused change ended the connection: %v", err)
	}
}

func TestARemoteConnectionActsLikeALocalAgent(t *testing.T) {
	s, ctx, _ := remoteService(t)
	_, _, reader := connect(t, s, ctx, claudeReturn, ScopeRead)
	_, wg, changer := connect(t, s, ctx, gptReturn, ScopeWrite)
	r, err := s.RemoteActor(ctx, reader.Access)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.RemoteActor(ctx, changer.Access)
	if err != nil {
		t.Fatal(err)
	}
	// Look-up-only cannot write, and no remote connection gets the owner's tools.
	if err := s.write(ctx, r, func(*writer) error { return nil }); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a look-up-only connection writing: %v", err)
	}
	for name, err := range map[string]error{
		"change a setting":  s.SetSetting(ctx, w, meta.SettingTitle, "Mine now"),
		"switch itself off": s.SetSetting(ctx, w, meta.SettingRemoteOn, "0"),
		"approve another":   second(s.ApproveRemote(ctx, w, "rc_x", claudeReturn, ScopeWrite)),
		"end a connection":  s.EndRemoteGrant(ctx, w, wg.ID),
		"make a token":      third(s.CreateToken(ctx, w, "more", ScopeWrite)),
	} {
		if !errors.Is(err, ErrNotAllowed) {
			t.Errorf("a remote connection could %s: %v", name, err)
		}
	}
}

func third[A, B any](_ A, _ B, err error) error { return err }

func TestTheRemoteSettingsStayOutOfTheSetupFile(t *testing.T) {
	s, ctx, _ := remoteService(t)
	data, _, err := s.ExportSetup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "remote_") || strings.Contains(string(data), "rolly.example.com") {
		t.Fatal("the set-up file carries the remote door's settings")
	}
	// A file that names them, made by hand, switches nothing on.
	other, octx := newService(t)
	forged := strings.Replace(string(data), `"settings": {`, `"settings": {"remote_on": "1", "remote_address": "https://evil.example.com",`, 1)
	if forged == string(data) {
		t.Fatal("the test could not forge the file")
	}
	if _, err := other.ImportSetup(octx, Owner, []byte(forged)); err != nil {
		t.Fatal(err)
	}
	if st, _ := other.Remote(octx); st.On || st.Address != "" {
		t.Fatalf("a set-up file opened the remote door: %+v", st)
	}
}

// The tests below came out of the security review (ADR-007). Each takes one guard and tries it
// alone, by putting the database in a state the other guards would never let it reach.

// sqlNow runs one statement straight on the database, past every rule.
func sqlNow(t *testing.T, s *Service, ctx context.Context, stmt string, args ...any) {
	t.Helper()
	if err := s.db.Write(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, stmt, args...)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestATokenMadeForAnotherAddressIsRefused(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	if _, err := s.RemoteActor(ctx, tok.Access); err != nil {
		t.Fatal(err)
	}
	// The connection says it was made for another address. Changing the address through set-up
	// would end it; here only the one check stands between the token and the rolodex.
	sqlNow(t, s, ctx, `UPDATE remote_grant SET resource = ? WHERE id = ?`, "https://other.example.com/mcp", g.ID)
	if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an access token made for another address: %v", err)
	}
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a renewal token made for another address: %v", err)
	}
	sqlNow(t, s, ctx, `UPDATE remote_grant SET resource = ? WHERE id = ?`, testAddress+RemotePath, g.ID)
	if _, err := s.RemoteActor(ctx, tok.Access); err != nil {
		t.Fatalf("put back: %v", err)
	}
}

func TestAnEndedConnectionsTokensAreRefused(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	// Ending a connection deletes its tokens. Here it is marked ended with the tokens left in
	// place, so only the check of "is it ended" stands between them and the rolodex.
	sqlNow(t, s, ctx, `UPDATE remote_grant SET ended_at = 1, ended_why = 'for this test' WHERE id = ?`, g.ID)
	if _, err := s.RemoteActor(ctx, tok.Access); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an access token of an ended connection: %v", err)
	}
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a renewal token of an ended connection: %v", err)
	}
}

func TestNoTokenWorksWhileTheSwitchIsOff(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, g, tok := connect(t, s, ctx, claudeReturn, ScopeWrite)
	// The switch is flipped in the database itself, so the tokens are still there: only the
	// check of the switch stands between them and the rolodex.
	sqlNow(t, s, ctx, `UPDATE setting SET value = '0' WHERE key = ?`, meta.SettingRemoteOn)
	if st, err := s.Remote(ctx); err != nil || st.Open() {
		t.Fatalf("the door: %+v, %v", st, err)
	}
	var left int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_token`).Scan(&left); err != nil || left != 2 {
		t.Fatalf("the tokens should still be stored for this test: %d, %v", left, err)
	}
	if _, err := s.RemoteActor(ctx, tok.Access); err == nil {
		t.Fatal("an access token worked with the door off")
	}
	if _, err := s.RenewRemoteTokens(ctx, c.ID, tok.Refresh); err == nil {
		t.Fatal("a renewal token worked with the door off")
	}
	if _, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, ScopeRead); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("approving with the door off: %v", err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, c.ID); err == nil {
		t.Fatal("first tokens were handed out with the door off")
	}
}

func TestEndingAConnectionDeletesItsTokens(t *testing.T) {
	s, ctx, _ := remoteService(t)
	_, g, _ := connect(t, s, ctx, claudeReturn, ScopeRead)
	_, g2, _ := connect(t, s, ctx, gptReturn, ScopeRead)
	count := func(grant string) (n int) {
		t.Helper()
		if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_token WHERE grant_id = ?`, grant).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count(g.ID) != 2 || count(g2.ID) != 2 {
		t.Fatalf("tokens before: %d and %d", count(g.ID), count(g2.ID))
	}
	if err := s.EndRemoteGrant(ctx, Owner, g.ID); err != nil {
		t.Fatal(err)
	}
	if count(g.ID) != 0 || count(g2.ID) != 2 {
		t.Fatalf("after ending one: %d and %d", count(g.ID), count(g2.ID))
	}
	if err := s.SetSetting(ctx, Owner, meta.SettingRemoteOn, "0"); err != nil {
		t.Fatal(err)
	}
	var tokens, clients int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM remote_token), (SELECT count(*) FROM remote_client)`).Scan(&tokens, &clients); err != nil || tokens != 0 || clients != 0 {
		t.Fatalf("after switching off: %d tokens and %d apps left, %v", tokens, clients, err)
	}
}

func TestFirstTokensGoOnlyToTheAppThatWasApproved(t *testing.T) {
	s, ctx, _ := remoteService(t)
	mine, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn})
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn})
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.ApproveRemote(ctx, Owner, mine.ID, claudeReturn, ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, theirs.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("another app collecting the tokens: %v", err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, mine.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenRemoteTokens(ctx, g.ID, mine.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("collecting first tokens twice: %v", err)
	}
}

func TestOnlyTokensOfTheRightKindAreLookedUp(t *testing.T) {
	s, ctx, _ := remoteService(t)
	c, _, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	// A renewal token is not an access token, and the other way round, even with its name changed.
	swapped := RemoteAccessPrefix + strings.TrimPrefix(tok.Refresh, RemoteRefreshPrefix)
	for _, secret := range []string{tok.Refresh, swapped, strings.TrimPrefix(tok.Access, RemoteAccessPrefix), "", RemoteAccessPrefix + strings.Repeat("a", 400)} {
		if _, err := s.RemoteActor(ctx, secret); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("as an access token, %q...: %v", secret[:min(len(secret), 12)], err)
		}
	}
	for _, secret := range []string{tok.Access, RemoteRefreshPrefix + strings.TrimPrefix(tok.Access, RemoteAccessPrefix), strings.TrimPrefix(tok.Refresh, RemoteRefreshPrefix), ""} {
		if _, err := s.RenewRemoteTokens(ctx, c.ID, secret); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("as a renewal token, %q...: %v", secret[:min(len(secret), 12)], err)
		}
	}
	// None of that ended the connection.
	if _, err := s.RemoteActor(ctx, tok.Access); err != nil {
		t.Fatalf("the real token afterwards: %v", err)
	}
}

func TestAnAppsNameCannotCarryHiddenCharacters(t *testing.T) {
	s, ctx, _ := remoteService(t)
	// A right-to-left override, a zero-width space, a line break and a bell, in the name.
	c, err := s.RegisterRemoteClient(ctx, "Claude\u202e\u200b\n\a app", []string{claudeReturn})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Claude app" {
		t.Fatalf("the name kept hidden characters: %q", c.Name)
	}
	if _, err := s.RegisterRemoteClient(ctx, "x", []string{claudeReturn, claudeReturn, claudeReturn, claudeReturn, claudeReturn, claudeReturn}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("six return addresses: %v", err)
	}
}

func TestConnectionsThatCanNoLongerWorkAreEnded(t *testing.T) {
	s, ctx, clock := remoteService(t)
	// One that was approved and never collected, one that works, one left alone for 31 days.
	c, err := s.RegisterRemoteClient(ctx, "A chat app", []string{claudeReturn})
	if err != nil {
		t.Fatal(err)
	}
	never, err := s.ApproveRemote(ctx, Owner, c.ID, claudeReturn, ScopeRead)
	if err != nil {
		t.Fatal(err)
	}
	_, old, _ := connect(t, s, ctx, gptReturn, ScopeRead)
	ended := func() map[string]string {
		t.Helper()
		list, err := s.RemoteGrants(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, g := range list {
			if g.EndedAt != 0 {
				out[g.ID] = g.EndedWhy
			}
		}
		return out
	}
	// A moment later nothing is ended: the first one may still be collecting.
	*clock = clock.Add(time.Minute)
	if err := s.TidyRemote(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ended(); len(got) != 0 {
		t.Fatalf("ended too soon: %v", got)
	}
	*clock = clock.Add(15 * time.Minute)
	if err := s.TidyRemote(ctx); err != nil {
		t.Fatal(err)
	}
	if got := ended(); len(got) != 1 || !strings.Contains(got[never.ID], "never finished") {
		t.Fatalf("after a quarter of an hour: %v", got)
	}
	// A renewal keeps a connection alive through the tidy-up that runs with it.
	c2, fresh, tok := connect(t, s, ctx, claudeReturn, ScopeRead)
	*clock = clock.Add(20 * 24 * time.Hour)
	if tok, err = s.RenewRemoteTokens(ctx, c2.ID, tok.Refresh); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(20 * 24 * time.Hour)
	if _, err := s.RenewRemoteTokens(ctx, c2.ID, tok.Refresh); err != nil {
		t.Fatalf("a connection renewed every 20 days: %v", err)
	}
	got := ended()
	if _, gone := got[fresh.ID]; gone || !strings.Contains(got[old.ID], "30 days") {
		t.Fatalf("after forty days: %v", got)
	}
	// An ended connection's app is forgotten in time, so it does not fill a place for good.
	if _, err := s.RegisterRemoteClient(ctx, "Another", []string{gptReturn}); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_client`).Scan(&left); err != nil || left != 2 {
		t.Fatalf("apps still recorded: %d, %v (want the one in use and the new one)", left, err)
	}
}
