// Package web is rolly's browser app: the screens (plain HTML, CSS and JavaScript, built into the
// program) and the small API they call. Every read and change goes through internal/core.
//
// The safety rules, each enforced on every request:
//
//   - rolly answers only when asked by its own address on this computer. A request that names any
//     other host is refused, which stops a web site from reaching rolly by pointing a name at
//     127.0.0.1.
//   - A request that changes something must come from rolly's own page (its Origin must be rolly's
//     address), and where the browser says how the request came about, it must be the same origin.
//   - Everything except the empty page shell, its styles, its script and its fonts needs a signed-in
//     session.
//   - Pages may load scripts, styles, fonts and pictures from rolly only. Nothing is fetched from the
//     internet.
package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/agentic-incubator/rolly/internal/auth"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/export"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/intake"
	"github.com/agentic-incubator/rolly/internal/mcp"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/remote"
	"github.com/agentic-incubator/rolly/internal/store"
)

//go:embed static
var staticFiles embed.FS

// Sizes of what a browser may send.
const (
	maxJSON   = 1 << 20   // a form
	maxPhoto  = 2 << 20   // one photo, already shrunk by the page
	maxImport = 128 << 20 // a connections file or a photos file
)

// Config is what the web app needs.
type Config struct {
	Core    *core.Service
	DB      *store.DB
	Folders intake.Folders
	Now     func() time.Time
	Log     io.Writer // failures are noted here; contact details never are
	Version string    // this rolly's version, told to agents that connect
	// AgentCommand is what an agent runs to open this same rolodex, shown in set-up.
	AgentCommand string

	// Hunter.io (ADR-008): where its key is kept. HunterURL is empty except in tests.
	HunterKeys hunter.Keys
	HunterURL  string

	// The remote door (ADR-007). Remote is nil when this rolly has none. RemoteLocal is where its
	// port is open on this computer, or "" when the door was off as rolly started.
	Remote      *remote.Door
	RemoteLocal string
}

// Server is the web app.
type Server struct {
	cfg    Config
	gate   *auth.Gate
	static fs.FS
	enrich *enrich.Service
}

// New makes the web app and its sign-in code.
func New(cfg Config) (*Server, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	gate, err := auth.NewGate(cfg.Now)
	if err != nil {
		return nil, err
	}
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, gate: gate, static: static, enrich: newEnrich(cfg)}, nil
}

// Code returns the sign-in code. `rolly serve` shows it, inside a link, to the person who started it.
func (s *Server) Code() string { return s.gate.Code() }

// SignInURL is the link that opens rolly already signed in. The code sits after the # so the browser
// never sends it in a request line, where it could end up in a log.
func SignInURL(port int, code string) string {
	return fmt.Sprintf("http://127.0.0.1:%d/#key=%s", port, code)
}

type handler struct {
	*Server
	port   int
	cookie string
	hosts  map[string]bool
}

