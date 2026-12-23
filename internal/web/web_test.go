package web

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/demo"
	"github.com/agentic-incubator/rolly/internal/intake"
	"github.com/agentic-incubator/rolly/internal/mcp"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/remote"
	"github.com/agentic-incubator/rolly/internal/store"
)

// site is rolly's web app running on made-up people, at 127.0.0.1 on a port of its own.
type site struct {
	t       *testing.T
	url     string // http://127.0.0.1:<port>
	srv     *Server
	core    *core.Service
	folders intake.Folders
	door    *remote.Door
	in      *http.Client // signed in
	out     *http.Client // not signed in
}

func newSite(t *testing.T, change ...func(*Config)) *site {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	f := intake.Folders{Photos: filepath.Join(dir, "photos"), Backups: filepath.Join(dir, "backups"), Imports: filepath.Join(dir, "imports")}
	for _, d := range []string{f.Photos, f.Backups, f.Imports} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	svc := core.New(db, f.Photos)
	if err := demo.Fill(ctx, svc, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	door := remote.New(svc, mcp.New(svc, "test", io.Discard), time.Now, io.Discard)
	cfg := Config{Core: svc, DB: db, Folders: f, Now: time.Now, Remote: door, RemoteLocal: "http://127.0.0.1:1"}
	for _, c := range change {
		c(&cfg)
	}
	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	ts.Config.Handler = srv.Handler(port)
	ts.Start()
	t.Cleanup(ts.Close)
	s := &site{t: t, url: "http://127.0.0.1:" + strconv.Itoa(port), srv: srv, core: svc, folders: f, door: door, out: &http.Client{}}
	jar, _ := cookiejar.New(nil)
	s.in = &http.Client{Jar: jar}
	if res := s.send(s.in, "POST", "/api/signin", `{"code":"`+srv.Code()+`"}`, nil); res.StatusCode != 200 {
		t.Fatalf("signing in: %d", res.StatusCode)
	}
	return s
}

// send makes a request the way rolly's own page would: same origin, JSON.
// reply is an answer that has been read to the end, so no test has a body left to close.
type reply struct {
	StatusCode int
	Header     http.Header
	Body       io.Reader
	cookies    []*http.Cookie
}

func (r *reply) Cookies() []*http.Cookie { return r.cookies }

func (s *site) send(c *http.Client, method, path, body string, head map[string]string) *reply {
	s.t.Helper()
	req, err := http.NewRequest(method, s.url+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	if method != "GET" {
		req.Header.Set("Origin", s.url)
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range head {
		if k == "Host" {
			req.Host = v
		} else if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}
	res, err := c.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	raw, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		s.t.Fatal(err)
	}
	return &reply{StatusCode: res.StatusCode, Header: res.Header, Body: bytes.NewReader(raw), cookies: res.Cookies()}
}

// call sends as the signed-in owner, wants a 200, and reads the JSON answer into out.
func (s *site) call(method, path, body string, out any) {
	s.t.Helper()
	res := s.send(s.in, method, path, body, nil)
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 {
		s.t.Fatalf("%s %s: %d %s", method, path, res.StatusCode, raw)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			s.t.Fatalf("%s %s: %v in %s", method, path, err, raw)
		}
	}
}

func (s *site) card(id string) *core.Card {
	s.t.Helper()
	var c core.Card
	s.call("GET", "/api/people/"+id, "", &c)
	return &c
}

func TestNothingIsShownWithoutSigningIn(t *testing.T) {
	s := newSite(t)
	for _, path := range []string{"/api/boot", "/api/revision", "/api/people", "/api/people/d01", "/api/export", "/api/merge?a=d01&b=d02", "/photos/" + strings.Repeat("a", 32) + ".png"} {
		if res := s.send(s.out, "GET", path, "", nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("GET %s without a session: %d, want 401", path, res.StatusCode)
		}
	}
	for _, path := range []string{"/api/people", "/api/people/d01/mine", "/api/merge", "/api/undo", "/api/import/linkedin", "/api/signout"} {
		if res := s.send(s.out, "POST", path, `{}`, nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("POST %s without a session: %d, want 401", path, res.StatusCode)
		}
	}
	// The empty page shell and its files hold nobody's details, so they are served.
	for _, path := range []string{"/", "/static/app.js", "/static/app.css", "/static/icon.svg"} {
		res := s.send(s.out, "GET", path, "", nil)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || len(body) == 0 {
			t.Errorf("GET %s: %d", path, res.StatusCode)
		}
		if strings.Contains(string(body), "example.com") || strings.Contains(string(body), "Ada Example") {
			t.Errorf("%s holds contact details", path)
		}
	}
}

func TestSigningIn(t *testing.T) {
	s := newSite(t)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if res := s.send(c, "POST", "/api/signin", `{"code":"not the code"}`, nil); res.StatusCode != http.StatusUnauthorized || len(res.Cookies()) != 0 {
		t.Fatalf("a wrong code: %d, %d cookies", res.StatusCode, len(res.Cookies()))
	}
	res := s.send(c, "POST", "/api/signin", `{"code":"`+s.srv.Code()+`"}`, nil)
	if res.StatusCode != 200 || len(res.Cookies()) != 1 {
		t.Fatalf("the right code: %d, %d cookies", res.StatusCode, len(res.Cookies()))
	}
	ck := res.Cookies()[0]
	if !ck.HttpOnly || ck.SameSite != http.SameSiteStrictMode || ck.Path != "/" || ck.Value == s.srv.Code() {
		t.Errorf("the session cookie: %+v", ck)
	}
	if res := s.send(c, "GET", "/api/boot", "", nil); res.StatusCode != 200 {
		t.Errorf("signed in, GET /api/boot: %d", res.StatusCode)
	}
	if res := s.send(c, "POST", "/api/signout", `{}`, nil); res.StatusCode != 200 {
		t.Errorf("signing out: %d", res.StatusCode)
	}
	// The cookie's value no longer opens anything, even if a browser kept it.
	if res := s.send(s.out, "GET", "/api/boot", "", map[string]string{"Cookie": ck.Name + "=" + ck.Value}); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("a signed-out session still works: %d", res.StatusCode)
	}
	if !strings.HasSuffix(SignInURL(7655, "abc"), "/#key=abc") || !strings.HasPrefix(SignInURL(7655, "abc"), "http://127.0.0.1:7655/") {
		t.Errorf("the sign-in link: %s", SignInURL(7655, "abc"))
	}
}

