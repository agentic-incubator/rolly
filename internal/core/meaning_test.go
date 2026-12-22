package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagedata"
	"github.com/agentic-incubator/rolly/internal/pagerules"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// Everyone in these tests is made up, and so is the model: wordsEngine counts words, so two texts
// that share words come out alike. Nothing here uses the network.

type wordsEngine struct {
	model   string
	calls   int   // batches of documents asked for
	failAt  int   // fail on this batch (1 is the first); 0 never
	failure error // what to fail with
	seen    []string
}

func wordVector(text string) []float32 {
	v := make([]float32, 256)
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r < 'a' || r > 'z' }) {
		// Short words, and the labels rolly writes in front of each line, say nothing.
		if len(w) < 4 || w == "role" || w == "company" || w == "place" || w == "notes" || w == "history" {
			continue
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(w))
		v[h.Sum32()%256]++
	}
	return v
}

func (e *wordsEngine) Scheme() string   { return "words|" + e.model }
func (e *wordsEngine) Describe() string { return "the pretend model " + e.model }
func (e *wordsEngine) Documents(_ context.Context, texts []string) ([][]float32, error) {
	e.calls++
	if e.failAt == e.calls {
		return nil, e.failure
	}
	e.seen = append(e.seen, texts...)
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = wordVector(t)
	}
	return out, nil
}
func (e *wordsEngine) Query(_ context.Context, text string) ([]float32, error) {
	return wordVector(text), nil
}