// Handler returns the web app for a server listening on 127.0.0.1 at port.
func (s *Server) Handler(port int) http.Handler {
	h := &handler{Server: s, port: port, cookie: "rolly_session_" + strconv.Itoa(port), hosts: map[string]bool{}}
	for _, name := range []string{"127.0.0.1", "localhost"} {
		h.hosts[name+":"+strconv.Itoa(port)] = true
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.shell)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.HandlerFunc(h.asset)))
	mux.HandleFunc("POST /api/signin", h.signIn)
	api := func(pattern string, fn func(http.ResponseWriter, *http.Request) error) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !h.signedIn(r) {
				fail(w, http.StatusUnauthorized, "Sign in first: open the link that rolly printed when it started.")
				return
			}
			if err := fn(w, r); err != nil {
				h.failWith(w, r, err)
			}
		})
	}
	api("POST /api/signout", h.signOut)
	api("GET /api/boot", h.boot)
	api("GET /api/revision", h.revision)
	api("GET /api/people", h.list)
	api("POST /api/people", h.add)
	api("GET /api/people/{id}", h.card)
	api("POST /api/people/{id}/mine", h.setMine)
	api("POST /api/people/{id}/edit", h.saveEdit)
	api("POST /api/people/{id}/restore", h.restore)
	api("POST /api/people/{id}/hidden", h.setHidden)
	api("PUT /api/people/{id}/photo", h.setPhoto)
	api("DELETE /api/people/{id}/photo", h.removePhoto)
	api("POST /api/people/{id}/log", h.logAdd)
	api("PUT /api/people/{id}/log/{entry}", h.logUpdate)
	api("DELETE /api/people/{id}/log/{entry}", h.logRemove)
	api("POST /api/people/{id}/invite-sent", h.inviteSent)
	api("POST /api/undo", h.undo)
	api("GET /api/merge", h.mergePreview)
	api("POST /api/merge", h.merge)
	api("POST /api/unmerge", h.unmerge)
	api("POST /api/import/{kind}", h.importFile)
	api("GET /api/export", h.export)
	api("GET /photos/{file}", h.photo)
	h.adminRoutes(mux, api)
	h.patternRoutes(mux, api)
	// The door for agents has rules of its own (internal/mcp/http.go): a token instead of a
	// signed-in browser, and no web page at all. Nothing else is reachable with a token, and the
	// door is not reachable with a browser's session.
	agents := mcp.HTTP{Server: mcp.New(s.cfg.Core, s.cfg.Version, s.cfg.Log), Hosts: h.hosts}
	pages := h.guard(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if throughProxy(r) {
			w.Header().Set("Cache-Control", "no-store")
			fail(w, http.StatusForbidden, "This address is for this computer only, and that request came through a proxy or a tunnel. If you run a tunnel, point it at the remote door's own port: rolly's set-up screens, under Agents, say which.")
			return
		}
		if r.URL.Path == mcp.Path {
			agents.ServeHTTP(w, r)
			return
		}
		pages.ServeHTTP(w, r)
	})
}

// guard applies the rules that hold for every request.
func (h *handler) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := w.Header()
		head.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' blob:; font-src 'self'; connect-src 'self'; form-action 'none'; base-uri 'none'; frame-ancestors 'none'")
		head.Set("X-Content-Type-Options", "nosniff")
		head.Set("Referrer-Policy", "no-referrer")
		head.Set("Cross-Origin-Resource-Policy", "same-origin")
		head.Set("Cross-Origin-Opener-Policy", "same-origin")
		head.Set("Cache-Control", "no-store")
		if !h.hosts[r.Host] {
			fail(w, http.StatusForbidden, "rolly only answers at its own address on this computer.")
			return
		}
		origin := "http://" + r.Host
		// Browsers say how a request came about. Anything but "from this very page" or "typed by
		// the person" is another site reaching in.
		if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
			fail(w, http.StatusForbidden, "That request came from another site, so rolly refused it.")
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			if o := r.Header.Get("Origin"); o != "" && o != origin {
				fail(w, http.StatusForbidden, "That request came from another site, so rolly refused it.")
				return
			}
		default:
			if r.Header.Get("Origin") != origin {
				fail(w, http.StatusForbidden, "A change must come from rolly's own page.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handler) signedIn(r *http.Request) bool {
	c, err := r.Cookie(h.cookie)
	return err == nil && h.gate.Valid(c.Value)
}

type apiError struct {
	Error string `json:"error"`
}

func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(apiError{msg})
}

// errTooBig and errBadForm are problems with what the browser sent.
var (
	errTooBig  = errors.New("that is larger than rolly accepts")
	errBadForm = errors.New("rolly could not read what the page sent")
)

// failWith turns an error from the rulebook into an answer. What went wrong is said in plain words
// when it is the caller's doing; anything else is noted for the person running rolly and answered
// with a general message, so no contact text is echoed from an unexpected failure.
func (h *handler) failWith(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, core.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, core.ErrInvalid), errors.Is(err, errBadForm):
		status = http.StatusBadRequest
	case errors.Is(err, core.ErrNotAllowed):
		status = http.StatusForbidden
	case errors.Is(err, core.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, core.ErrUnavailable):
		status = http.StatusServiceUnavailable
	case errors.Is(err, errTooBig):
		status = http.StatusRequestEntityTooLarge
	}
	if status == http.StatusInternalServerError {
		fmt.Fprintf(h.cfg.Log, "rolly serve: %s %s failed: %v\n", r.Method, r.URL.Path, err)
		fail(w, status, "Something went wrong inside rolly. The window where rolly is running says what.")
		return
	}
	fail(w, status, sentence(err.Error()))
}

