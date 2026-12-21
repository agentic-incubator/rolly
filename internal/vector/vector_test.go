package vector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// The tests talk to a pretend model server on this computer. Nothing here uses the network.

// pretend is a model server that makes a vector out of a text's length and first letter, and
// remembers what it was sent.
type pretend struct {
	mu       sync.Mutex
	requests int
	inputs   []string
	model    string
	answer   func(w http.ResponseWriter, in embedRequest) bool // true when it has answered
}

func (p *pretend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in embedRequest
	if r.URL.Path != "/v1/embeddings" || r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&in) != nil {
		http.NotFound(w, r)
		return
	}
	p.mu.Lock()
	p.requests++
	p.inputs = append(p.inputs, in.Input...)
	p.model = in.Model
	p.mu.Unlock()
	if p.answer != nil && p.answer(w, in) {
		return
	}
	type item struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	}
	out := struct {
		Data []item `json:"data"`
	}{}
	// Sent back to front, so the client has to go by the index.
	for i := len(in.Input) - 1; i >= 0; i-- {
		out.Data = append(out.Data, item{Embedding: []float32{float32(len(in.Input[i])), float32(in.Input[i][0]), 1}, Index: i})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func serve(t *testing.T, p *pretend) *Local {
	t.Helper()
	ts := httptest.NewServer(p)
	t.Cleanup(ts.Close)
	return &Local{BaseURL: ts.URL + "/v1", Model: "pretend-model"}
}

func TestOnlyThisComputerCountsAsLocal(t *testing.T) {
	for raw, want := range map[string]bool{
		"http://127.0.0.1:11434/v1":         true,
		"http://localhost:1234/v1":          true,
		"http://LOCALHOST:1234":             true,
		"http://[::1]:8080/v1":              true,
		"https://127.8.9.10/v1":             true,
		"http://localhost.example.com/v1":   false,
		"http://example.com/v1":             false,
		"http://192.168.1.20:11434/v1":      false,
		"http://0.0.0.0:11434/v1":           false,
		"http://user:pw@127.0.0.1:11434/v1": false,
		"ftp://127.0.0.1/v1":                false,
		"127.0.0.1:11434":                   false,
		"":                                  false,
	} {
		if got := IsLocalURL(raw); got != want {
			t.Errorf("IsLocalURL(%q) = %v, want %v", raw, got, want)
		}
	}
	for address, want := range map[string]bool{"127.0.0.1:80": true, "[::1]:80": true, "[::ffff:127.0.0.1]:80": true, "10.0.0.5:80": false, "93.184.216.34:443": false, "nonsense": false} {
		if got := isLoopbackAddress(address); got != want {
			t.Errorf("isLoopbackAddress(%q) = %v, want %v", address, got, want)
		}
	}
}

func TestNothingIsSentToAnotherComputer(t *testing.T) {
	ctx := context.Background()
	for _, base := range []string{"http://example.com/v1", "https://192.168.1.20:11434/v1", "http://localhost.example.com/v1"} {
		c := &Local{BaseURL: base, Model: "m"}
		if _, err := c.Query(ctx, "made-up text"); !errors.Is(err, ErrNotLocal) || !strings.Contains(err.Error(), "sent nothing") {
			t.Errorf("%s: %v", base, err)
		}
	}
	// No model, or no address, is "not set up", and says where to fix it.
	for _, c := range []*Local{{BaseURL: DefaultURL}, {Model: "m"}} {
		if _, err := c.Documents(ctx, []string{"x"}); !errors.Is(err, ErrNotSetUp) || !strings.Contains(err.Error(), "Meaning search") {
			t.Errorf("%+v: %v", c, err)
		}
	}
	// A server on this computer cannot pass the text on to another one.
	p := &pretend{answer: func(w http.ResponseWriter, _ embedRequest) bool {
		w.Header().Set("Location", "http://example.com/v1/embeddings")
		w.WriteHeader(http.StatusTemporaryRedirect)
		return true
	}}
	if _, err := serve(t, p).Query(ctx, "made-up text"); !errors.Is(err, ErrNotLocal) {
		t.Errorf("a redirect to another computer: %v", err)
	}
	// The built-in client refuses to connect anywhere else at all, before a single packet leaves.
	if _, err := loopbackTransport.DialContext(ctx, "tcp", "192.0.2.1:80"); !errors.Is(err, ErrNotLocal) {
		t.Errorf("connecting to another computer: %v", err)
	}
}

func TestVectorsComeBackInTheOrderTheTextsWent(t *testing.T) {
	ctx := context.Background()
	p := &pretend{}
	c := serve(t, p)
	texts := make([]string, 70)
	for i := range texts {
		texts[i] = strings.Repeat("a", i+1)
	}
	vecs, err := c.Documents(ctx, texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 70 || p.requests != 3 || p.model != "pretend-model" {
		t.Fatalf("%d vectors in %d requests for %q", len(vecs), p.requests, p.model)
	}
	for i, v := range vecs {
		if int(v[0]) != i+1 {
			t.Fatalf("vector %d belongs to a text of length %v", i, v[0])
		}
	}
	if got, err := c.Documents(ctx, nil); err != nil || got != nil {
		t.Errorf("no texts: %v %v", got, err)
	}
}

func TestSomeModelsWantALabelInFrontOfTheText(t *testing.T) {
	ctx := context.Background()
	p := &pretend{}
	c := serve(t, p)
	c.Model = "nomic-embed-text:latest"
	if _, err := c.Documents(ctx, []string{"  runs a bakery "}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Query(ctx, "bakers"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(p.inputs, "|") != "search_document: runs a bakery|search_query: bakers" {
		t.Errorf("what was sent: %q", p.inputs)
	}
	// The labels are part of how a vector was made, so they are part of the scheme.
	if c.Scheme() != "local|nomic-embed-text:latest|nomic" || (&Local{Model: "all-minilm"}).Scheme() != "local|all-minilm|none" {
		t.Errorf("schemes: %q", c.Scheme())
	}
	if !strings.Contains(c.Describe(), "nomic-embed-text:latest") || !strings.Contains(c.Describe(), "on this computer") {
		t.Errorf("Describe: %s", c.Describe())
	}
}

func TestFailuresSayWhatToDoAndNeverRepeatTheText(t *testing.T) {
	ctx := context.Background()
	const private = "a note about a made-up person"
	fail := func(status int, body string) *Local {
		return serve(t, &pretend{answer: func(w http.ResponseWriter, in embedRequest) bool {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			// A server may repeat what it was sent.
			_, _ = fmt.Fprintf(w, body, in.Input[0])
			return true
		}})
	}
	for name, c := range map[string]struct {
		client *Local
		is     error
		want   string
	}{
		"missing model": {fail(404, `{"error":{"message":"model \"pretend-model\" not found, try pulling it first. Input was %s"}}`), ErrModelMissing, "ollama pull pretend-model"},
		"plain 404":     {fail(404, `{"error":"no such page for %s"}`), nil, "ends in /v1"},
		"wants a key":   {fail(401, `{"error":"unauthorised %s"}`), nil, "wants a key"},
		"bad request":   {fail(400, `{"error":"cannot embed %s"}`), nil, "may not be an embedding model"},
		"broken":        {fail(500, `it broke on %s`), nil, "HTTP 500"},
		"not JSON":      {fail(200, `<html>%s</html>`), nil, "could not read"},
		"wrong count":   {fail(200, `{"data":[],"note":"%s"}`), nil, "returned 0 vectors for 1 texts"},
		"empty vector":  {fail(200, `{"data":[{"embedding":[],"index":0}],"note":"%s"}`), nil, "empty vector"},
	} {
		_, err := c.client.Query(ctx, private)
		if err == nil || !strings.Contains(err.Error(), c.want) || (c.is != nil && !errors.Is(err, c.is)) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), private) {
			t.Errorf("%s: the error repeats the text that was sent: %v", name, err)
		}
	}
	// Nothing listening at the address.
	gone := httptest.NewServer(&pretend{})
	down := &Local{BaseURL: gone.URL + "/v1", Model: "m"}
	gone.Close()
	if _, err := down.Query(ctx, private); !errors.Is(err, ErrServerDown) || !strings.Contains(err.Error(), "Start it") || strings.Contains(err.Error(), private) {
		t.Errorf("server down: %v", err)
	}
	// Stopping part-way is the caller's own doing, and is reported as that.
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := serve(t, &pretend{}).Query(stopped, private); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled request: %v", err)
	}
}

func TestPackingKeepsTheScoreCloseToTheRealOne(t *testing.T) {
	cosine := func(a, b []float32) float64 {
		var dot, na, nb float64
		for i := range a {
			dot += float64(a[i]) * float64(b[i])
			na += float64(a[i]) * float64(a[i])
			nb += float64(b[i]) * float64(b[i])
		}
		return dot / math.Sqrt(na*nb)
	}
	// Made-up vectors of 384 numbers, the size of a small model's.
	vec := func(seed uint32) []float32 {
		v := make([]float32, 384)
		for i := range v {
			seed = seed*1664525 + 1013904223
			v[i] = float32(int32(seed>>8)%2001-1000) / 1000
		}
		return v
	}
	for seed := uint32(1); seed < 40; seed++ {
		a, b := vec(seed), vec(seed*7+3)
		for i := range b {
			b[i] = (a[i] + b[i]) / 2 // somewhat alike
		}
		qa, na := Quantize(a)
		qb, nb := Quantize(b)
		got, want := Score(qa, na, Bytes(qb), nb), cosine(a, b)
		if math.Abs(got-want) > 0.02 {
			t.Fatalf("seed %d: packed score %.4f, real %.4f", seed, got, want)
		}
		if back := Unpack(Bytes(qa)); len(back) != len(qa) || back[5] != qa[5] {
			t.Fatal("a stored vector did not read back the same")
		}
	}
	q, n := Quantize([]float32{0, 0, 0})
	if n != 0 || Score(q, n, Bytes(q), n) != 0 {
		t.Error("a vector of zeros scores 0")
	}
	if _, n := Quantize([]float32{float32(math.NaN()), 1}); n != 0 {
		t.Error("a vector that is not made of numbers has length 0")
	}
	qa, na := Quantize([]float32{1, 2})
	if Score(qa, na, []byte{1, 2, 3}, 3) != 0 {
		t.Error("vectors of different sizes score 0")
	}
}

func TestBestKeepsTheClosestFew(t *testing.T) {
	b := NewBest(3)
	for i, score := range []float64{0.1, 0.9, 0.5, 0.9, 0.7, 0.2} {
		b.Add(Hit{ID: fmt.Sprintf("c%d", i), Score: score})
	}
	got := b.Hits()
	// Equal scores come in id order, whatever order they were seen in.
	if len(got) != 3 || got[0].ID != "c1" || got[1].ID != "c3" || got[2].ID != "c4" {
		t.Errorf("the best three: %+v", got)
	}
	none := NewBest(0)
	none.Add(Hit{ID: "x", Score: 1})
	if len(none.Hits()) != 0 {
		t.Error("a limit of 0 keeps nothing")
	}
}

// How long one search takes when every vector is compared, with no index structure at all. Run it
// with: go test -bench Search -run xxx ./internal/vector/
func BenchmarkSearchFiveThousandPeople(b *testing.B) {
	const people, dims = 5000, 768
	seed := uint32(1)
	next := func() float32 { // a small fixed sequence, so every run compares the same numbers
		seed = seed*1664525 + 1013904223
		return float32(seed>>8)/float32(1<<24) - 0.5
	}
	make1 := func() ([]int8, float64) {
		v := make([]float32, dims)
		for i := range v {
			v[i] = next()
		}
		return Quantize(v)
	}
	stored, norms := make([][]byte, people), make([]float64, people)
	for i := range stored {
		q, n := make1()
		stored[i], norms[i] = Bytes(q), n
	}
	query, qnorm := make1()
	b.ResetTimer()
	for b.Loop() {
		best := NewBest(10)
		for i := range stored {
			best.Add(Hit{ID: "p", Score: Score(query, qnorm, stored[i], norms[i])})
		}
		if len(best.Hits()) != 10 {
			b.Fatal("the search lost its answers")
		}
	}
}
