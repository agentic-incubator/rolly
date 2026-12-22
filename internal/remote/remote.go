// Package remote is the remote door: the few web addresses a hosted chat app needs to sign in to
// rolly and then ask it things, through a tunnel the owner runs (ADR-007).
//
// It is served on a port of its own, and that port serves nothing else. A tunnel makes a
// stranger's request arrive from this computer, so nothing here trusts where a request seems to
// come from, or what address it names. What it trusts:
//
//   - the public address the owner typed into set-up, which every published address is built from;
//   - the owner's Approve, pressed in the set-up screens on the main port, which this door cannot
//     reach;
//   - a token rolly made for a connection the owner approved.
//
// The sign-in is OAuth 2.1 with PKCE, written to the MCP authorization rules of 2026-07-28. The
// sentences the code relies on are quoted beside it. Everything that decides or stores is in
// internal/core (remote.go). This package holds only what lasts minutes: requests waiting for the
// owner, and one-time codes.
package remote

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/mcp"
)

// How long the short-lived things last, and how many there may be.
const (
	requestLife = 5 * time.Minute  // a sign-in waiting for the owner
	connectLife = 10 * time.Minute // how long new apps are taken after the owner says "connect an app"
	codeLife    = time.Minute      // a one-time code waiting to be swapped for tokens
	maxWaiting  = 10               // sign-ins waiting at once; strangers can start them
	maxBody     = 16 << 10         // the largest sign-in request rolly reads
	maxField    = 2000             // the longest single value in one
)

// The addresses, after the public address.
const (
	pathResourceMeta = "/.well-known/oauth-protected-resource"
	pathServerMeta   = "/.well-known/oauth-authorization-server"
	pathRegister     = "/register"
	pathAuthorize    = "/authorize"
	pathWait         = "/authorize/wait"
	pathStyle        = "/authorize/style.css"
	pathToken        = "/token"
)

// The cookie that ties a sign-in to the browser that started it. The "__Host-" start makes a
// browser refuse it unless this exact site set it, over HTTPS: a neighbouring site on a shared
// tunnel name cannot plant one.
const cookieName = "__Host-rolly_signin"

//go:embed wait.html
var waitHTML string

//go:embed style.css
var styleCSS []byte

var waitPage = template.Must(template.New("wait").Parse(waitHTML))

// Door is the remote door. Make one with New.
type Door struct {
	core *core.Service
	mcp  *mcp.Server
	now  func() time.Time
	log  io.Writer

	logMu sync.Mutex

	mu      sync.Mutex
	waiting map[string]*request // by id
	codes   map[string]*signIn  // by the fingerprint of the one-time code
	counts  map[string]*window  // how busy each address has been
	tidied  time.Time           // when dead connections were last looked for

	// New apps and new sign-ins are taken only until takingUntil, and only at the public address
	// the owner opened that time for. Both start empty: a door that has just started takes none.
	takingUntil time.Time
	takingFor   string

	newCode func() (string, error) // makes a short code; a test may swap it
}

// request is one sign-in waiting for the owner's answer.
type request struct {
	id        string // long and random: only the browser that started it knows it
	public    string // what the owner's screens call it, to refuse it; it opens nothing
	code      string // short: shown to the browser that started it, and typed by the owner to approve
	browser   string // fingerprint of the cookie the starting browser holds
	clientID  string
	appName   string // the app's own words
	redirect  string
	site      string
	state     string
	challenge string
	asked     string // what the app asked to be allowed
	started   time.Time
	expires   time.Time
	answer    string // "", "yes" or "no"
	grantID   string
}

// signIn is a one-time code, handed to the app through the owner's browser.
type signIn struct {
	grantID   string
	clientID  string
	redirect  string
	challenge string
	expires   time.Time
	used      bool
}

type window struct {
	start time.Time
	n     int
}

// New makes the door. log gets one line per thing that happened, with no secrets in it.
func New(svc *core.Service, server *mcp.Server, now func() time.Time, log io.Writer) *Door {
	if now == nil {
		now = time.Now
	}
	return &Door{core: svc, mcp: server, now: now, log: log, newCode: shortCode,
		waiting: map[string]*request{}, codes: map[string]*signIn{}, counts: map[string]*window{}}
}