// sentence tidies an error for showing: the rulebook's sentinel prefixes ("not valid: ") are dropped
// and the first letter is made a capital.
func sentence(msg string) string {
	for _, prefix := range []string{core.ErrInvalid.Error(), core.ErrNotFound.Error(), core.ErrNotAllowed.Error(), core.ErrConflict.Error(), core.ErrUnavailable.Error(), errBadForm.Error()} {
		msg = strings.TrimPrefix(msg, prefix+": ")
	}
	if msg == "" {
		return msg
	}
	if !strings.ContainsAny(msg[len(msg)-1:], ".!?") {
		msg += "."
	}
	return strings.ToUpper(msg[:1]) + msg[1:]
}

func send(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(v)
}

func read(w http.ResponseWriter, r *http.Request, into any) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return fmt.Errorf("%w: %v", errBadForm, err)
	}
	return nil
}

func body(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, fmt.Errorf("%w (%d MB at most)", errTooBig, limit>>20)
	}
	return data, err
}

// ---- the page shell and its files ----

func (h *handler) shell(w http.ResponseWriter, r *http.Request) {
	h.serveStatic(w, r, "index.html")
}

func (h *handler) asset(w http.ResponseWriter, r *http.Request) {
	h.serveStatic(w, r, r.URL.Path)
}

func (h *handler) serveStatic(w http.ResponseWriter, r *http.Request, name string) {
	data, err := fs.ReadFile(h.static, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctype := mime.TypeByExtension(filepath.Ext(name))
	switch filepath.Ext(name) {
	case ".js":
		ctype = "text/javascript; charset=utf-8"
	case ".css":
		ctype = "text/css; charset=utf-8"
	case ".html":
		ctype = "text/html; charset=utf-8"
	case ".woff2":
		ctype = "font/woff2"
	case ".txt":
		ctype = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", ctype)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// ---- signing in ----

func (h *handler) signIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := read(w, r, &in); err != nil {
		h.failWith(w, r, err)
		return
	}
	token, ok := h.gate.SignIn(strings.TrimSpace(in.Code))
	if !ok {
		fail(w, http.StatusUnauthorized, "That sign-in code is not right. Use the link rolly printed when it was last started.")
		return
	}
	http.SetCookie(w, h.sessionCookie(token, int(auth.SessionLife/time.Second)))
	_ = send(w, map[string]bool{"ok": true})
}

// sessionCookie is the cookie that keeps this browser signed in. Scripts cannot read it and no other
// site can send it. It is not marked Secure, because rolly answers over plain http on this computer
// only, and some browsers refuse a Secure cookie there.
func (h *handler) sessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: h.cookie, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: maxAge} //nolint:gosec // G124: see above
}

func (h *handler) signOut(w http.ResponseWriter, r *http.Request) error {
	h.enrich.Forget() // strangers' details from a search are not left waiting
	if c, err := r.Cookie(h.cookie); err == nil {
		h.gate.SignOut(c.Value)
	}
	http.SetCookie(w, h.sessionCookie("", -1))
	return send(w, map[string]bool{"ok": true})
}

// ---- reading ----

type linkedInStatus struct {
	Total   int `json:"total"`
	Matched int `json:"matched"`
	Alone   int `json:"alone"`
}

func (h *handler) boot(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	m, err := h.cfg.Core.Meta(ctx)
	if err != nil {
		return err
	}
	rev, err := h.cfg.Core.Revision(ctx)
	if err != nil {
		return err
	}
	var li linkedInStatus
	if li.Total, li.Matched, li.Alone, err = h.cfg.Core.LinkedInStatus(ctx); err != nil {
		return err
	}
	size, _ := strconv.Atoi(m.Setting(meta.SettingPageSize))
	if size < 1 || size > core.MaxFind {
		size = core.MaxFind
	}
	return send(w, map[string]any{"meta": m, "sorts": core.Sorts, "revision": rev, "linkedin": li, "page_size": size,
		"today": h.cfg.Now().In(h.cfg.Core.Zone).Format("2006-01-02")})
}

