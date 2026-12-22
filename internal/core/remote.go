package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
)

// The remote door lets a hosted chat app reach the rolodex through a tunnel the owner runs
// (ADR-007). This file is its rulebook: which apps may introduce themselves, the connections the
// owner approved, and the tokens those connections hold. The web addresses that speak OAuth are in
// internal/remote; they decide nothing on their own.
//
// The words used here: an app that introduced itself is a "client". A connection the owner approved
// is a "grant". A grant holds short-lived access tokens and one renewal token at a time.

// RemotePath is where the remote door answers MCP, after the public address.
const RemotePath = "/mcp"

// Remote tokens start differently from local ones (TokenPrefix), so neither can be mistaken for
// the other, by rolly or by a leak scan.
const (
	RemoteAccessPrefix  = "rollyra_"
	RemoteRefreshPrefix = "rollyrr_"
)

// How long things last, in milliseconds.
const (
	RemoteAccessLife  = 60 * 60 * 1000           // an access token: one hour
	RemoteRefreshLife = 30 * 24 * 60 * 60 * 1000 // a renewal token: a connection unused this long ends
)

// MaxRemoteClients caps how many apps may have introduced themselves. Strangers can reach that
// address, so it must not be able to fill the database.
const MaxRemoteClients = 40

const (
	actRemoteApprove = "remote.approve"
	actRemoteEnd     = "remote.end"

	tokenAccess  = "access"
	tokenRefresh = "refresh"
)

// The addresses a hosted app may ask the owner's browser to be sent back to. An app that names
// any other address cannot introduce itself, so a sign-in can only ever end at one of these sites.
// They are quoted from each company's own documentation (ADR-007).
var remoteRedirects = []string{
	"https://claude.ai/api/mcp/auth_callback",
	"https://chatgpt.com/connector_platform_oauth_redirect",
}

// ChatGPT's older form: one address per connection.
var remoteRedirectPattern = regexp.MustCompile(`^https://chatgpt\.com/connector/oauth/[A-Za-z0-9_-]{1,100}$`)

// RemoteRedirectAllowed says whether a hosted app may send the owner's browser back to uri.
func RemoteRedirectAllowed(uri string) bool {
	for _, known := range remoteRedirects {
		if uri == known {
			return true
		}
	}
	return remoteRedirectPattern.MatchString(uri)
}

// RemoteState is the switch and the address.
type RemoteState struct {
	On      bool   `json:"on"`
	Address string `json:"address"` // https://host, or empty
}

// Resource is the address remote tokens are made for: the one a hosted app is given.
func (r RemoteState) Resource() string { return r.Address + RemotePath }

// Open says whether the door answers at all.
func (r RemoteState) Open() bool { return r.On && r.Address != "" }

func remoteState(m *meta.Meta) RemoteState {
	return RemoteState{On: m.Settings[meta.SettingRemoteOn] == "1", Address: m.Settings[meta.SettingRemoteAddress]}
}

// loadRemote reads the switch and the address, and nothing else: the door asks on every request.
func loadRemote(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) (RemoteState, error) {
	rows, err := q.QueryContext(ctx, `SELECT key, value FROM setting WHERE key IN (?, ?)`, meta.SettingRemoteOn, meta.SettingRemoteAddress)
	if err != nil {
		return RemoteState{}, err
	}
	defer func() { _ = rows.Close() }()
	var st RemoteState
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return RemoteState{}, err
		}
		if k == meta.SettingRemoteOn {
			st.On = v == "1"
		} else {
			st.Address = v
		}
	}
	return st, rows.Err()
}

// Remote reads the switch and the address.
func (s *Service) Remote(ctx context.Context) (RemoteState, error) {
	return loadRemote(ctx, s.db.Reader())
}

// checkRemoteAddress tidies the public address. It must be one a hosted app can reach and that
// nothing can be hidden in: https, a name, and no port, path, question mark or sign-in part.
func checkRemoteAddress(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	bad := fmt.Errorf("%w: the public address looks like https://rolly.example.com: https, a name, and nothing after it", ErrInvalid)
	u, err := url.Parse(strings.TrimRight(value, "/"))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Port() != "" ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || strings.ContainsAny(value, " \t\r\n\"<>\\") {
		return "", bad
	}
	host := strings.ToLower(u.Hostname())
	if len(host) > 253 || !strings.Contains(host, ".") || net.ParseIP(host) != nil || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return "", bad
	}
	return "https://" + host, nil
}