func TestOnlyRollysOwnAddressAndPageAreAnswered(t *testing.T) {
	s := newSite(t)
	port := strings.TrimPrefix(s.url, "http://127.0.0.1:")
	cases := []struct {
		what, method, path string
		head               map[string]string
		want               int
	}{
		{"its own address", "GET", "/api/revision", nil, 200},
		{"the name localhost", "GET", "/static/app.css", map[string]string{"Host": "localhost:" + port}, 200},
		{"another name pointed at this computer", "GET", "/api/revision", map[string]string{"Host": "rolly.example.com:" + port}, 403},
		{"the right name, wrong port", "GET", "/api/revision", map[string]string{"Host": "127.0.0.1:1"}, 403},
		{"the address with no port", "GET", "/", map[string]string{"Host": "127.0.0.1"}, 403},
		{"a read another site started", "GET", "/api/people", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"a read from another site on this computer", "GET", "/api/people", map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		{"a read with another site's origin", "GET", "/api/people", map[string]string{"Origin": "https://example.com"}, 403},
		{"an address typed by the person", "GET", "/", map[string]string{"Sec-Fetch-Site": "none"}, 200},
		{"a change from rolly's page", "POST", "/api/people/d04/mine", map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		{"a change with no origin", "POST", "/api/people/d04/mine", map[string]string{"Origin": ""}, 403},
		{"a change from another site", "POST", "/api/people/d04/mine", map[string]string{"Origin": "https://example.com"}, 403},
		{"a change from another port here", "POST", "/api/people/d04/mine", map[string]string{"Origin": "http://127.0.0.1:1"}, 403},
		{"a change from a page with no origin", "POST", "/api/people/d04/mine", map[string]string{"Origin": "null"}, 403},
		{"a delete from another site", "DELETE", "/api/people/d15/photo", map[string]string{"Origin": "https://example.com"}, 403},
	}
	for _, c := range cases {
		body := ""
		if c.method == "POST" {
			body = `{"field":"note","value":"from a test"}`
		}
		if res := s.send(s.in, c.method, c.path, body, c.head); res.StatusCode != c.want {
			t.Errorf("%s: %d, want %d", c.what, res.StatusCode, c.want)
		}
	}
	if got := s.card("d15").Contact.Photo; got == nil || got.Origin != "mine" {
		t.Error("a refused delete took the photo away")
	}
}

func TestEveryAnswerCarriesTheSafetyHeaders(t *testing.T) {
	s := newSite(t)
	for _, path := range []string{"/", "/api/boot", "/static/app.js", "/nothing-here"} {
		h := s.send(s.in, "GET", path, "", nil).Header
		csp := h.Get("Content-Security-Policy")
		for _, piece := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'", "form-action 'none'", "base-uri 'none'"} {
			if !strings.Contains(csp, piece) {
				t.Errorf("%s: the content policy lacks %q", path, piece)
			}
		}
		if strings.Contains(csp, "unsafe") || strings.Contains(csp, "http") || strings.Contains(csp, "*") {
			t.Errorf("%s: the content policy lets something in from outside: %s", path, csp)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("%s: headers %v", path, h)
		}
	}
	if cc := s.send(s.in, "GET", "/api/people/d01", "", nil).Header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("a card may be kept by the browser: Cache-Control %q", cc)
	}
}