func (h *handler) revision(w http.ResponseWriter, r *http.Request) error {
	rev, err := h.cfg.Core.Revision(r.Context())
	if err != nil {
		return err
	}
	return send(w, map[string]int64{"revision": rev})
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) error {
	v := r.URL.Query()
	q := core.ListQuery{Search: v.Get("q"), Sources: v["source"], View: v.Get("view"), Details: v.Get("details"), Sort: v.Get("sort"),
		IncludeStaff: v.Get("staff") == "1", Reverse: v.Get("reverse") == "1"}
	q.Offset, _ = strconv.Atoi(v.Get("offset"))
	q.Limit, _ = strconv.Atoi(v.Get("limit"))
	res, err := h.cfg.Core.List(r.Context(), q)
	if err != nil {
		return err
	}
	return send(w, res)
}

func (h *handler) card(w http.ResponseWriter, r *http.Request) error {
	c, err := h.cfg.Core.Card(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return send(w, c)
}

var photoName = regexp.MustCompile(`^[0-9a-f]{16,64}\.(jpg|jpeg|png|webp)$`)

func (h *handler) photo(w http.ResponseWriter, r *http.Request) error {
	name := r.PathValue("file")
	if !photoName.MatchString(name) {
		return fmt.Errorf("%w: there is no photo %q", core.ErrNotFound, name)
	}
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable") // a photo's name is made from its contents
	http.ServeFile(w, r, filepath.Join(h.cfg.Folders.Photos, name))
	return nil
}

// ---- changing ----

type changed struct {
	Change int64  `json:"change,omitempty"` // the journal row, for undo
	ID     string `json:"id,omitempty"`
}

func (h *handler) add(w http.ResponseWriter, r *http.Request) error {
	id, change, err := h.cfg.Core.AddContact(r.Context(), core.Owner, "")
	if err != nil {
		return err
	}
	return send(w, changed{Change: change, ID: id})
}

func (h *handler) setMine(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Field string `json:"field"`
		Value any    `json:"value"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.SetMine(r.Context(), core.Owner, r.PathValue("id"), in.Field, in.Value)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) saveEdit(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Fields  map[string]any `json:"fields"`
		Sources *[]struct {
			Source string `json:"source"`
			Detail string `json:"detail"`
		} `json:"sources"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	patch := core.EditPatch{Fields: in.Fields}
	if in.Sources != nil {
		lines := make([]core.SourceEdit, 0, len(*in.Sources))
		for _, l := range *in.Sources {
			lines = append(lines, core.SourceEdit{Source: l.Source, Detail: l.Detail})
		}
		patch.Sources = &lines
	}
	change, err := h.cfg.Core.SaveEdit(r.Context(), core.Owner, r.PathValue("id"), patch)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) restore(w http.ResponseWriter, r *http.Request) error {
	change, err := h.cfg.Core.RestoreOriginal(r.Context(), core.Owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) setHidden(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Hidden bool `json:"hidden"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.SetHidden(r.Context(), core.Owner, r.PathValue("id"), in.Hidden)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) setPhoto(w http.ResponseWriter, r *http.Request) error {
	data, err := body(w, r, maxPhoto)
	if err != nil {
		return err
	}
	ctype, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	change, err := h.cfg.Core.SetPhoto(r.Context(), core.Owner, r.PathValue("id"), data, ctype)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) removePhoto(w http.ResponseWriter, r *http.Request) error {
	change, err := h.cfg.Core.RemovePhoto(r.Context(), core.Owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

type entryForm struct {
	Date string `json:"date"`
	Type string `json:"type"`
	Text string `json:"text"`
}

func (h *handler) logAdd(w http.ResponseWriter, r *http.Request) error {
	var in entryForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	it, change, err := h.cfg.Core.LogInteraction(r.Context(), core.Owner, r.PathValue("id"), core.EntryInput(in))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change, ID: it.ID})
}

func (h *handler) logUpdate(w http.ResponseWriter, r *http.Request) error {
	var in entryForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.UpdateInteraction(r.Context(), core.Owner, r.PathValue("id"), r.PathValue("entry"), core.EntryInput(in))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) logRemove(w http.ResponseWriter, r *http.Request) error {
	change, err := h.cfg.Core.RemoveInteraction(r.Context(), core.Owner, r.PathValue("id"), r.PathValue("entry"))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

func (h *handler) inviteSent(w http.ResponseWriter, r *http.Request) error {
	it, err := h.cfg.Core.MarkInviteSent(r.Context(), core.Owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	return send(w, changed{ID: it.ID})
}

func (h *handler) undo(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Change int64 `json:"change"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.Undo(r.Context(), core.Owner, in.Change)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

type pair struct {
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	// Others are several to fold in at once, instead of Secondary.
	Others []string `json:"others,omitempty"`
}

func (h *handler) mergePreview(w http.ResponseWriter, r *http.Request) error {
	ids := r.URL.Query()["id"]
	if len(ids) == 0 {
		ids = []string{r.URL.Query().Get("a"), r.URL.Query().Get("b")}
	}
	p, err := h.cfg.Core.MergePreview(r.Context(), ids...)
	if err != nil {
		return err
	}
	return send(w, p)
}

func (h *handler) merge(w http.ResponseWriter, r *http.Request) error {
	var in pair
	if err := read(w, r, &in); err != nil {
		return err
	}
	if len(in.Others) > 0 {
		changes, err := h.cfg.Core.MergeMany(r.Context(), core.Owner, in.Primary, in.Others)
		if err != nil {
			return err
		}
		return send(w, changed{Change: changes[len(changes)-1], ID: in.Primary})
	}
	_, change, err := h.cfg.Core.Merge(r.Context(), core.Owner, in.Primary, in.Secondary)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change, ID: in.Primary})
}

func (h *handler) unmerge(w http.ResponseWriter, r *http.Request) error {
	var in pair
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.Unmerge(r.Context(), core.Owner, in.Primary, in.Secondary)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change, ID: in.Primary})
}