// described makes a small rolodex of people with something known about each.
func described(t *testing.T) (*Service, context.Context, map[string]string, *wordsEngine) {
	t.Helper()
	s, ctx := newService(t)
	ids := map[string]string{}
	add := func(name, role, company, note string) {
		t.Helper()
		id, _, err := s.AddContact(ctx, Owner, name)
		if err != nil {
			t.Fatal(err)
		}
		fields := map[string]any{}
		if role != "" {
			fields[meta.FieldRole] = role
		}
		if company != "" {
			fields[meta.FieldCompany] = company
		}
		if len(fields) > 0 {
			if _, err := s.SaveEdit(ctx, Owner, id, EditPatch{Fields: fields}); err != nil {
				t.Fatal(err)
			}
		}
		if note != "" {
			if _, err := s.SetMine(ctx, Owner, id, meta.FieldNote, note); err != nil {
				t.Fatal(err)
			}
		}
		ids[name] = id
	}
	add("Ada Example", "Bookkeeper", "Ledger Lane", "Keeps accounts for property firms and landlords")
	add("Bo Sample", "Accountant", "Sample Books", "Does bookkeeping and accounts for small landlords")
	add("Cy Demo", "Baker", "Demo Bakery", "Bakes sourdough bread and teaches baking classes")
	add("Di Placeholder", "Pastry chef", "", "Runs a bakery stall selling bread and cakes")
	add("Ed Hidden", "Bookkeeper", "", "Accounts for property firms")
	add("Fay Nameonly", "", "", "")
	if _, err := s.SetHidden(ctx, Owner, ids["Ed Hidden"], true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LogInteraction(ctx, Owner, ids["Cy Demo"], EntryInput{Date: "2026-12-01", Type: "call", Text: "Talked about a sourdough workshop"}); err != nil {
		t.Fatal(err)
	}
	e := &wordsEngine{model: "one"}
	s.Engine = func(*meta.Meta) (vector.Embedder, error) { return e, nil }
	return s, ctx, ids, e
}

func foundNames(r *SimilarPeople) []string {
	out := []string{}
	for _, p := range r.People {
		out = append(out, p.Name)
	}
	return out
}

func TestMeaningSearchIsOffUntilAModelIsNamed(t *testing.T) {
	s, ctx, ids, _ := described(t)
	s.Engine = nil // go by the settings, which name no model

	st, err := s.MeaningStatus(ctx, Owner)
	if err != nil || st.On || st.Ready || !strings.Contains(st.Next, "Meaning search") {
		t.Fatalf("the status with no model named: %+v %v", st, err)
	}
	// Nothing is swapped in: a word that a keyword search would find gets a refusal, not a list.
	for name, q := range map[string]SimilarQuery{"words": {Text: "Bookkeeper"}, "a person": {ContactID: ids["Ada Example"]}} {
		got, err := s.Similar(ctx, Owner, q)
		if got != nil || !errors.Is(err, ErrUnavailable) || !errors.Is(err, vector.ErrNotSetUp) || !strings.Contains(err.Error(), "no model is named") {
			t.Errorf("%s with no model named: %+v %v", name, got, err)
		}
	}
	if _, err := s.IndexMeaning(ctx, Owner, nil); !errors.Is(err, ErrUnavailable) {
		t.Errorf("making the index with no model named: %v", err)
	}
	if list, err := s.List(ctx, ListQuery{Search: "Bookkeeper"}); err != nil || list.Total != 1 {
		t.Fatalf("the keyword search this must not fall back to finds %d", list.Total)
	}
}

func TestMakingTheIndexAndSearchingIt(t *testing.T) {
	s, ctx, ids, e := described(t)

	// A model is named, but nothing is indexed yet: still a refusal that says what to do.
	if _, err := s.Similar(ctx, Owner, SimilarQuery{Text: "bread"}); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "rolly embed") {
		t.Fatalf("searching before the index is made: %v", err)
	}
	st, _ := s.MeaningStatus(ctx, Owner)
	if !st.On || st.Ready || st.People != 4 || st.Waiting != 4 || st.Thin != 1 || !strings.Contains(st.Next, "Nothing is indexed yet") {
		t.Fatalf("the status before: %+v", st)
	}

	var steps []string
	res, err := s.IndexMeaning(ctx, Owner, func(done, total int) { steps = append(steps, fmt.Sprintf("%d/%d", done, total)) })
	if err != nil {
		t.Fatal(err)
	}
	// Ed is hidden and Fay has nothing but a name: neither is sent to the model.
	if res.Made != 4 || res.Kept != 0 || res.Thin != 1 || strings.Join(steps, " ") != "0/4 4/4" {
		t.Fatalf("making the index: %+v %v", res, steps)
	}
	sent := strings.Join(e.seen, "\n")
	if strings.Contains(sent, "Ed Hidden") || strings.Contains(sent, "Ada Example") || !strings.Contains(sent, "Role: Baker\nCompany: Demo Bakery\nNotes: Bakes sourdough bread and teaches baking classes\nHistory: Talked about a sourdough workshop") {
		t.Errorf("what went to the model:\n%s", sent)
	}
	// Only vectors are kept: no text from anyone's record is in the index.
	var kept int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding WHERE instr(cast(vector AS TEXT), 'sourdough') > 0 OR instr(text_hash, 'sourdough') > 0`).Scan(&kept); err != nil || kept != 0 {
		t.Errorf("text in the index: %d %v", kept, err)
	}
	if st, _ := s.MeaningStatus(ctx, Owner); !st.Ready || st.Indexed != 4 || st.Waiting != 0 || st.Next != "The index is up to date." {
		t.Errorf("the status after: %+v", st)
	}

	// By words.
	got, err := s.Similar(ctx, Owner, SimilarQuery{Text: "accounts for landlords", Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if names := foundNames(got); len(names) != 2 || !contains(names, "Ada Example") || !contains(names, "Bo Sample") {
		t.Errorf("accounts for landlords: %v", names)
	}
	if got.Text != "accounts for landlords" || got.Indexed != 4 || got.Engine != "the pretend model one" || got.People[0].Score <= got.People[1].Score-0.0001 || got.People[0].Role == "" {
		t.Errorf("the answer's frame: %+v", got)
	}
	// By person: the other baker comes first, and the person asked about is not in their own list.
	got, err = s.Similar(ctx, Owner, SimilarQuery{ContactID: ids["Cy Demo"]})
	if err != nil {
		t.Fatal(err)
	}
	if names := foundNames(got); len(names) != 3 || names[0] != "Di Placeholder" || contains(names, "Cy Demo") || got.LikeName != "Cy Demo" {
		t.Errorf("like Cy: %v (%+v)", names, got)
	}

	// Questions that cannot be answered say why.
	for name, c := range map[string]struct {
		q    SimilarQuery
		is   error
		want string
	}{
		"nothing asked":       {SimilarQuery{}, ErrInvalid, "one or the other"},
		"both asked":          {SimilarQuery{ContactID: ids["Cy Demo"], Text: "bread"}, ErrInvalid, "one or the other"},
		"nobody by that id":   {SimilarQuery{ContactID: "nobody"}, ErrNotFound, "no contact"},
		"nothing known about": {SimilarQuery{ContactID: ids["Fay Nameonly"]}, ErrUnavailable, "not in the index"},
	} {
		if _, err := s.Similar(ctx, Owner, c.q); !errors.Is(err, c.is) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheIndexFollowsThePeople(t *testing.T) {
	s, ctx, ids, e := described(t)
	if _, err := s.IndexMeaning(ctx, Owner, nil); err != nil {
		t.Fatal(err)
	}

	// A changed person waits for the next run, which makes only their vector again.
	if _, err := s.SetMine(ctx, Owner, ids["Di Placeholder"], meta.FieldNote, "Now repairs bicycles"); err != nil {
		t.Fatal(err)
	}
	if st, _ := s.MeaningStatus(ctx, Owner); st.Waiting != 1 || st.Indexed != 3 || !strings.Contains(st.Next, "1 people are new or have changed") {
		t.Errorf("after a change: %+v", st)
	}
	if res, err := s.IndexMeaning(ctx, Owner, nil); err != nil || res.Made != 1 || res.Kept != 3 {
		t.Fatalf("the second run: %+v %v", res, err)
	}

	// Someone hidden after the index was made is gone from the answers at once, and from the index
	// on the next run. The same goes for a record merged into another.
	if _, err := s.SetHidden(ctx, Owner, ids["Bo Sample"], true); err != nil {
		t.Fatal(err)
	}
	got, err := s.Similar(ctx, Owner, SimilarQuery{Text: "accounts for landlords"})
	if err != nil || contains(foundNames(got), "Bo Sample") {
		t.Fatalf("a hidden person in the answer: %v %v", foundNames(got), err)
	}
	if _, _, err := s.Merge(ctx, Owner, ids["Cy Demo"], ids["Di Placeholder"]); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Similar(ctx, Owner, SimilarQuery{Text: "bicycles bread"}); contains(foundNames(got), "Di Placeholder") {
		t.Errorf("a merged-away record in the answer: %v", foundNames(got))
	}
	res, err := s.IndexMeaning(ctx, Owner, nil)
	if err != nil || res.Removed != 2 {
		t.Fatalf("the run after hiding and merging: %+v %v", res, err)
	}

	// Another model makes other vectors: the old ones are not compared, and are made again.
	e.model = "two"
	if _, err := s.Similar(ctx, Owner, SimilarQuery{Text: "bread"}); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "nothing is indexed yet for the pretend model two") {
		t.Errorf("after a change of model: %v", err)
	}
	if res, err := s.IndexMeaning(ctx, Owner, nil); err != nil || res.Kept != 0 || res.Made == 0 {
		t.Errorf("the run after a change of model: %+v %v", res, err)
	}
}

func TestAnInterruptedRunCarriesOn(t *testing.T) {
	s, ctx := newService(t)
	for i := 0; i < 40; i++ {
		id, _, err := s.AddContact(ctx, Owner, fmt.Sprintf("Person %02d", i))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetMine(ctx, Owner, id, meta.FieldNote, fmt.Sprintf("made-up note number %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	e := &wordsEngine{model: "one", failAt: 2, failure: fmt.Errorf("%w at http://127.0.0.1:1/v1", vector.ErrServerDown)}
	s.Engine = func(*meta.Meta) (vector.Embedder, error) { return e, nil }

	res, err := s.IndexMeaning(ctx, Owner, nil)
	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, vector.ErrServerDown) || res == nil || res.Made != 32 {
		t.Fatalf("a run that stops part-way: %+v %v", res, err)
	}
	res, err = s.IndexMeaning(ctx, Owner, nil)
	if err != nil || res.Kept != 32 || res.Made != 8 {
		t.Fatalf("the run after: %+v %v", res, err)
	}
	// A request the caller stopped is reported as that, not as a missing model.
	stopped := fmt.Errorf("stopped: %w", context.Canceled)
	if err := unavailable(stopped); errors.Is(err, ErrUnavailable) {
		t.Errorf("a stopped request: %v", err)
	}
}

func TestMeaningSearchForAgents(t *testing.T) {
	s, ctx, ids, _ := described(t)
	agent := Agent("helper", "tok-1", true)

	// Making the index and looking at the set-up are the owner's.
	if _, err := s.IndexMeaning(ctx, agent, nil); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent making the index: %v", err)
	}
	if _, err := s.MeaningStatus(ctx, agent); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("an agent reading the set-up: %v", err)
	}
	if _, err := s.IndexMeaning(ctx, Owner, nil); err != nil {
		t.Fatal(err)
	}

	got, err := s.Similar(ctx, agent, SimilarQuery{Text: "accounts for property firms"})
	if err != nil {
		t.Fatal(err)
	}
	if out := asJSON(t, got); strings.Contains(out, "Ed Hidden") || strings.Contains(out, ids["Ed Hidden"]) || !strings.Contains(out, "Ada Example") {
		t.Errorf("what an agent is shown: %s", out)
	}
	if _, err := s.Similar(ctx, agent, SimilarQuery{ContactID: ids["Ed Hidden"]}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an agent asking who is like a hidden person: %v", err)
	}
	// An agent's answer is capped like its others.
	if got, err := s.Similar(ctx, agent, SimilarQuery{Text: "bread", Limit: 5000}); err != nil || len(got.People) > MeaningMaxPeople {
		t.Errorf("a huge limit: %v", err)
	}

	// The ranking would give a held-back field away, so the whole search is refused, by name.
	holdBack(t, s, ctx, meta.FieldNote)
	if _, err := s.Similar(ctx, agent, SimilarQuery{Text: "accounts"}); !errors.Is(err, ErrNotAllowed) || !strings.Contains(err.Error(), "Other notes") {
		t.Errorf("with notes held back: %v", err)
	}
	if _, err := s.Similar(ctx, agent, SimilarQuery{ContactID: ids["Ada Example"]}); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("by person, with notes held back: %v", err)
	}
	if _, err := s.Similar(ctx, Owner, SimilarQuery{Text: "accounts"}); err != nil {
		t.Errorf("the owner is not held back: %v", err)
	}
}

// The settings name the built-in engine, and it only ever talks to this computer.
func TestTheSettingsChooseAModelOnThisComputer(t *testing.T) {
	s, ctx, _, _ := described(t)
	s.Engine = nil

	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if r.URL.Path != "/v1/embeddings" || json.NewDecoder(r.Body).Decode(&in) != nil {
			http.NotFound(w, r)
			return
		}
		asked = append(asked, in.Model)
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var out struct {
			Data []item `json:"data"`
		}
		for i, text := range in.Input {
			out.Data = append(out.Data, item{wordVector(text), i})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(server.Close)

	for _, elsewhere := range []string{"https://example.com/v1", "http://192.168.1.20:11434/v1", "not a web address"} {
		if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingMeaningURL: elsewhere}); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "on this computer") {
			t.Errorf("an address that is not this computer (%s): %v", elsewhere, err)
		}
	}
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingMeaningModel: "two words"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a model name with a space: %v", err)
	}
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingMeaningURL: server.URL + "/v1/", meta.SettingMeaningModel: " pretend-embed "}); err != nil {
		t.Fatal(err)
	}
	st, err := s.MeaningStatus(ctx, Owner)
	if err != nil || !st.On || !strings.Contains(st.Engine, "pretend-embed") || !strings.Contains(st.Engine, "on this computer") {
		t.Fatalf("the status: %+v %v", st, err)
	}
	if res, err := s.IndexMeaning(ctx, Owner, nil); err != nil || res.Made != 4 {
		t.Fatalf("making the index through the settings: %+v %v", res, err)
	}
	got, err := s.Similar(ctx, Owner, SimilarQuery{Text: "sourdough bread baking"})
	if err != nil || len(got.People) == 0 || got.People[0].Name != "Cy Demo" {
		t.Fatalf("searching through the settings: %+v %v", got, err)
	}
	if len(asked) != 2 || asked[0] != "pretend-embed" {
		t.Errorf("what the model server was asked: %v", asked)
	}

	// With the server gone, the answer is a refusal that says so. Never a keyword search.
	server.Close()
	if got, err := s.Similar(ctx, Owner, SimilarQuery{Text: "Baker"}); got != nil || !errors.Is(err, ErrUnavailable) || !errors.Is(err, vector.ErrServerDown) {
		t.Errorf("with the model server gone: %+v %v", got, err)
	}
	// Who is like a person needs no model: their vector is already in the index.
	if _, err := s.Similar(ctx, Owner, SimilarQuery{ContactID: got.People[0].ID}); err != nil {
		t.Errorf("by person, with the server gone: %v", err)
	}
	// An emptied address goes back to where Ollama listens.
	if err := s.SetSettings(ctx, Owner, map[string]string{meta.SettingMeaningURL: " "}); err != nil {
		t.Fatal(err)
	}
	if m, _ := s.Meta(ctx); m.Setting(meta.SettingMeaningURL) != meta.DefaultMeaningURL {
		t.Errorf("an emptied address: %q", m.Setting(meta.SettingMeaningURL))
	}
}

// Undoing the adding of a person takes their record away. Their vector goes with it, or the
// database would refuse to let the record go.
func TestUndoingAnAddTakesTheVectorToo(t *testing.T) {
	s, ctx, _, _ := described(t)
	id, added, err := s.AddContactWith(ctx, Owner, "Gil Placeholder", map[string]any{meta.FieldRole: "Locksmith", meta.FieldCompany: "Placeholder Locks"})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := s.IndexMeaning(ctx, Owner, nil); err != nil || res.Made != 5 {
		t.Fatalf("making the index: %+v %v", res, err)
	}
	count := func() (n int) {
		t.Helper()
		if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding WHERE contact_id = ?`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatal("the new person is not in the index")
	}
	for i := len(added) - 1; i >= 0; i-- {
		if _, err := s.Undo(ctx, Owner, added[i]); err != nil {
			t.Fatalf("undoing the add: %v", err)
		}
	}
	if _, err := s.Get(ctx, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("the person after the undo: %v", err)
	}
	if count() != 0 {
		t.Error("their vector is still in the index")
	}
	if _, err := s.Similar(ctx, Owner, SimilarQuery{Text: "locksmith"}); err != nil {
		t.Errorf("searching after the undo: %v", err)
	}
}