// settleRemote runs after settings change, inside the same write. The switch cannot be on without
// an address. Switching off, or changing the address, ends every connection: each was made for the
// address as it was, and "off" has to mean off.
func settleRemote(w *writer, before RemoteState) error {
	after := remoteState(w.m)
	if after.On && after.Address == "" {
		return fmt.Errorf("%w: type the public address before switching the remote door on", ErrInvalid)
	}
	if before == after {
		return nil
	}
	why := ""
	switch {
	case before.On && !after.On:
		why = "The remote door was switched off."
	case before.Address != after.Address && before.Address != "":
		why = "The public address changed."
	}
	if why == "" {
		return nil
	}
	return endAllRemote(w.ctx, w.tx, w.now, why)
}

func endAllRemote(ctx context.Context, tx *sql.Tx, now int64, why string) error {
	for _, stmt := range []string{
		`DELETE FROM remote_token`,
		`DELETE FROM remote_client`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE remote_grant SET ended_at = ?, ended_why = ? WHERE ended_at IS NULL`, now, why)
	return err
}

// ------------------------------------------------------------------------------------- clients

// RemoteClient is a hosted app that introduced itself.
type RemoteClient struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	RedirectURIs []string `json:"redirect_uris"`
	CreatedAt    int64    `json:"created_at"`
}

// errRemoteOff is what every remote call gets while the door is off.
var errRemoteOff = fmt.Errorf("%w: the remote door is off", ErrUnavailable)

// RegisterRemoteClient records an app that introduced itself. It grants nothing. Every address the
// app wants the owner's browser sent back to must be on rolly's fixed list.
func (s *Service) RegisterRemoteClient(ctx context.Context, name string, redirects []string) (RemoteClient, error) {
	// The name is the app's own words and is shown to the owner. Characters that cannot be seen,
	// or that change the direction text runs in, could scramble the words around it.
	name = pagerules.Trim(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name))
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	if len(redirects) == 0 || len(redirects) > 5 {
		return RemoteClient{}, fmt.Errorf("%w: name between one and five addresses to return to", ErrInvalid)
	}
	for _, uri := range redirects {
		if !RemoteRedirectAllowed(uri) {
			return RemoteClient{}, fmt.Errorf("%w: rolly only signs in apps that return to an address on its list", ErrNotAllowed)
		}
	}
	raw, err := json.Marshal(redirects)
	if err != nil {
		return RemoteClient{}, err
	}
	body, err := randomText(18)
	if err != nil {
		return RemoteClient{}, err
	}
	out := RemoteClient{ID: "rc_" + body, Name: name, RedirectURIs: redirects, CreatedAt: s.nowMS()}
	err = s.db.Write(ctx, func(tx *sql.Tx) error {
		st, err := loadRemote(ctx, tx)
		if err != nil {
			return err
		}
		if !st.Open() {
			return errRemoteOff
		}
		if err := tidyRemote(ctx, tx, out.CreatedAt); err != nil {
			return err
		}
		// An app that introduced itself and was never approved is forgotten after an hour.
		if _, err := tx.ExecContext(ctx, `DELETE FROM remote_client WHERE created_at < ? AND id NOT IN (SELECT client_id FROM remote_grant WHERE ended_at IS NULL)`,
			out.CreatedAt-60*60*1000); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM remote_client`).Scan(&n); err != nil {
			return err
		}
		// The list is full. Room is made by forgetting the app that introduced itself longest ago
		// and has no working connection, so that a stranger who filled the list cannot keep a real
		// app out for an hour. An app with a working connection is never forgotten here.
		if n >= MaxRemoteClients {
			res, err := tx.ExecContext(ctx, `DELETE FROM remote_client WHERE id IN (
				SELECT id FROM remote_client WHERE id NOT IN (SELECT client_id FROM remote_grant WHERE ended_at IS NULL)
				ORDER BY created_at, id LIMIT ?)`, n-MaxRemoteClients+1)
			if err != nil {
				return err
			}
			if gone, _ := res.RowsAffected(); gone == 0 {
				return fmt.Errorf("%w: too many apps are connected. End one in set-up first", ErrUnavailable)
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO remote_client (id, name, redirect_uris, created_at) VALUES (?, ?, ?, ?)`, out.ID, out.Name, string(raw), out.CreatedAt)
		return err
	})
	if err != nil {
		return RemoteClient{}, err
	}
	return out, nil
}

// RemoteClientByID finds an app that introduced itself.
func (s *Service) RemoteClientByID(ctx context.Context, id string) (RemoteClient, error) {
	if len(id) > 100 {
		return RemoteClient{}, fmt.Errorf("%w: rolly does not know that app", ErrNotFound)
	}
	var out RemoteClient
	var raw string
	err := s.db.Reader().QueryRowContext(ctx, `SELECT id, name, redirect_uris, created_at FROM remote_client WHERE id = ?`, id).Scan(&out.ID, &out.Name, &raw, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return RemoteClient{}, fmt.Errorf("%w: rolly does not know that app", ErrNotFound)
	}
	if err != nil {
		return RemoteClient{}, err
	}
	if err := json.Unmarshal([]byte(raw), &out.RedirectURIs); err != nil {
		return RemoteClient{}, err
	}
	return out, nil
}

// ------------------------------------------------------------------------------------- grants

// RemoteGrant is a connection the owner approved, as the owner sees it. No secret is part of it.
type RemoteGrant struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Site       string `json:"site"`
	Scope      string `json:"scope"`
	CreatedAt  int64  `json:"created_at"`
	LastUsedAt int64  `json:"last_used_at,omitempty"`
	EndedAt    int64  `json:"ended_at,omitempty"`
	EndedWhy   string `json:"ended_why,omitempty"`
}

const grantColumns = `id, name, site, scope, created_at, coalesce(last_used_at, 0), coalesce(ended_at, 0), coalesce(ended_why, '')`

func scanGrant(row interface{ Scan(...any) error }) (RemoteGrant, error) {
	var g RemoteGrant
	err := row.Scan(&g.ID, &g.Name, &g.Site, &g.Scope, &g.CreatedAt, &g.LastUsedAt, &g.EndedAt, &g.EndedWhy)
	return g, err
}

// ApproveRemote is the owner saying yes to one app. It makes the connection, and nothing else:
// the app still has to collect its tokens with the one-time code the door hands it.
func (s *Service) ApproveRemote(ctx context.Context, actor Actor, clientID, redirectURI, scope string) (RemoteGrant, error) {
	var out RemoteGrant
	err := s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("approve a remote connection"); err != nil {
			return err
		}
		st := remoteState(w.m)
		if !st.Open() {
			return errRemoteOff
		}
		if scope != ScopeRead && scope != ScopeWrite {
			return fmt.Errorf("%w: pick what the connection may do: look up only, or look up and everyday changes", ErrInvalid)
		}
		var raw string
		err := w.tx.QueryRowContext(w.ctx, `SELECT redirect_uris FROM remote_client WHERE id = ?`, clientID).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: that request is no longer there. Start again in the app", ErrNotFound)
		}
		if err != nil {
			return err
		}
		var uris []string
		if err := json.Unmarshal([]byte(raw), &uris); err != nil {
			return err
		}
		known := false
		for _, u := range uris {
			known = known || u == redirectURI
		}
		if !known || !RemoteRedirectAllowed(redirectURI) {
			return fmt.Errorf("%w: that app may not return to that address", ErrNotAllowed)
		}
		u, err := url.Parse(redirectURI)
		if err != nil {
			return err
		}
		site := u.Hostname()
		// The journal tells agents apart by name, so each working connection and token has its own.
		name := ""
		for n := 1; name == ""; n++ {
			try := site + " (remote)"
			if n > 1 {
				try = site + " (remote " + strconv.Itoa(n) + ")"
			}
			var clash int
			if err := w.tx.QueryRowContext(w.ctx, `SELECT (SELECT count(*) FROM token WHERE revoked_at IS NULL AND lower(name) = lower(?)) +
				(SELECT count(*) FROM remote_grant WHERE ended_at IS NULL AND lower(name) = lower(?))`, try, try).Scan(&clash); err != nil {
				return err
			}
			if clash == 0 {
				name = try
			}
		}
		id, err := w.freshID("rg", func(id string) (bool, error) {
			var n int
			err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM remote_grant WHERE id = ?`, id).Scan(&n)
			return n > 0, err
		})
		if err != nil {
			return err
		}
		out = RemoteGrant{ID: id, Name: name, Site: site, Scope: scope, CreatedAt: w.now}
		if _, err := w.tx.ExecContext(w.ctx, `INSERT INTO remote_grant (id, client_id, name, site, scope, resource, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, clientID, name, site, scope, st.Resource(), w.now); err != nil {
			return err
		}
		_, err = w.journal("", actRemoteApprove, changeDetail{Field: id, After: rawJSON(map[string]string{"name": name, "scope": scope})})
		return err
	})
	if err != nil {
		return RemoteGrant{}, err
	}
	return out, nil
}

// RemoteGrants lists every connection, working ones first, newest first.
func (s *Service) RemoteGrants(ctx context.Context) ([]RemoteGrant, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT `+grantColumns+` FROM remote_grant ORDER BY ended_at IS NOT NULL, created_at DESC, id LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []RemoteGrant{}
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// EndRemoteGrant stops one connection, at once and for good.
func (s *Service) EndRemoteGrant(ctx context.Context, actor Actor, id string) error {
	return s.write(ctx, actor, func(w *writer) error {
		if err := w.ownerOnly("end a remote connection"); err != nil {
			return err
		}
		g, err := scanGrant(w.tx.QueryRowContext(w.ctx, `SELECT `+grantColumns+` FROM remote_grant WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: there is no connection %q", ErrNotFound, id)
		}
		if err != nil {
			return err
		}
		if g.EndedAt != 0 {
			return nil
		}
		if err := endRemoteGrant(w.ctx, w.tx, id, w.now, "You ended it."); err != nil {
			return err
		}
		_, err = w.journal("", actRemoteEnd, changeDetail{Field: id, After: rawJSON(map[string]string{"name": g.Name})})
		return err
	})
}