// ---- importing and exporting ----

type imported struct {
	Summary core.ImportSummary `json:"summary"`
	Backup  string             `json:"backup"`
	Kept    string             `json:"kept"`
	Warning string             `json:"warning,omitempty"`
}

// importFile takes a LinkedIn connections file or a photos file. It runs through intake, the same
// path the command line uses: a backup is saved before anything changes.
func (h *handler) importFile(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	if kind != "linkedin" && kind != "photos" {
		return fmt.Errorf("%w: rolly can import a LinkedIn connections file or a photos file here, not %q", core.ErrInvalid, kind)
	}
	data, err := body(w, r, maxImport)
	if err != nil {
		return err
	}
	// The file's name travels in a header, not in the address, so it is never part of a link.
	sent, _ := url.PathUnescape(r.Header.Get("X-Rolly-File-Name"))
	name := intake.SafeName(sent)
	ctx := r.Context()
	// Read and check the file before a backup is made for it.
	var photos []pagedata.Photo
	if kind == "photos" {
		if photos, err = pagedata.ParsePhotos(data); err != nil {
			return fmt.Errorf("%w: no usable photos in that file (expected photos-thumbs.json). Nothing changed", core.ErrInvalid)
		}
	} else if err := core.CheckLinkedIn(string(data)); err != nil {
		return err
	}
	res, err := intake.Run(ctx, h.cfg.DB, h.cfg.Folders, h.cfg.Now(), kind, func() (core.ImportSummary, error) {
		if kind == "linkedin" {
			return h.cfg.Core.ImportLinkedIn(ctx, name, string(data))
		}
		return h.cfg.Core.ImportPhotos(ctx, name, photos)
	}, intake.Bytes(name, data))
	out := imported{Summary: res.Summary, Backup: res.Backup, Kept: res.Kept}
	if errors.Is(err, intake.ErrNoCopy) {
		out.Warning = sentence(err.Error())
	} else if err != nil {
		return err
	}
	return send(w, out)
}

func (h *handler) export(w http.ResponseWriter, r *http.Request) error {
	book, err := h.cfg.Core.Export(r.Context())
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := export.Write(&buf, book); err != nil {
		return err
	}
	head := w.Header()
	head.Set("Content-Type", export.MimeType)
	head.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": book.FileName}))
	head.Set("X-Rolly-Contacts", strconv.Itoa(book.Contacts))
	head.Set("X-Rolly-Interactions", strconv.Itoa(book.Interactions))
	_, err = w.Write(buf.Bytes())
	return err
}