func (d *Door) logf(format string, args ...any) {
	if d.log != nil {
		d.logMu.Lock()
		defer d.logMu.Unlock()
		_, _ = fmt.Fprintf(d.log, "remote: "+format+"\n", args...)
	}
}

func fingerprint(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func random(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// The letters and digits a short code is made of: none that look like another.
const codeLetters = "ABCDEFGHJKMNPQRSTVWXYZ23456789"

func shortCode() (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 0, 7)
	for i, x := range b {
		if i == 3 {
			out = append(out, '-')
		}
		out = append(out, codeLetters[int(x)%len(codeLetters)])
	}
	return string(out), nil
}

// cleanCode is a short code as it is compared: capitals, with no dash and no spaces, so the
// owner may type it any of those ways.
func cleanCode(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' {
			r -= 'a' - 'A'
		}
		if strings.ContainsRune(codeLetters, r) {
			return r
		}
		return -1
	}, text)
}

// busy counts one more request to an address and says whether that is too many for this minute.
// Every request arrives from the tunnel, so there is no caller to count by: the limit is on the
// address as a whole.
func (d *Door) busy(what string, perMinute int) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	w := d.counts[what]
	if w == nil || now.Sub(w.start) >= time.Minute {
		w = &window{start: now}
		d.counts[what] = w
	}
	w.n++
	return w.n > perMinute
}

// ErrNotOpen is the answer when the owner asks to connect an app while the door is not open.
var ErrNotOpen = fmt.Errorf("%w: the remote door is not open. Switch it on, give it its public address, and start rolly again", core.ErrInvalid)

// TakeNew is the owner saying "I am about to connect an app". For the next ten minutes an app may
// introduce itself and start a sign-in. At every other time the door turns both away, so a
// stranger who knows the address cannot put a request in front of the owner, or send the owner to
// a sign-in page, at a moment of the stranger's choosing. Apps already approved are not touched by
// this: they need neither address. Only the set-up screens, on the main port, call this.
func (d *Door) TakeNew(ctx context.Context) (time.Time, error) {
	st, err := d.core.Remote(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if !st.Open() {
		return time.Time{}, ErrNotOpen
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.takingUntil, d.takingFor = d.now().Add(connectLife), st.Address
	d.logf("the owner is connecting an app: new sign-ins are taken for ten minutes")
	return d.takingUntil, nil
}

// StopTakingNew ends that time early.
func (d *Door) StopTakingNew() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.takingUntil, d.takingFor = time.Time{}, ""
}

// TakingNewUntil says until when new apps and new sign-ins are taken. The zero time means they are
// not. A change of public address ends it, as it ends everything else.
func (d *Door) TakingNewUntil(st core.RemoteState) time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !st.Open() || d.takingFor != st.Address || !d.now().Before(d.takingUntil) {
		// Once it is seen to be over it stays over, whatever the settings are changed to next.
		d.takingUntil, d.takingFor = time.Time{}, ""
		return time.Time{}
	}
	return d.takingUntil
}

// What a browser is told when it arrives to start a sign-in and the owner has not asked for one.
const notTaking = `rolly is not taking new connections right now.

If a link, an email or a message brought you here, close this page. Someone else may be trying to connect their own account to your rolodex.

If you are connecting a chat app yourself: on the computer that runs rolly, open Agents and press "Connect an app" under Remote door. Then start again from inside the chat app, not from this page and not from a link.`

// Handler is everything the remote port serves.
func (d *Door) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(pathResourceMeta, d.resourceMeta)
	mux.HandleFunc(pathResourceMeta+core.RemotePath, d.resourceMeta)
	mux.HandleFunc(pathServerMeta, d.serverMeta)
	mux.HandleFunc(pathRegister, d.register)
	mux.HandleFunc(pathAuthorize, d.authorize)
	mux.HandleFunc(pathWait, d.wait)
	mux.HandleFunc(pathStyle, d.style)
	mux.HandleFunc(pathToken, d.token)
	mux.HandleFunc(core.RemotePath, d.agents)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("Cache-Control", "no-store")
		head.Set("Pragma", "no-cache")
		head.Set("X-Content-Type-Options", "nosniff")
		head.Set("Referrer-Policy", "no-referrer")
		head.Set("X-Frame-Options", "DENY")
		head.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		st, err := d.core.Remote(r.Context())
		if err != nil {
			d.logf("could not read the switch")
			plain(w, http.StatusInternalServerError, "rolly could not answer.")
			return
		}
		// Off means off: every address here answers as if nothing were there.
		if !st.Open() {
			d.StopTakingNew()
			plain(w, http.StatusNotFound, "Nothing here.")
			return
		}
		d.sweep(r.Context())
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)))
	})
}