func endRemoteGrant(ctx context.Context, tx *sql.Tx, id string, now int64, why string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM remote_token WHERE grant_id = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE remote_grant SET ended_at = ?, ended_why = ? WHERE id = ? AND ended_at IS NULL`, now, why, id)
	return err
}

// remoteSettle is how long a new connection has to collect its first tokens before it counts as
// one that never finished. The door gives an app two minutes at most.
const remoteSettle = 10 * 60 * 1000

// tidyRemote ends every connection that can no longer work: one whose renewal token ran out, and
// one that was approved but never collected its tokens. Neither could be used, but until they are
// ended the owner's list calls them working.
func tidyRemote(ctx context.Context, tx *sql.Tx, now int64) error {
	// A working connection always holds one renewal token that is neither used nor run out. One
	// made in the last few minutes is left alone: its app may still be collecting.
	for _, stmt := range []string{
		`UPDATE remote_grant SET ended_at = ?1, ended_why = 'The app never finished signing in.'
		 WHERE ended_at IS NULL AND created_at < ?2 AND last_used_at IS NULL AND id NOT IN
		 (SELECT grant_id FROM remote_token WHERE kind = 'refresh' AND used_at IS NULL AND expires_at > ?1)`,
		`UPDATE remote_grant SET ended_at = ?1, ended_why = 'Nobody used it for 30 days.'
		 WHERE ended_at IS NULL AND created_at < ?2 AND last_used_at IS NOT NULL AND id NOT IN
		 (SELECT grant_id FROM remote_token WHERE kind = 'refresh' AND used_at IS NULL AND expires_at > ?1)`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, now, now-remoteSettle); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM remote_token WHERE grant_id IN (SELECT id FROM remote_grant WHERE ended_at IS NOT NULL)`)
	return err
}