// An import can fold a LinkedIn-only record into the person it belongs to, and remove the empty
// record left behind. That works when the record was already in the index.
func TestAnImportThatFoldsARecordAwayTakesItsVector(t *testing.T) {
	s, ctx := newService(t)
	s.Engine = func(*meta.Meta) (vector.Embedder, error) { return &wordsEngine{model: "one"}, nil }
	if _, err := s.ImportLinkedIn(ctx, "Connections.csv", connections); err != nil {
		t.Fatal(err)
	}
	alone := pagerules.ID(pagerules.Row{"u": "https://www.linkedin.com/in/ada-example/"})
	if _, err := s.IndexMeaning(ctx, Owner, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding WHERE contact_id = ?`, alone).Scan(&n); err != nil || n != 1 {
		t.Fatalf("the LinkedIn-only record in the index: %d %v", n, err)
	}
	if _, err := s.ImportPage(ctx, writeExport(t, map[string]string{pagedata.ContactsFile: fixtureContacts}), MarksFirst); err != nil {
		t.Fatalf("the import that folds the record away: %v", err)
	}
	if _, err := s.Get(ctx, alone); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the LinkedIn-only record after the import: %v", err)
	}
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding WHERE contact_id = ?`, alone).Scan(&n); err != nil || n != 0 {
		t.Errorf("its vector after the import: %d %v", n, err)
	}
}