type stateKey struct{}

func door(r *http.Request) core.RemoteState {
	st, _ := r.Context().Value(stateKey{}).(core.RemoteState)
	return st
}

func plain(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, msg+"\n")
}

func sendJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// oauthError is the error shape OAuth asks for (RFC 6749, section 5.2).
func oauthError(w http.ResponseWriter, status int, code, msg string) {
	sendJSON(w, status, map[string]string{"error": code, "error_description": msg})
}

func only(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method == method {
		return true
	}
	w.Header().Set("Allow", method)
	plain(w, http.StatusMethodNotAllowed, "This address takes "+method+" only.")
	return false
}

// Tidy ends the connections that can no longer work, such as one approved just before rolly was
// stopped. It looks at most once a minute. rolly calls it at the start; the door does afterwards.
func (d *Door) Tidy(ctx context.Context) {
	now := d.now()
	d.mu.Lock()
	due := d.tidied.IsZero() || now.Sub(d.tidied) >= time.Minute || now.Before(d.tidied)
	if due {
		d.tidied = now
	}
	d.mu.Unlock()
	if !due {
		return
	}
	if err := d.core.TidyRemote(context.WithoutCancel(ctx)); err != nil {
		d.logf("could not tidy the connections")
	}
}

// sweep forgets what has run out. An approval nobody collected is ended in the rulebook too, so
// the owner's list never shows a connection that was never made.
func (d *Door) sweep(ctx context.Context) {
	// The caller may hang up at any moment. What is forgotten here must still be ended there.
	ctx = context.WithoutCancel(ctx)
	d.Tidy(ctx)
	now := d.now()
	var orphans []string
	d.mu.Lock()
	for id, rq := range d.waiting {
		if now.After(rq.expires) && rq.answer != "busy" {
			if rq.answer == "yes" {
				orphans = append(orphans, rq.grantID)
			}
			delete(d.waiting, id)
		}
	}
	for key, c := range d.codes {
		if now.After(c.expires) {
			if !c.used {
				orphans = append(orphans, c.grantID)
			}
			delete(d.codes, key)
		}
	}
	d.mu.Unlock()
	for _, id := range orphans {
		if err := d.core.StopRemoteGrant(ctx, id, "The app never finished signing in."); err != nil {
			d.logf("could not tidy an unfinished sign-in")
		}
	}
}

// ------------------------------------------------------------------------------------ metadata

// The scopes a connection can have. The owner picks which when approving, whatever the app asks.
var scopes = []string{core.ScopeRead, core.ScopeWrite}

// resourceMeta is RFC 9728: where to sign in for this server. "MCP servers MUST implement OAuth
// 2.0 Protected Resource Metadata", and it "MUST include the authorization_servers field".
func (d *Door) resourceMeta(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodGet) {
		return
	}
	st := door(r)
	sendJSON(w, http.StatusOK, map[string]any{
		"resource":                 st.Resource(),
		"authorization_servers":    []string{st.Address},
		"scopes_supported":         scopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "rolly",
	})
}

// serverMeta is RFC 8414: how to sign in. A client "MUST refuse to proceed" when
// code_challenge_methods_supported is absent, and must use S256.
func (d *Door) serverMeta(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodGet) {
		return
	}
	a := door(r).Address
	sendJSON(w, http.StatusOK, map[string]any{
		"issuer":                                a,
		"authorization_endpoint":                a + pathAuthorize,
		"token_endpoint":                        a + pathToken,
		"registration_endpoint":                 a + pathRegister,
		"response_types_supported":              []string{"code"},
		"response_modes_supported":              []string{"query"},
		"grant_types_supported":                 []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      scopes,
		// RFC 9207: rolly names itself in every answer it sends back through the browser.
		"authorization_response_iss_parameter_supported": true,
	})
}