// TidyRemote ends the connections that can no longer work. The door calls it when rolly starts and
// from time to time after that.
func (s *Service) TidyRemote(ctx context.Context) error {
	now := s.nowMS()
	return s.db.Write(ctx, func(tx *sql.Tx) error { return tidyRemote(ctx, tx, now) })
}

// StopRemoteGrant ends a connection because the door saw something that should not happen, such as
// a one-time code used twice. Nobody is asked: a copy of a secret is loose.
func (s *Service) StopRemoteGrant(ctx context.Context, id, why string) error {
	now := s.nowMS()
	return s.db.Write(ctx, func(tx *sql.Tx) error { return endRemoteGrant(ctx, tx, id, now, why) })
}

// ------------------------------------------------------------------------------------- tokens

// RemoteTokens is what a connection is handed: the only time rolly holds these secrets.
type RemoteTokens struct {
	Access    string
	Refresh   string
	ExpiresIn int // seconds the access token lasts
	Scope     string
}

// errRemoteRefused is the one answer to every secret that does not work, so a caller learns
// nothing by trying.
var errRemoteRefused = fmt.Errorf("%w: that does not work any more. Connect again from the app", ErrNotAllowed)

// issueRemote makes a fresh pair of tokens for a working grant, inside tx.
func issueRemote(ctx context.Context, tx *sql.Tx, grantID, scope string, now int64) (RemoteTokens, error) {
	a, err := randomText(32)
	if err != nil {
		return RemoteTokens{}, err
	}
	r, err := randomText(32)
	if err != nil {
		return RemoteTokens{}, err
	}
	out := RemoteTokens{Access: RemoteAccessPrefix + a, Refresh: RemoteRefreshPrefix + r, ExpiresIn: RemoteAccessLife / 1000, Scope: scope}
	// Sweep what can no longer matter. A swapped renewal token is kept until it would have
	// expired, so that a second use of it is noticed.
	if _, err := tx.ExecContext(ctx, `DELETE FROM remote_token WHERE expires_at < ?`, now); err != nil {
		return RemoteTokens{}, err
	}
	for _, row := range []struct {
		secret, kind string
		life         int64
	}{{out.Access, tokenAccess, RemoteAccessLife}, {out.Refresh, tokenRefresh, RemoteRefreshLife}} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO remote_token (hash, grant_id, kind, expires_at) VALUES (?, ?, ?, ?)`,
			tokenHash(row.secret), grantID, row.kind, now+row.life); err != nil {
			return RemoteTokens{}, err
		}
	}
	// Last, now that this connection holds its new pair: end the ones that hold none.
	if err := tidyRemote(ctx, tx, now); err != nil {
		return RemoteTokens{}, err
	}
	return out, nil
}

// workingGrant reads a grant and says whether it still stands for the door as it is now.
func workingGrant(ctx context.Context, tx interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, st RemoteState, id string) (g RemoteGrant, clientID string, ok bool, err error) {
	var resource string
	var ended int64
	err = tx.QueryRowContext(ctx, `SELECT id, name, site, scope, client_id, resource, coalesce(ended_at, 0), coalesce(last_used_at, 0) FROM remote_grant WHERE id = ?`, id).
		Scan(&g.ID, &g.Name, &g.Site, &g.Scope, &clientID, &resource, &ended, &g.LastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return g, "", false, nil
	}
	if err != nil {
		return g, "", false, err
	}
	return g, clientID, ended == 0 && st.Open() && resource == st.Resource(), nil
}

// OpenRemoteTokens hands a newly approved connection its first tokens. The door calls it once,
// when the app swaps its one-time code. A connection that already holds tokens gets none: the
// code was used before, which the door treats as a leak.
func (s *Service) OpenRemoteTokens(ctx context.Context, grantID, clientID string) (RemoteTokens, error) {
	var out RemoteTokens
	now := s.nowMS()
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		st, err := loadRemote(ctx, tx)
		if err != nil {
			return err
		}
		g, owner, ok, err := workingGrant(ctx, tx, st, grantID)
		if err != nil {
			return err
		}
		if !ok || owner != clientID {
			return errRemoteRefused
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM remote_token WHERE grant_id = ?`, grantID).Scan(&n); err != nil {
			return err
		}
		if n > 0 || g.LastUsedAt != 0 {
			return errRemoteRefused
		}
		if _, err := tx.ExecContext(ctx, `UPDATE remote_grant SET last_used_at = ? WHERE id = ?`, now, grantID); err != nil {
			return err
		}
		out, err = issueRemote(ctx, tx, grantID, g.Scope, now)
		return err
	})
	if err != nil {
		return RemoteTokens{}, err
	}
	return out, nil
}

