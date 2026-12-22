package web

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// Everyone in these tests is made up.

func TestThePatternReportsScreen(t *testing.T) {
	s := newSite(t)

	// The page itself is open like the other shells, and says nothing about anyone.
	page := s.send(s.out, "GET", "/patterns", "", nil)
	raw, _ := io.ReadAll(page.Body)
	if page.StatusCode != 200 || !strings.Contains(string(raw), "/static/patterns.js") || strings.Contains(string(raw), "Almond") {
		t.Fatalf("the patterns page: %d", page.StatusCode)
	}
	// What it shows needs a signed-in browser.
	for _, path := range []string{"/api/patterns", "/api/patterns/" + core.ReportCold} {
		if res := s.send(s.out, "GET", path, "", nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without signing in: %d", path, res.StatusCode)
		}
	}

	var list struct {
		Reports []core.ReportInfo `json:"reports"`
	}
	s.call("GET", "/api/patterns", "", &list)
	if len(list.Reports) != len(core.Reports()) || list.Reports[0].Key != core.ReportCold || list.Reports[0].Title == "" {
		t.Fatalf("the list of reports: %+v", list.Reports)
	}
	for _, info := range list.Reports {
		var r core.Report
		s.call("GET", "/api/patterns/"+info.Key, "", &r)
		if r.Key != info.Key || len(r.Columns) == 0 || len(r.Rows) == 0 || r.Total < len(r.Rows) {
			t.Errorf("%s: %+v", info.Key, r)
		}
	}

	// The owner sees every column, and reads on from where a page ended.
	var first, rest core.Report
	s.call("GET", "/api/patterns/"+core.ReportBalance+"?limit=1", "", &first)
	if len(first.Rows) != 1 || first.Total != 2 || first.NextOffset != 1 || first.Rows[0].ID == "" {
		t.Fatalf("the first row: %+v", first)
	}
	s.call("GET", "/api/patterns/"+core.ReportBalance+"?offset=1", "", &rest)
	if len(rest.Rows) != 1 || rest.NextOffset != 0 || rest.Rows[0].ID == first.Rows[0].ID {
		t.Errorf("the rest: %+v", rest)
	}

	if res := s.send(s.in, "GET", "/api/patterns/everything", "", nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("an unknown report: %d", res.StatusCode)
	}
	// The reports only read: nothing but GET is answered.
	if res := s.send(s.in, "POST", "/api/patterns/"+core.ReportCold, `{}`, nil); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST to a report: %d", res.StatusCode)
	}
}

// lettersEngine is a pretend model: a text's vector counts its letters.
type lettersEngine struct{ down bool }

func letterCounts(text string) []float32 {
	v := make([]float32, 26)
	for _, r := range strings.ToLower(text) {
		if r >= 'a' && r <= 'z' {
			v[r-'a']++
		}
	}
	return v
}
func (lettersEngine) Scheme() string   { return "letters" }
func (lettersEngine) Describe() string { return "a pretend model" }
func (e lettersEngine) Documents(_ context.Context, texts []string) ([][]float32, error) {
	if e.down {
		return nil, vector.ErrServerDown
	}
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = letterCounts(t)
	}
	return out, nil
}
func (e lettersEngine) Query(_ context.Context, text string) ([]float32, error) {
	if e.down {
		return nil, vector.ErrServerDown
	}
	return letterCounts(text), nil
}

func TestFindingByMeaningOnTheScreen(t *testing.T) {
	s := newSite(t)

	// Nothing about it is answered without signing in.
	if res := s.send(s.out, "GET", "/api/meaning", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the status without signing in: %d", res.StatusCode)
	}
	for _, path := range []string{"/api/meaning/index", "/api/meaning/search"} {
		if res := s.send(s.out, "POST", path, `{}`, nil); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("POST %s without signing in: %d", path, res.StatusCode)
		}
	}

	// Off until a model is named. A search is refused in words, and nobody is listed in its place.
	var st core.MeaningStatus
	s.call("GET", "/api/meaning", "", &st)
	if st.On || st.Ready || !strings.Contains(st.Next, "Meaning search") {
		t.Fatalf("the status with no model named: %+v", st)
	}
	said := func(res *reply) string {
		raw, _ := io.ReadAll(res.Body)
		return string(raw)
	}
	res := s.send(s.in, "POST", "/api/meaning/search", `{"text":"Founder"}`, nil)
	if body := said(res); res.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "no model is named") || strings.Contains(body, "Ada Example") {
		t.Errorf("searching with no model named: %d %s", res.StatusCode, body)
	}

	s.core.Engine = func(*meta.Meta) (vector.Embedder, error) { return lettersEngine{}, nil }
	res = s.send(s.in, "POST", "/api/meaning/search", `{"text":"Founder"}`, nil)
	if body := said(res); res.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "Nothing is indexed yet") {
		t.Errorf("searching before the index is made: %d %s", res.StatusCode, body)
	}
	var made core.IndexResult
	s.call("POST", "/api/meaning/index", `{}`, &made)
	if made.Made == 0 || made.Engine != "a pretend model" {
		t.Fatalf("making the index: %+v", made)
	}
	s.call("GET", "/api/meaning", "", &st)
	if !st.Ready || st.Waiting != 0 || st.Indexed != made.Made {
		t.Errorf("the status after: %+v", st)
	}

	var found core.SimilarPeople
	s.call("POST", "/api/meaning/search", `{"text":"research lead at a lab","limit":3}`, &found)
	if len(found.People) != 3 || found.Text != "research lead at a lab" || found.About == "" {
		t.Errorf("by words: %+v", found)
	}
	s.call("POST", "/api/meaning/search", `{"contact_id":"d02"}`, &found)
	if found.LikeID != "d02" || found.LikeName == "" || len(found.People) == 0 {
		t.Errorf("by person: %+v", found)
	}
	for _, p := range found.People {
		if p.ID == "d02" || p.ID == "d10" {
			t.Errorf("the answer holds %s", p.ID)
		}
	}
	if res := s.send(s.in, "POST", "/api/meaning/search", `{}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("asking for nothing: %d", res.StatusCode)
	}
	// What is looked for goes in the body, never in the address.
	if res := s.send(s.in, "GET", "/api/meaning/search?text=Founder", "", nil); res.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("a search by address: %d", res.StatusCode)
	}

	// The model server stops answering: the screen is told so.
	s.core.Engine = func(*meta.Meta) (vector.Embedder, error) { return lettersEngine{down: true}, nil }
	res = s.send(s.in, "POST", "/api/meaning/search", `{"text":"Founder"}`, nil)
	if body := said(res); res.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "did not answer") || strings.Contains(body, "Ada Example") {
		t.Errorf("with the model server gone: %d %s", res.StatusCode, body)
	}
}
