package enrich

import (
	"context"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/store"
)

// pretend is a made-up Hunter. It answers by the email or profile asked about.
type pretend struct {
	mu     sync.Mutex
	asked  []string
	broken bool // every lookup fails with a server error
}

func (p *pretend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.URL.Path == "/account" {
		_, _ = io.WriteString(w, `{"data":{"plan_name":"Free","requests":{"credits":{"remaining":50}}}}`)
		return
	}
	who := r.URL.Query().Get("email") + r.URL.Query().Get("linkedin_handle")
	if who == "" {
		who = r.URL.Query().Get("full_name")
	}
	p.asked = append(p.asked, r.URL.Path+" "+who)
	switch {
	case p.broken:
		w.WriteHeader(http.StatusBadGateway)
	case who == "ana@example.com":
		w.Header().Set("X-Credits-Used", "0.2")
		_, _ = io.WriteString(w, `{"data":{"name":{"fullName":"Ana Almond"},"email":"ana@example.com","location":"Leeds","employment":{"name":"Example Works","title":"Baker"}}}`)
	case who == "ben@example.com": // somebody else's name: nothing fills by itself
		_, _ = io.WriteString(w, `{"data":{"name":{"fullName":"Zed Zebra"},"employment":{"title":"Pilot"}}}`)
	case who == "cara-example" && r.URL.Path == "/email-finder":
		w.Header().Set("X-Credits-Used", "1")
		_, _ = io.WriteString(w, `{"data":{"first_name":"Cara","last_name":"Almond","email":"cara@example.org","position":"Head","score":95,"verification":{"status":"valid"},"sources":[{}]}}`)
	case who == "dov@example.com":
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (p *pretend) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.asked)
}

type rig struct {
	s      *Service
	core   *core.Service
	hunter *pretend
	ids    map[string]string
	ctx    context.Context
}