// ----------------------------------------------------------------------------------- register

// register is RFC 7591: an app introduces itself. It is given nothing but an id. rolly records
// where the app may send the owner's browser back to, and takes only addresses on its fixed list.
func (d *Door) register(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodPost) {
		return
	}
	// First of all, before anything is read, counted or recorded: is the owner connecting an app?
	if d.TakingNewUntil(door(r)).IsZero() {
		oauthError(w, http.StatusForbidden, "access_denied", "rolly is not taking new apps right now. In rolly, open Agents and press Connect an app, then try again.")
		return
	}
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "Send the registration as JSON.")
		return
	}
	var in struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_client_metadata", "The registration could not be read.")
		return
	}
	// Only an introduction that could be recorded counts toward the limit, so a stranger's junk
	// does not shut out a real app.
	if len(in.Redirects) == 0 || len(in.Redirects) > 5 {
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "Name between one and five addresses to return to.")
		return
	}
	for _, uri := range in.Redirects {
		if !core.RemoteRedirectAllowed(uri) {
			oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "rolly only signs in apps that return to an address on its list.")
			return
		}
	}
	if d.busy("register", 20) {
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many apps are introducing themselves. Try again in a minute.")
		return
	}
	c, err := d.core.RegisterRemoteClient(r.Context(), in.Name, in.Redirects)
	switch {
	case errors.Is(err, core.ErrNotAllowed), errors.Is(err, core.ErrInvalid):
		oauthError(w, http.StatusBadRequest, "invalid_redirect_uri", "rolly only signs in apps that return to an address on its list.")
		return
	case errors.Is(err, core.ErrUnavailable):
		oauthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many apps are connected to this rolodex. Its owner has to end one first.")
		return
	case err != nil:
		d.logf("an app could not be recorded")
		oauthError(w, http.StatusInternalServerError, "server_error", "rolly could not record the app.")
		return
	}
	d.logf("an app introduced itself")
	sendJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ID,
		"client_id_issued_at":        c.CreatedAt / 1000,
		"client_name":                c.Name,
		"redirect_uris":              c.RedirectURIs,
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	})
}

// ---------------------------------------------------------------------------------- authorize