// The pages allow no inline script or style and load nothing from the internet, so the files must
// not need either.
func TestThePagesLoadNothingFromOutsideAndUseNoInlineCode(t *testing.T) {
	inline := regexp.MustCompile(`(?i)<script(\s[^>]*)?>\s*[^<\s]|<style|\sstyle\s*=|\son[a-z]+\s*=|javascript:`)
	outside := regexp.MustCompile(`(?i)(src|href)\s*=\s*["']?\s*(https?:)?//|@import|url\(\s*["']?\s*(https?:)?//`)
	risky := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|new Function`)
	err := fs.WalkDir(staticFiles, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := staticFiles.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".woff2") {
			return nil // a font file is not text; TestTheTypefacesAreBuiltIn looks at those
		}
		text := string(raw)
		if strings.HasSuffix(path, ".html") && inline.MatchString(text) {
			t.Errorf("%s has inline script or style: %q", path, inline.FindString(text))
		}
		if !strings.HasSuffix(path, ".svg") && outside.MatchString(text) {
			t.Errorf("%s loads something from another site: %q", path, outside.FindString(text))
		}
		if strings.HasSuffix(path, ".js") && risky.MatchString(text) {
			t.Errorf("%s builds markup or code out of text: %q", path, risky.FindString(text))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The page's three typefaces come from rolly itself: every file the stylesheet names is there, is a
// font, is served as one, and sits beside its licence.
func TestTheTypefacesAreBuiltIn(t *testing.T) {
	s := newSite(t)
	sheet, err := staticFiles.ReadFile("static/fonts.css")
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`url\("(fonts/[a-z-]+\.woff2)"\)`).FindAllStringSubmatch(string(sheet), -1)
	if len(named) == 0 {
		t.Fatal("fonts.css names no font files")
	}
	families := map[string]bool{}
	for _, m := range named {
		// Signed out on purpose: the sign-in page uses the fonts too.
		res := s.send(s.out, "GET", "/static/"+m[1], "", nil)
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != "font/woff2" || !bytes.HasPrefix(body, []byte("wOF2")) {
			t.Errorf("%s: %d, %q, %d bytes", m[1], res.StatusCode, res.Header.Get("Content-Type"), len(body))
		}
		families[strings.SplitN(strings.TrimPrefix(m[1], "fonts/"), "-", 2)[0]] = true
	}
	entries, err := fs.ReadDir(staticFiles, "static/fonts")
	if err != nil {
		t.Fatal(err)
	}
	fonts := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".woff2") {
			fonts++
		}
	}
	if fonts != len(named) {
		t.Errorf("%d font files are built in, but fonts.css names %d", fonts, len(named))
	}
	for _, name := range []string{"bricolage-grotesque", "inter", "jetbrains-mono"} {
		if !families[strings.SplitN(name, "-", 2)[0]] {
			t.Errorf("fonts.css has no file for %s", name)
		}
		licence, err := staticFiles.ReadFile("static/fonts/OFL-" + name + ".txt")
		if err != nil || !strings.Contains(string(licence), "SIL Open Font License, Version 1.1") {
			t.Errorf("%s has no open font licence beside it: %v", name, err)
		}
	}
	for _, v := range []string{"Bricolage Grotesque", "Inter", "JetBrains Mono"} {
		if !strings.Contains(string(sheet), `font-family: "`+v+`"`) {
			t.Errorf("fonts.css does not define %s", v)
		}
	}
}

func TestListAndCard(t *testing.T) {
	s := newSite(t)
	var boot struct {
		Meta     meta.Meta `json:"meta"`
		Sorts    []string  `json:"sorts"`
		Revision int64     `json:"revision"`
		PageSize int       `json:"page_size"`
		LinkedIn struct{ Total, Matched, Alone int }
	}
	s.call("GET", "/api/boot", "", &boot)
	if boot.Meta.Settings[meta.SettingTitle] != "Example Rolodex" || len(boot.Sorts) != 8 || boot.PageSize != 200 || boot.LinkedIn.Total != 5 || boot.LinkedIn.Matched != 2 || boot.LinkedIn.Alone != 3 {
		t.Errorf("boot: %+v", boot)
	}
	var list core.ListResult
	s.call("GET", "/api/people?q=ada+founder&source=example_guild&source=sample_cohort&view=known&details=email&sort=first&reverse=1&limit=5", "", &list)
	if list.Total != 1 || list.Rows[0].Name != "Ada Example" || list.Stats.People != 82 {
		t.Errorf("list: %d, %+v", list.Total, list.Stats)
	}
	s.call("GET", "/api/people?staff=1&q=steward", "", &list)
	if list.Total != 1 {
		t.Errorf("with staff shown, %d people match", list.Total)
	}
	if res := s.send(s.in, "GET", "/api/people?view=no_such_view", "", nil); res.StatusCode == 200 || res.StatusCode >= 500 {
		t.Errorf("an unknown view: %d", res.StatusCode)
	}
	c := s.card("d01")
	if c.Contact.Name() != "Ada Example" || len(c.History) != 2 || !c.Invite.Ready || c.Row.Photo == nil {
		t.Errorf("card: %+v", c)
	}
	res := s.send(s.in, "GET", "/api/people/nobody", "", nil)
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusNotFound || !strings.Contains(string(raw), `There is no contact`) {
		t.Errorf("a card for nobody: %d %s", res.StatusCode, raw)
	}
}

func TestChangingAPerson(t *testing.T) {
	s := newSite(t)
	var ch changed
	s.call("POST", "/api/people/d04/mine", `{"field":"closeness","value":"warm"}`, &ch)
	s.call("POST", "/api/people/d04/mine", `{"field":"channels","value":["email","teams"]}`, nil)
	s.call("POST", "/api/people/d04/mine", `{"field":"note","value":"likes tea"}`, nil)
	if f := s.card("d04").Contact.Fields; f[meta.FieldCloseness] != "warm" || f[meta.FieldNote] != "likes tea" || ch.Change == 0 {
		t.Errorf("marks: %v, change %d", f, ch.Change)
	}
	if res := s.send(s.in, "POST", "/api/people/d04/mine", `{"field":"closeness","value":"best friends"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a closeness that is not in the list: %d", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/people/d04/mine", `{"field":"note","value":"x","extra":1}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a form with a field rolly does not know: %d", res.StatusCode)
	}

	// History: add, correct, remove, undo.
	s.call("POST", "/api/people/d04/log", `{"date":"2026-11-05","type":"meetup","text":"met up"}`, &ch)
	entry := ch.ID
	s.call("PUT", "/api/people/d04/log/"+entry, `{"date":"2026-11-06","type":"call","text":"called"}`, nil)
	if h := s.card("d04").History; len(h) != 1 || h[0].Text != "called" || h[0].Date != "2026-11-06" {
		t.Errorf("history after a correction: %+v", h)
	}
	s.call("DELETE", "/api/people/d04/log/"+entry, "", &ch)
	if len(s.card("d04").History) != 0 {
		t.Error("the entry is still there after removing it")
	}
	s.call("POST", "/api/undo", `{"change":`+strconv.FormatInt(ch.Change, 10)+`}`, nil)
	if len(s.card("d04").History) != 1 {
		t.Error("undo did not bring the entry back")
	}
	if res := s.send(s.in, "POST", "/api/people/d04/log", `{"text":"   "}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("an entry with no text: %d", res.StatusCode)
	}

	// Details: edit, restore, hide, add.
	s.call("POST", "/api/people/d04/edit", `{"fields":{"name":"Dov Renamed","emails":["Dov@Example.com"],"role":"","company":"Renamed Ltd","location":"","chat_handle":"","links":[]},"sources":[{"source":"Sample Cohort","detail":"Z"},{"source":"A New Club","detail":""}]}`, nil)
	c := s.card("d04").Contact
	if c.Name() != "Dov Renamed" || c.List(meta.FieldEmails)[0] != "dov@example.com" || !c.Edited || len(c.Memberships) != 2 || c.Memberships[0].Detail != "Z" || c.Memberships[0].SeenIn[0] != "roster" {
		t.Errorf("after an edit: %+v", c)
	}
	s.call("POST", "/api/people/d04/restore", `{}`, nil)
	if c := s.card("d04").Contact; c.Name() != "Dov Placeholder" || c.Edited {
		t.Errorf("after restoring: %+v", c)
	}
	s.call("POST", "/api/people/d04/hidden", `{"hidden":true}`, nil)
	if !s.card("d04").Contact.Hidden {
		t.Error("hiding did not hide")
	}
	s.call("POST", "/api/people", `{}`, &ch)
	if n := s.card(ch.ID).Contact; !n.AddedByOwner || n.Name() != "New contact" {
		t.Errorf("a new contact: %+v", n)
	}

	// The newsletter: "I sent it" logs an entry and sets the status.
	s.call("POST", "/api/people/d20/invite-sent", `{}`, nil)
	if n := s.card("d20"); n.Contact.Str(meta.FieldStatus) != "invited" || len(n.History) != 1 || n.Invite.Ready {
		t.Errorf("after the invite: %+v", n)
	}
}