func newRig(t *testing.T) rig {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Create(ctx, filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Write(ctx, func(tx *sql.Tx) error { return meta.Seed(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	c := core.New(db, dir)
	p := &pretend{}
	ts := httptest.NewServer(p)
	t.Cleanup(ts.Close)
	keys := hunter.Keys{Dir: dir}
	if err := keys.Save("pretend-key-123"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetSettings(ctx, core.Owner, map[string]string{meta.SettingHunterOn: "1"}); err != nil {
		t.Fatal(err)
	}
	r := rig{core: c, hunter: p, ctx: ctx, ids: map[string]string{}, s: &Service{Core: c, Keys: keys, BaseURL: ts.URL,
		Wait: func(context.Context, time.Duration) error { return nil }}}
	for name, fields := range map[string]map[string]any{
		"Ana Almond":  {"emails": []any{"ana@example.com"}},
		"Ben Almond":  {"emails": []any{"ben@example.com"}},
		"Cara Almond": {"links": []any{"https://www.linkedin.com/in/cara-example/"}},
		"Dov Almond":  {"emails": []any{"dov@example.com"}},
		"Edda Almond": {}, // nothing to match on
		"Finn Almond": {"emails": []any{"finn@example.com"}},
	} {
		id, _, err := c.AddContactWith(ctx, core.Owner, name, fields)
		if err != nil {
			t.Fatal(err)
		}
		r.ids[strings.Fields(name)[0]] = id
	}
	if _, err := c.SetMine(ctx, core.Owner, r.ids["Finn"], meta.FieldStatus, "do_not_contact"); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r rig) run(t *testing.T, want ...string) *Report {
	t.Helper()
	people, err := r.s.People(r.ctx, Who{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.s.Preview(r.ctx, people, want, Hints{})
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.s.Start(r.ctx, p.People, want)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.s.Work(r.ctx, id, Hints{}); err != nil {
		t.Fatal(err)
	}
	out, err := r.s.Report(r.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (r rig) card(t *testing.T, name string) *core.Contact {
	t.Helper()
	c, err := r.core.Card(r.ctx, r.ids[name])
	if err != nil {
		t.Fatal(err)
	}
	return c.Contact
}

func TestARunFillsOnlySureGapsAndCanBeUndone(t *testing.T) {
	r := newRig(t)
	people, _ := r.s.People(r.ctx, Who{})
	p, err := r.s.Preview(r.ctx, people, []string{"role", "emails"}, Hints{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Chosen != 6 || p.Ready != 4 || len(p.Skipped) != 2 || r.hunter.count() != 0 {
		t.Fatalf("preview %+v, %d sent", p, r.hunter.count())
	}
	got := r.run(t, "role", "emails")
	if got.State != core.RunDone || got.Spent < 1.19 || got.Spent > 1.21 {
		t.Fatalf("%s, spent %v", got.State, got.Spent)
	}
	if ana := r.card(t, "Ana"); ana.Str("role") != "Baker" || ana.Str("location") != "" {
		t.Errorf("Ana: %v", ana.Fields)
	}
	if ben := r.card(t, "Ben"); ben.Hunter == nil || ben.Hunter.Name != "Zed Zebra" {
		t.Errorf("Hunter's name was not kept: %+v", ben.Hunter)
	}
	if ben := r.card(t, "Ben"); ben.Str("role") != "" || ben.Hunter == nil || len(ben.Hunter.Says) != 1 {
		t.Errorf("another name must wait: %v", ben.Fields)
	}
	if cara := r.card(t, "Cara"); len(cara.List("emails")) != 1 || cara.Str("role") != "" {
		t.Errorf("Cara: %v %+v", cara.Fields, cara.Hunter)
	}
	if r.card(t, "Dov").Hunter != nil {
		t.Error("kept something about a person who asked Hunter to stop")
	}
	for _, a := range r.hunter.asked {
		if strings.Contains(a, "finn") {
			t.Error("looked up somebody marked Do not contact")
		}
	}
	// Asking again costs nothing: everyone was asked recently, and Dov is never asked again.
	before := r.hunter.count()
	again, _ := r.s.People(r.ctx, Who{})
	p, err = r.s.Preview(r.ctx, again, []string{"company"}, Hints{})
	if err != nil || p.Ready != 0 || r.hunter.count() != before {
		t.Errorf("asked again: %+v %v", p, err)
	}
	if undone, kept, err := r.core.UndoRun(r.ctx, core.Owner, got.ID); err != nil || undone != 3 || kept != 0 {
		t.Fatalf("undo: %d %d %v", undone, kept, err)
	}
	if ana := r.card(t, "Ana"); ana.Hunter != nil || ana.Str("role") != "" {
		t.Errorf("left behind: %v", ana.Fields)
	}
}

func TestARunStopsAtItsLimit(t *testing.T) {
	r := newRig(t)
	if err := r.core.SetSettings(r.ctx, core.Owner, map[string]string{meta.SettingHunterMaxCredits: "1"}); err != nil {
		t.Fatal(err)
	}
	got := r.run(t, "role", "emails")
	if got.State != core.RunPaused || got.Spent > 1 {
		t.Fatalf("%s, spent %v: %s", got.State, got.Spent, got.Note)
	}
}

func TestARunPausesAfterFailuresAndCarriesOn(t *testing.T) {
	r := newRig(t)
	if err := r.core.SetSettings(r.ctx, core.Owner, map[string]string{meta.SettingHunterPauseAfter: "2", meta.SettingHunterRetries: "1"}); err != nil {
		t.Fatal(err)
	}
	r.hunter.broken = true
	got := r.run(t, "role")
	if got.State != core.RunPaused || r.hunter.count() != 4 {
		t.Fatalf("%s after %d requests: %s", got.State, r.hunter.count(), got.Note)
	}
	r.hunter.broken = false
	if err := r.s.Resume(r.ctx, got.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.s.Work(r.ctx, got.ID, Hints{}); err != nil {
		t.Fatal(err)
	}
	after, _ := r.s.Report(r.ctx, got.ID)
	if after.State != core.RunDone || r.card(t, "Ana").Str("role") != "Baker" {
		t.Errorf("%s: %+v", after.State, after.Lines)
	}
}

func TestAProfileAddressAndAName(t *testing.T) {
	if got := handle([]string{"https://example.com/in/no", "uk.linkedin.com/in/pat-x?trk=1"}); got != "pat-x" {
		t.Errorf("handle %q", got)
	}
	if handle([]string{"https://notlinkedin.com/in/pat"}) != "" || domain("https://Example.com/about") != "example.com" || domain("Example Ltd") != "" {
		t.Error("a wrong address was taken")
	}
	if !sameName("Dr Pat Example", "Pat Example") || sameName("Pat Example", "Sam Example") || sameName("Pat", "Pat") {
		t.Error("names compared wrongly")
	}
	for theirs, want := range map[string]bool{
		"Matthew Example": true, "Matt Example": true, "Dr Matthew J. Example": true,
		"Mark Example": false, "Matthew Sample": false, "M Example": false,
	} {
		if sameName("Matt Example", theirs) != want {
			t.Errorf("Matt Example against %s, want %v", theirs, want)
		}
	}
	if !sameName("Bill Example", "William Example") || !sameName("William Example", "Billy Example") || sameName("Al Example", "Alan Example") {
		t.Error("nicknames compared wrongly")
	}
}

func TestOptOutsSurviveAMergeAndOffStopsARun(t *testing.T) {
	r := newRig(t)
	// Finn is marked Do not contact and is merged into Ana: the mark still holds.
	if _, _, err := r.core.Merge(r.ctx, core.Owner, r.ids["Ana"], r.ids["Finn"]); err != nil {
		t.Fatal(err)
	}
	people, err := r.s.People(r.ctx, Who{ID: r.ids["Ana"]})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := r.s.Preview(r.ctx, people, []string{"role"}, Hints{}); err != nil || p.Ready != 0 {
		t.Errorf("a merged mark was lost: %+v %v", p, err)
	}
	id, err := r.s.Start(r.ctx, []string{r.ids["Ben"]}, []string{"role"})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.core.SetSettings(r.ctx, core.Owner, map[string]string{meta.SettingHunterOn: "0"}); err != nil {
		t.Fatal(err)
	}
	_ = r.s.Work(r.ctx, id, Hints{})
	if r.hunter.count() != 0 {
		t.Error("looked up after Hunter was switched off")
	}
}

func TestAHiddenRecordMergedInStillCounts(t *testing.T) {
	r := newRig(t)
	if _, err := r.core.SetHidden(r.ctx, core.Owner, r.ids["Edda"], true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.core.Merge(r.ctx, core.Owner, r.ids["Ana"], r.ids["Edda"]); err != nil {
		t.Fatal(err)
	}
	people, err := r.s.People(r.ctx, Who{ID: r.ids["Ana"]})
	if err != nil {
		t.Fatal(err)
	}
	if p, err := r.s.Preview(r.ctx, people, []string{"role"}, Hints{}); err != nil || p.Ready != 0 {
		t.Errorf("hidden was lost: %+v %v", p, err)
	}
}