// challengeOK says whether text is a PKCE S256 challenge: 43 characters of base64url.
func challengeOK(text string) bool {
	if len(text) != 43 {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(text)
	return err == nil
}

// back builds the address the owner's browser is sent back to. "MCP authorization servers SHOULD
// include the iss parameter in authorization responses, including error responses."
func back(st core.RemoteState, redirect, state string, add url.Values) string {
	u, _ := url.Parse(redirect) // it was parsed when the app registered
	q := u.Query()
	for k, v := range add {
		q[k] = v
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", st.Address)
	u.RawQuery = q.Encode()
	return u.String()
}

// authorize is where the app sends the owner's browser to ask for a connection. It checks the
// request, and then waits: rolly has no password to ask for here, and must never show the sign-in
// link on a page the internet can reach. The owner answers in rolly's own set-up screens.
func (d *Door) authorize(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodGet) {
		return
	}
	st := door(r)
	// First of all, before anything is looked up, counted or kept, and before the browser is
	// given a cookie or sent anywhere: is the owner connecting an app?
	if d.TakingNewUntil(st).IsZero() {
		plain(w, http.StatusForbidden, notTaking)
		return
	}
	q := r.URL.Query()
	for _, v := range q {
		if len(v) != 1 || len(v[0]) > maxField {
			plain(w, http.StatusBadRequest, "That sign-in request is not one rolly can read.")
			return
		}
	}
	// Until the app and its return address are known to be good, nothing is sent anywhere:
	// "Authorization servers MUST validate exact redirect URIs against pre-registered values."
	client, err := d.core.RemoteClientByID(r.Context(), q.Get("client_id"))
	if errors.Is(err, core.ErrNotFound) {
		plain(w, http.StatusBadRequest, "rolly does not know the app that sent you here. Remove the connection in the app and add it again.")
		return
	}
	if err != nil {
		d.logf("an app could not be looked up")
		plain(w, http.StatusInternalServerError, "rolly could not answer.")
		return
	}
	redirect := q.Get("redirect_uri")
	known := false
	for _, u := range client.RedirectURIs {
		known = known || u == redirect
	}
	if !known || !core.RemoteRedirectAllowed(redirect) {
		plain(w, http.StatusBadRequest, "The app asked to send you somewhere rolly does not allow, so rolly stopped.")
		return
	}
	state := q.Get("state")
	fail := func(code, msg string) {
		http.Redirect(w, r, back(st, redirect, state, url.Values{"error": {code}, "error_description": {msg}}), http.StatusSeeOther)
	}
	if q.Get("response_type") != "code" {
		fail("unsupported_response_type", "rolly signs apps in with a code only.")
		return
	}
	if q.Get("code_challenge_method") != "S256" || !challengeOK(q.Get("code_challenge")) {
		fail("invalid_request", "rolly needs a PKCE challenge made with S256.")
		return
	}
	// RFC 8707: the token will be made for this rolly's address and no other.
	if res := q.Get("resource"); res != "" && !sameResource(res, st) {
		fail("invalid_target", "That sign-in is for a different address.")
		return
	}
	asked := core.ScopeRead
	for _, s := range strings.Fields(q.Get("scope")) {
		if s == core.ScopeWrite {
			asked = core.ScopeWrite
		}
	}
	if d.busy("authorize", 30) {
		fail("temporarily_unavailable", "Too many sign-ins are being started. Try again in a minute.")
		return
	}
	id, err1 := random(24)
	public, err2 := random(12)
	if err1 != nil || err2 != nil {
		fail("server_error", "rolly could not start the sign-in.")
		return
	}
	// The browser that starts a sign-in is the only one that can finish it.
	browser := ""
	if c, err := r.Cookie(cookieName); err == nil && len(c.Value) >= 20 && len(c.Value) <= 100 {
		browser = c.Value
	} else if browser, err = random(24); err != nil {
		fail("server_error", "rolly could not start the sign-in.")
		return
	}
	u, _ := url.Parse(redirect)
	now := d.now()
	rq := &request{id: id, public: public, browser: fingerprint(browser), clientID: client.ID, appName: client.Name, redirect: redirect,
		site: u.Hostname(), state: state, challenge: q.Get("code_challenge"), asked: asked, started: now, expires: now.Add(requestLife)}
	d.mu.Lock()
	full := len(d.waiting) >= maxWaiting
	// The owner approves by typing the code, so no two waiting sign-ins may share one.
	for try := 0; !full && rq.code == "" && try < 20; try++ {
		code, err := d.newCode()
		if err != nil {
			break
		}
		taken := false
		for _, other := range d.waiting {
			taken = taken || other.code == code
		}
		if !taken {
			rq.code = code
		}
	}
	if !full && rq.code != "" {
		d.waiting[id] = rq
	}
	d.mu.Unlock()
	if full {
		fail("temporarily_unavailable", "Too many sign-ins are waiting. Try again in a few minutes.")
		return
	}
	if rq.code == "" {
		fail("server_error", "rolly could not start the sign-in.")
		return
	}
	d.logf("a sign-in is waiting for the owner (returns to %s)", rq.site)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: browser, Path: "/", MaxAge: int(requestLife / time.Second),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, pathWait+"?r="+url.QueryEscape(id), http.StatusSeeOther)
}

