package web

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/pacphi/rolly/internal/core"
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