func TestMergingInTheBrowser(t *testing.T) {
	s := newSite(t)
	var pre core.MergePreview
	s.call("GET", "/api/merge?a=d09&b=d08", "", &pre)
	// Several at once: all of them, or none when one cannot be merged.
	if res := s.send(s.in, "POST", "/api/merge", `{"primary":"d03","others":["d04","d03"]}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("merged a record into itself: %d", res.StatusCode)
	}
	s.call("POST", "/api/merge", `{"primary":"d03","others":["d04","d05"]}`, nil)
	for _, gone := range []string{"d04", "d05"} {
		if res := s.send(s.in, "GET", "/api/merge?id=d03&id="+gone, "", nil); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s was not merged: %d", gone, res.StatusCode)
		}
	}
	if pre.Suggested != "d09" || pre.Sides[1].Contact.ID != "d08" {
		t.Errorf("preview: suggested %s", pre.Suggested)
	}
	s.call("POST", "/api/merge", `{"primary":"d08","secondary":"d09"}`, nil)
	if c := s.card("d08").Contact; len(c.Merged) != 1 || c.Str(meta.FieldCompany) != "Imagined Ltd" {
		t.Errorf("after merging: %+v", c)
	}
	if s.card("d09").Contact.MergedInto != "d08" {
		t.Error("the other record was not folded in")
	}
	s.call("POST", "/api/unmerge", `{"primary":"d08","secondary":"d09"}`, nil)
	if c := s.card("d08").Contact; len(c.Merged) != 0 || c.Str(meta.FieldCompany) != "" {
		t.Errorf("after unmerging: %+v", c)
	}
	if res := s.send(s.in, "POST", "/api/merge", `{"primary":"d08","secondary":"d08"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("merging a record with itself: %d", res.StatusCode)
	}
}

func pngFile(t *testing.T, size int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPhotos(t *testing.T) {
	s := newSite(t)
	put := func(body []byte, ctype string) int {
		return s.send(s.in, "PUT", "/api/people/d04/photo", string(body), map[string]string{"Content-Type": ctype}).StatusCode
	}
	pic := pngFile(t, 8)
	if code := put(pic, "image/png"); code != 200 {
		t.Fatalf("adding a photo: %d", code)
	}
	ref := s.card("d04").Contact.Photo
	if ref == nil || ref.Origin != "mine" {
		t.Fatalf("the photo: %+v", ref)
	}
	res := s.send(s.in, "GET", "/photos/"+ref.File, "", nil)
	got, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !bytes.Equal(got, pic) || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("reading the photo back: %d, %d bytes, %s", res.StatusCode, len(got), res.Header.Get("Content-Type"))
	}
	for _, bad := range []struct {
		what string
		body []byte
		typ  string
		want int
	}{
		{"text called a picture", []byte("<script>alert(1)</script>"), "image/png", 400},
		{"a web page", []byte("<html></html>"), "text/html", 400},
		{"a picture far too large", make([]byte, maxPhoto+1), "image/png", http.StatusRequestEntityTooLarge},
	} {
		if code := put(bad.body, bad.typ); code != bad.want {
			t.Errorf("%s: %d, want %d", bad.what, code, bad.want)
		}
	}
	// Only a photo's own file name is served: nothing else in the data folder can be reached.
	if err := os.WriteFile(filepath.Join(filepath.Dir(s.folders.Photos), "secret.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/photos/..%2Fsecret.txt", "/photos/../secret.txt", "/photos/%2e%2e%2frolly.db", "/photos/secret.txt", "/photos/" + ref.File + "/..", "/photos/"} {
		if res := s.send(s.in, "GET", path, "", nil); res.StatusCode == 200 {
			body, _ := io.ReadAll(res.Body)
			if !bytes.Equal(body, pic) {
				t.Errorf("GET %s was served: %q", path, body)
			}
		}
	}
	s.call("DELETE", "/api/people/d04/photo", "", nil)
	if s.card("d04").Contact.Photo != nil {
		t.Error("the photo is still there after removing it")
	}
}

func TestImportingInTheBrowserSavesABackupFirst(t *testing.T) {
	s := newSite(t)
	backups := func() int {
		found, _ := filepath.Glob(filepath.Join(s.folders.Backups, "*.zip"))
		return len(found)
	}
	post := func(kind, name, body string) (*reply, imported) {
		res := s.send(s.in, "POST", "/api/import/"+kind, body, map[string]string{"X-Rolly-File-Name": name, "Content-Type": "application/octet-stream"})
		var out imported
		raw, _ := io.ReadAll(res.Body)
		_ = json.Unmarshal(raw, &out)
		return res, out
	}
	// A file that is not a connections file changes nothing and needs no backup.
	if res, _ := post("linkedin", "shopping.csv", "name,thing\nx,y\n"); res.StatusCode != http.StatusBadRequest || backups() != 0 {
		t.Errorf("a wrong file: %d, %d backups", res.StatusCode, backups())
	}
	csv := "First Name,Last Name,URL,Email Address,Company,Position,Connected On\nRhea,Newlink,https://www.linkedin.com/in/rhea-newlink,rhea@example.com,Newlink Inc,Director,12 Jan 2026\n"
	res, out := post("linkedin", "..%2F..%2FConnections.csv", csv)
	if res.StatusCode != 200 || out.Summary.LinkedInAdded != 1 || backups() != 1 || out.Backup == "" {
		t.Fatalf("importing: %d, %+v, %d backups", res.StatusCode, out, backups())
	}
	// The copy that is kept sits inside the imports folder, whatever name the browser sent.
	kept, err := os.ReadFile(filepath.Join(out.Kept, "Connections.csv"))
	if err != nil || string(kept) != csv || filepath.Dir(out.Kept) != s.folders.Imports {
		t.Errorf("the kept copy: %v, in %s", err, out.Kept)
	}
	var list core.ListResult
	s.call("GET", "/api/people?q=rhea", "", &list)
	if list.Total != 1 {
		t.Errorf("the new connection is not in the list: %d", list.Total)
	}
	if res, _ := post("photos", "p.json", `{"not":"a list"}`); res.StatusCode != http.StatusBadRequest || backups() != 1 {
		t.Errorf("a wrong photos file: %d, %d backups", res.StatusCode, backups())
	}
	if res, _ := post("page", "x", "[]"); res.StatusCode != http.StatusBadRequest {
		t.Errorf("importing a whole page export from the browser: %d", res.StatusCode)
	}
}

func TestExportIsAWorkbook(t *testing.T) {
	s := newSite(t)
	res := s.send(s.in, "GET", "/api/export", "", nil)
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Disposition"), "Example-Rolodex-") || res.Header.Get("X-Rolly-Contacts") != "83" {
		t.Fatalf("export: %d, %v", res.StatusCode, res.Header)
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	sheets := 0
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "xl/worksheets/") {
			sheets++
		}
	}
	if sheets != 4 {
		t.Errorf("the workbook has %d sheets, want 4", sheets)
	}
}

func TestAChangeElsewhereMovesTheRevision(t *testing.T) {
	s := newSite(t)
	var a, b struct{ Revision int64 }
	s.call("GET", "/api/revision", "", &a)
	// Something else changes the rolodex: an agent, the command line, another tab.
	if _, err := s.core.SetMine(context.Background(), core.Owner, "d01", meta.FieldNote, "changed elsewhere"); err != nil {
		t.Fatal(err)
	}
	s.call("GET", "/api/revision", "", &b)
	if a.Revision == b.Revision {
		t.Error("the revision did not move")
	}
}