// wait is the page the owner's browser sits on. It asks again every few seconds, and when the
// owner has answered it sends the browser back to the app.
func (d *Door) wait(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodGet) {
		return
	}
	st := door(r)
	gone := func() {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusGone)
		_ = waitPage.Execute(w, map[string]any{"Gone": true})
	}
	id := r.URL.Query().Get("r")
	c, err := r.Cookie(cookieName)
	if err != nil || id == "" || len(id) > 100 {
		gone()
		return
	}
	now := d.now()
	d.mu.Lock()
	rq := d.waiting[id]
	if rq == nil || now.After(rq.expires) || subtle.ConstantTimeCompare([]byte(rq.browser), []byte(fingerprint(c.Value))) != 1 {
		d.mu.Unlock()
		gone()
		return
	}
	switch rq.answer {
	case "no":
		delete(d.waiting, id)
		d.mu.Unlock()
		http.Redirect(w, r, back(st, rq.redirect, rq.state, url.Values{"error": {"access_denied"}, "error_description": {"The owner refused."}}), http.StatusSeeOther)
		return
	case "yes":
		code, err := random(32)
		if err != nil {
			d.mu.Unlock()
			plain(w, http.StatusInternalServerError, "rolly could not finish the sign-in.")
			return
		}
		d.codes[fingerprint(code)] = &signIn{grantID: rq.grantID, clientID: rq.clientID, redirect: rq.redirect, challenge: rq.challenge, expires: now.Add(codeLife)}
		delete(d.waiting, id)
		d.mu.Unlock()
		http.Redirect(w, r, back(st, rq.redirect, rq.state, url.Values{"code": {code}}), http.StatusSeeOther)
		return
	}
	view := map[string]any{"Code": rq.code, "App": rq.appName, "Site": rq.site, "Minutes": int(rq.expires.Sub(now)/time.Minute) + 1}
	d.mu.Unlock()
	w.Header().Set("Refresh", "3")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = waitPage.Execute(w, view)
}

func (d *Door) style(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodGet) {
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	_, _ = w.Write(styleCSS)
}

// ----------------------------------------------------------------- the owner's side of a sign-in

// Waiting is a sign-in as the set-up screens show it. Its short code is not part of it: the owner
// reads that from the browser that started the sign-in and types it, which is what ties their yes
// to their own request and to nobody else's.
type Waiting struct {
	ID      string `json:"id"`
	App     string `json:"app"`  // the app's own words
	Site    string `json:"site"` // where the browser goes back to: checked, not claimed
	Asked   string `json:"asked"`
	Started int64  `json:"started"`
	Expires int64  `json:"expires"`
}

