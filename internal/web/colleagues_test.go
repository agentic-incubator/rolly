package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/hunter"
)

func TestFindingColleaguesFromTheScreen(t *testing.T) {
	var sent []string
	pretend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sent = append(sent, r.URL.RequestURI())
		switch r.URL.Path {
		case "/email-count":
			_, _ = io.WriteString(w, `{"data":{"total":9,"department":{"sales":4}}}`)
		case "/domain-search":
			_, _ = io.WriteString(w, `{"data":{"organization":"Example Works","emails":[
				{"value":"zed@example.com","confidence":96,"first_name":"Zed","last_name":"Quill","position":"VP Sales","sources":[{}]},
				{"value":"yan@example.com","confidence":70,"first_name":"Yan","last_name":"Reed","position":"Sales lead","sources":[]}]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(pretend.Close)
	dir := t.TempDir()
	s := newSite(t, func(c *Config) { c.HunterKeys = hunter.Keys{Dir: dir}; c.HunterURL = pretend.URL })
	const search = `{"domain":"example.com","departments":["sales"],"limit":50}`

	if res := s.send(s.in, "POST", "/api/colleagues/search", search, nil); res.StatusCode != http.StatusBadRequest || len(sent) != 0 {
		t.Errorf("searched without Hunter: %d %v", res.StatusCode, sent)
	}
	s.call("PUT", "/api/admin/hunter", `{"key":"pretend-key-123"}`, nil)
	s.call("POST", "/api/admin/settings", `{"values":{"hunter_on":"1"}}`, nil)
	if res := s.send(s.out, "POST", "/api/colleagues/search", search, nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("searched by a stranger: %d", res.StatusCode)
	}
	if res := s.send(s.in, "POST", "/api/colleagues/search", `{"domain":"gmail.com"}`, nil); res.StatusCode != http.StatusBadRequest {
		t.Errorf("a mail service was searched: %d", res.StatusCode)
	}
	var counts hunter.Counts
	s.call("POST", "/api/colleagues/count", `{"domain":"example.com"}`, &counts)
	var found enrich.Found
	s.call("POST", "/api/colleagues/search", search, &found)
	if counts.Departments["sales"] != 4 || len(found.People) != 2 || !found.People[1].Guess {
		t.Fatalf("counts %+v, found %+v", counts, found)
	}
	// Never more than ten are asked for, whatever the screen sends.
	if last := sent[len(sent)-1]; !strings.Contains(last, "limit=10") || !strings.Contains(last, "department=sales") {
		t.Errorf("asked %s", last)
	}

	var out map[string]int
	s.call("POST", "/api/colleagues/add", `{"search":"`+found.Search+`","picked":[0]}`, &out)
	if out["added"] != 1 {
		t.Fatalf("added %v", out)
	}
	// Searching again marks them as held, and the other is still new.
	s.call("POST", "/api/colleagues/search", search, &found)
	id := found.People[0].HaveID
	if id == "" || found.People[1].HaveID != "" {
		t.Fatalf("held: %+v", found.People)
	}
	var card struct {
		Contact struct {
			Fields map[string]any `json:"fields"`
			Hunter *struct{}      `json:"hunter"`
		} `json:"contact"`
	}
	s.call("GET", "/api/people/"+id, "", &card)
	if card.Contact.Fields["role"] != "VP Sales" || card.Contact.Fields["company"] != "Example Works" || card.Contact.Hunter == nil {
		t.Errorf("card %+v", card.Contact)
	}
}