// RenewRemoteTokens swaps a renewal token for a new pair. A renewal token works once. If one is
// used a second time, a copy of it is loose, and rolly cannot tell the thief from the app: the
// whole connection ends.
func (s *Service) RenewRemoteTokens(ctx context.Context, clientID, secret string) (RemoteTokens, error) {
	if !strings.HasPrefix(secret, RemoteRefreshPrefix) || len(secret) > 200 {
		return RemoteTokens{}, errRemoteRefused
	}
	// Anyone can call this with junk, as often as they like. Junk is turned away here, by reading
	// only, so it never takes the one place in line for writing that the owner's screens share.
	hash := tokenHash(secret)
	var known int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM remote_token WHERE hash = ? AND kind = ?`, hash, tokenRefresh).Scan(&known); err != nil {
		return RemoteTokens{}, err
	}
	if known == 0 {
		return RemoteTokens{}, errRemoteRefused
	}
	var out RemoteTokens
	now := s.nowMS()
	refused := false
	err := s.db.Write(ctx, func(tx *sql.Tx) error {
		st, err := loadRemote(ctx, tx)
		if err != nil {
			return err
		}
		var grantID string
		var expires, used int64
		err = tx.QueryRowContext(ctx, `SELECT grant_id, expires_at, coalesce(used_at, 0) FROM remote_token WHERE hash = ? AND kind = ?`, hash, tokenRefresh).Scan(&grantID, &expires, &used)
		if errors.Is(err, sql.ErrNoRows) {
			refused = true
			return nil
		}
		if err != nil {
			return err
		}
		g, owner, ok, err := workingGrant(ctx, tx, st, grantID)
		if err != nil {
			return err
		}
		if !ok || owner != clientID || expires <= now {
			refused = true
			return nil
		}
		if used != 0 {
			refused = true
			return endRemoteGrant(ctx, tx, grantID, now, "A renewal token was used twice, so a copy of it may be loose.")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE remote_token SET used_at = ? WHERE hash = ?`, now, hash); err != nil {
			return err
		}
		// The access tokens the old pair carried stop with it.
		if _, err := tx.ExecContext(ctx, `DELETE FROM remote_token WHERE grant_id = ? AND kind = ?`, grantID, tokenAccess); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE remote_grant SET last_used_at = ? WHERE id = ?`, now, grantID); err != nil {
			return err
		}
		out, err = issueRemote(ctx, tx, grantID, g.Scope, now)
		return err
	})
	if err != nil {
		return RemoteTokens{}, err
	}
	if refused {
		return RemoteTokens{}, errRemoteRefused
	}
	return out, nil
}

// RemoteActor works out who an access token belongs to. The remote door calls it on every request.
// A local token is not known here, and TokenActor does not know a remote one: the two never cross.
func (s *Service) RemoteActor(ctx context.Context, secret string) (Actor, error) {
	if !strings.HasPrefix(secret, RemoteAccessPrefix) || len(secret) > 200 {
		return Actor{}, errRemoteRefused
	}
	st, err := s.Remote(ctx)
	if err != nil {
		return Actor{}, err
	}
	if !st.Open() {
		return Actor{}, errRemoteOff
	}
	now := s.nowMS()
	var grantID string
	var expires int64
	err = s.db.Reader().QueryRowContext(ctx, `SELECT grant_id, expires_at FROM remote_token WHERE hash = ? AND kind = ?`, tokenHash(secret), tokenAccess).Scan(&grantID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Actor{}, errRemoteRefused
	}
	if err != nil {
		return Actor{}, err
	}
	g, _, ok, err := workingGrant(ctx, s.db.Reader(), st, grantID)
	if err != nil {
		return Actor{}, err
	}
	if !ok || expires <= now {
		return Actor{}, errRemoteRefused
	}
	if now-g.LastUsedAt >= lastUsedEvery {
		err := s.db.Write(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE remote_grant SET last_used_at = ? WHERE id = ? AND ended_at IS NULL`, now, grantID)
			return err
		})
		if err != nil {
			return Actor{}, err
		}
	}
	return Agent(g.Name, g.ID, g.Scope == ScopeRead), nil
}