// Waiting lists the sign-ins the owner has not answered, oldest first. Only the set-up screens,
// on the main port, call this and the two below.
func (d *Door) Waiting() []Waiting {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	out := []Waiting{}
	for _, rq := range d.waiting {
		if rq.answer == "" && now.Before(rq.expires) {
			// The long id is never shown: it belongs to the browser that started the sign-in.
			out = append(out, Waiting{ID: rq.public, App: rq.appName, Site: rq.site, Asked: rq.asked,
				Started: rq.started.UnixMilli(), Expires: rq.expires.UnixMilli()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Started < out[j].Started || (out[i].Started == out[j].Started && out[i].ID < out[j].ID)
	})
	return out
}

// ErrGone is the answer when the owner answers a sign-in that has ended.
var ErrGone = fmt.Errorf("%w: that request has ended. Start again in the app", core.ErrNotFound)

// ErrWrongCode is the answer when no waiting sign-in has the code the owner typed.
var ErrWrongCode = fmt.Errorf("%w: no waiting request has that code. Read the code in the browser where you are connecting the app, and type it again. If that page says the request has ended, start again in the app", core.ErrInvalid)

// Approve is the owner saying yes to the sign-in whose code they typed, and picking what the
// connection may do. The code is on the page in the browser that started the sign-in and nowhere
// else, so a request someone else started cannot be approved by mistake, however many are waiting.
// A wrong code changes nothing.
func (d *Door) Approve(ctx context.Context, code, scope string) (core.RemoteGrant, error) {
	typed := cleanCode(code)
	now := d.now()
	d.mu.Lock()
	var rq *request
	for _, c := range d.waiting {
		if c.answer == "" && !now.After(c.expires) && subtle.ConstantTimeCompare([]byte(cleanCode(c.code)), []byte(typed)) == 1 {
			rq = c
		}
	}
	if rq == nil {
		d.mu.Unlock()
		return core.RemoteGrant{}, ErrWrongCode
	}
	rq.answer = "busy" // nobody else answers it while the rulebook is asked
	clientID, redirect := rq.clientID, rq.redirect
	d.mu.Unlock()

	g, err := d.core.ApproveRemote(ctx, core.Owner, clientID, redirect, scope)

	d.mu.Lock()
	defer d.mu.Unlock()
	if err != nil {
		rq.answer = ""
		return core.RemoteGrant{}, err
	}
	rq.answer, rq.grantID = "yes", g.ID
	// One press of "Connect an app" is for one app. Sign-ins already waiting can still be
	// answered; no new one can start until the owner presses again.
	d.takingUntil, d.takingFor = time.Time{}, ""
	// The browser has a minute to come and collect.
	rq.expires = d.now().Add(codeLife)
	d.logf("the owner approved a sign-in (returns to %s)", rq.site)
	return g, nil
}

// Refuse is the owner saying no to one waiting sign-in, named as Waiting names it.
func (d *Door) Refuse(ownerID string) error {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	var rq *request
	for _, c := range d.waiting {
		if ownerID != "" && c.public == ownerID {
			rq = c
		}
	}
	if rq == nil || rq.answer != "" || now.After(rq.expires) {
		return ErrGone
	}
	rq.answer = "no"
	rq.expires = now.Add(codeLife)
	d.logf("the owner refused a sign-in (returns to %s)", rq.site)
	return nil
}

// -------------------------------------------------------------------------------------- token

// token swaps a one-time code, or a renewal token, for tokens. Apps call it directly.
func (d *Door) token(w http.ResponseWriter, r *http.Request) {
	if !only(w, r, http.MethodPost) {
		return
	}
	// There is no limit on how often this address is called. Every caller arrives through the
	// tunnel, so a limit would be one for everybody, and a stranger could use it up to stop an
	// approved app from collecting or renewing its tokens. Nothing here can be guessed: a code or
	// a token is 256 random bits, and a wrong one costs one look-up.
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/x-www-form-urlencoded" {
		oauthError(w, http.StatusBadRequest, "invalid_request", "Send the request as a form.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "The request could not be read.")
		return
	}
	f := r.PostForm
	for _, v := range f {
		if len(v) != 1 || len(v[0]) > maxField {
			oauthError(w, http.StatusBadRequest, "invalid_request", "The request could not be read.")
			return
		}
	}
	st := door(r)
	if res := f.Get("resource"); res != "" && !sameResource(res, st) {
		oauthError(w, http.StatusBadRequest, "invalid_target", "That request is for a different address.")
		return
	}
	clientID := f.Get("client_id")
	if _, err := d.core.RemoteClientByID(r.Context(), clientID); err != nil {
		if errors.Is(err, core.ErrNotFound) {
			// The app's own code reads this as "introduce yourself again".
			oauthError(w, http.StatusBadRequest, "invalid_client", "rolly does not know this app.")
			return
		}
		oauthError(w, http.StatusInternalServerError, "server_error", "rolly could not answer.")
		return
	}
	var tokens core.RemoteTokens
	var err error
	switch f.Get("grant_type") {
	case "authorization_code":
		tokens, err = d.swapCode(r.Context(), clientID, f.Get("code"), f.Get("code_verifier"), f.Get("redirect_uri"), f.Has("redirect_uri"))
	case "refresh_token":
		tokens, err = d.core.RenewRemoteTokens(r.Context(), clientID, f.Get("refresh_token"))
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "rolly swaps a sign-in code or a renewal token, and nothing else.")
		return
	}
	switch {
	case errors.Is(err, core.ErrNotAllowed), errors.Is(err, core.ErrUnavailable):
		// One answer for every code or token that does not work.
		oauthError(w, http.StatusBadRequest, "invalid_grant", "That does not work any more. Connect again from the app.")
		return
	case err != nil:
		d.logf("tokens could not be made")
		oauthError(w, http.StatusInternalServerError, "server_error", "rolly could not answer.")
		return
	}
	d.logf("a connection was given fresh tokens")
	sendJSON(w, http.StatusOK, map[string]any{
		"access_token":  tokens.Access,
		"token_type":    "Bearer",
		"expires_in":    tokens.ExpiresIn,
		"refresh_token": tokens.Refresh,
		"scope":         tokens.Scope,
	})
}

var errRefused = fmt.Errorf("%w: that code does not work", core.ErrNotAllowed)

// swapCode checks a one-time code and its PKCE proof. A code works once: a second try means a
// copy is loose, so the connection it made is ended.
//
// The return address is checked when the app sends it. Older apps do; the newer rules dropped it
// from this step, because the PKCE proof already ties the swap to the app that started the sign-in.
func (d *Door) swapCode(ctx context.Context, clientID, code, verifier, redirect string, sentRedirect bool) (core.RemoteTokens, error) {
	if code == "" || len(verifier) < 43 || len(verifier) > 128 {
		return core.RemoteTokens{}, errRefused
	}
	now := d.now()
	d.mu.Lock()
	c := d.codes[fingerprint(code)]
	if c == nil {
		d.mu.Unlock()
		return core.RemoteTokens{}, errRefused
	}
	if c.used {
		grant := c.grantID
		d.mu.Unlock()
		d.logf("a sign-in code was used twice, so its connection was ended")
		if err := d.core.StopRemoteGrant(context.WithoutCancel(ctx), grant, "A sign-in code was used twice, so a copy of it may be loose."); err != nil {
			return core.RemoteTokens{}, err
		}
		return core.RemoteTokens{}, errRefused
	}
	sum := sha256.Sum256([]byte(verifier))
	proof := base64.RawURLEncoding.EncodeToString(sum[:])
	if now.After(c.expires) || c.clientID != clientID || (sentRedirect && c.redirect != redirect) ||
		subtle.ConstantTimeCompare([]byte(proof), []byte(c.challenge)) != 1 {
		d.mu.Unlock()
		return core.RemoteTokens{}, errRefused
	}
	c.used = true
	grant := c.grantID
	d.mu.Unlock()
	return d.core.OpenRemoteTokens(ctx, grant, clientID)
}

// --------------------------------------------------------------------------------------- mcp

// The Origin values this door takes besides none at all. The apps call from their companies'
// servers, and whether those name an Origin is not written down anywhere we could read, so the two
// sites are let through. It opens nothing to a web page: this door sends no cross-site permission
// headers and refuses the question a browser asks first, so no page can read an answer from it.
var pageOrigins = map[string]bool{"https://claude.ai": true, "https://chatgpt.com": true}

// sameResource says whether an app named this door as the one its token is for (RFC 8707). A
// trailing slash is let through, since apps differ on it.
func sameResource(named string, st core.RemoteState) bool {
	return named == st.Resource() || named == st.Resource()+"/"
}

// bearer takes the token out of an Authorization header. The word before it may be in any case.
func bearer(header string) (string, bool) {
	scheme, rest, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

// agents is MCP for a connection the owner approved. "Invalid or expired tokens MUST receive a
// HTTP 401 response", and the 401 says where to sign in.
func (d *Door) agents(w http.ResponseWriter, r *http.Request) {
	st := door(r)
	if o := r.Header.Get("Origin"); o != "" && o != st.Address && !pageOrigins[o] {
		mcp.Refuse(w, http.StatusForbidden, "That request came from a web page rolly does not know, so rolly refused it.")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		mcp.Refuse(w, http.StatusMethodNotAllowed, "Send MCP requests to this address with POST.")
		return
	}
	challenge := `Bearer realm="rolly", resource_metadata="` + st.Address + pathResourceMeta + core.RemotePath + `", scope="` + core.ScopeRead + `"`
	secret, ok := bearer(r.Header.Get("Authorization"))
	if !ok {
		w.Header().Set("WWW-Authenticate", challenge)
		mcp.Refuse(w, http.StatusUnauthorized, "Sign in first. The address in this answer says where.")
		return
	}
	actor, err := d.core.RemoteActor(r.Context(), secret)
	if errors.Is(err, core.ErrNotAllowed) || errors.Is(err, core.ErrUnavailable) {
		w.Header().Set("WWW-Authenticate", challenge+`, error="invalid_token"`)
		mcp.Refuse(w, http.StatusUnauthorized, "That token does not work. Sign in again.")
		return
	}
	if err != nil {
		d.logf("could not check a token")
		mcp.Refuse(w, http.StatusInternalServerError, "rolly could not check the token.")
		return
	}
	d.mcp.ServeFor(w, r, actor)
}
