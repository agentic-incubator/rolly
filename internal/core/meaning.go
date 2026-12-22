package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/pagerules"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// Meaning-based search (ADR-005): finding people by what is known about them, not by the exact
// words. A model turns each person's text into a vector, rolly keeps the vectors in its own
// database, and a search compares them.
//
// Three rules hold here.
//
//   - Nothing is swapped in. With no model named, the server not answering, or nothing indexed, the
//     caller is told what is missing and what to do. A keyword search is never returned instead.
//   - The text stays on this computer. The built-in engine refuses any address that is not this
//     computer, and only the vectors are kept.
//   - An agent learns nothing it may not read. Hidden people are never returned, and because the
//     ranking itself would give away a held-back field, an agent is refused while any field the
//     index is built from is held back.

// The fields a person's text is made from, in the order they are written. The history's newest
// entries follow them. A name is left out: it says nothing about what someone does.
var meaningFields = []string{meta.FieldRole, meta.FieldCompany, meta.FieldLocation, meta.FieldLIHeadline, meta.FieldLIAbout, meta.FieldEvidence, meta.FieldNote}

const (
	meaningRecipe    = "t1" // raise when the text below is put together differently
	meaningTextMax   = 2000 // characters of one person's text
	meaningHistory   = 10   // newest history entries that go into it
	meaningQueryMax  = 500  // characters of what is being looked for
	meaningBatch     = 32   // people embedded and saved in one go
	MeaningPageSize  = 10   // people in one answer, unless more are asked for
	MeaningMaxPeople = 50
)

// engine returns the engine the settings name. With no model named there is none.
func (s *Service) engine(m *meta.Meta) (vector.Embedder, error) {
	if s.Engine != nil {
		return s.Engine(m)
	}
	model := strings.TrimSpace(m.Setting(meta.SettingMeaningModel))
	if model == "" {
		return nil, fmt.Errorf("%w: %w: no model is named. Name one in set-up, under Meaning search (\"Meaning search: model\")", ErrUnavailable, vector.ErrNotSetUp)
	}
	base := strings.TrimSpace(m.Setting(meta.SettingMeaningURL))
	if base == "" {
		base = meta.DefaultMeaningURL
	}
	return &vector.Local{BaseURL: base, Model: model}, nil
}

// unavailable marks an engine's failure as one a person can act on. A request the caller stopped
// stays what it is.
func unavailable(err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUnavailable) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}

func schemeOf(e vector.Embedder) string { return e.Scheme() + "|" + meaningRecipe }

// meaningDoc is the text one person's vector is made from, and its fingerprint.
type meaningDoc struct {
	id, text, hash string
}

// meaningDocs puts together the text of everyone who can be indexed: not hidden, not merged into
// someone else, and with something to go on. thin counts the people who have nothing but a name.
func (s *Service) meaningDocs(ctx context.Context, sn *snapshot, scheme string) (docs []meaningDoc, thin int, err error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT contact_id, body FROM interaction WHERE removed_at IS NULL ORDER BY contact_id, happened_on DESC, logged_at DESC`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	history := map[string][]string{}
	for rows.Next() {
		var id, body string
		if err := rows.Scan(&id, &body); err != nil {
			return nil, 0, err
		}
		if body = strings.Join(strings.Fields(body), " "); body != "" && len(history[id]) < meaningHistory {
			history[id] = append(history[id], body)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for _, p := range sn.people {
		if p.c.MergedInto != "" || p.c.Hidden {
			continue
		}
		var b strings.Builder
		line := func(label, value string) {
			if value = strings.Join(strings.Fields(value), " "); value != "" {
				b.WriteString(label + value + "\n")
			}
		}
		line("Role: ", p.c.Str(meta.FieldRole))
		line("Company: ", p.c.Str(meta.FieldCompany))
		line("Place: ", p.c.Str(meta.FieldLocation))
		line("", p.c.Str(meta.FieldLIHeadline))
		line("", p.c.Str(meta.FieldLIAbout))
		// rolly's own line on a person added by hand says nothing about them.
		var evidence []string
		for _, e := range p.c.List(meta.FieldEvidence) {
			if e != textAddedByYou {
				evidence = append(evidence, e)
			}
		}
		line("How you know them: ", strings.Join(evidence, "; "))
		line("Notes: ", p.c.Str(meta.FieldNote))
		line("History: ", strings.Join(history[p.c.ID], "; "))
		text := strings.TrimSpace(b.String())
		if text == "" {
			thin++
			continue
		}
		if r := []rune(text); len(r) > meaningTextMax {
			text = string(r[:meaningTextMax])
		}
		sum := sha256.Sum256([]byte(scheme + "\n" + text))
		docs = append(docs, meaningDoc{id: p.c.ID, text: text, hash: hex.EncodeToString(sum[:])})
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].id < docs[j].id })
	return docs, thin, nil
}

// MeaningStatus says where meaning-based search stands.
type MeaningStatus struct {
	On      bool   `json:"on"`      // a model is named
	Engine  string `json:"engine"`  // what would do the work, in words
	People  int    `json:"people"`  // people who can be indexed
	Indexed int    `json:"indexed"` // of those, in the index and up to date
	Waiting int    `json:"waiting"` // new or changed since the index was made
	Thin    int    `json:"thin"`    // people with nothing to go on but a name
	Ready   bool   `json:"ready"`   // a search would be answered
	Next    string `json:"next"`    // what to do next, in a sentence
}

// MeaningModels lists the models the server at the saved address already has, for the owner to pick
// from. It only reads: nothing is downloaded and nothing about anyone is sent.
func (s *Service) MeaningModels(ctx context.Context, actor Actor) (vector.ModelList, error) {
	if actor.Kind == KindAgent {
		return vector.ModelList{}, fmt.Errorf("%w: only the owner may look at how meaning-based search is set up", ErrNotAllowed)
	}
	m, err := s.Meta(ctx)
	if err != nil {
		return vector.ModelList{}, err
	}
	base := strings.TrimSpace(m.Settings[meta.SettingMeaningURL])
	if base == "" {
		base = vector.DefaultURL
	}
	return (&vector.Local{BaseURL: base}).List(ctx)
}

// existingIndex reads what the index holds: contact id -> scheme and fingerprint.
func (s *Service) existingIndex(ctx context.Context) (map[string][2]string, error) {
	rows, err := s.db.Reader().QueryContext(ctx, `SELECT contact_id, scheme, text_hash FROM embedding`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][2]string{}
	for rows.Next() {
		var id, scheme, hash string
		if err := rows.Scan(&id, &scheme, &hash); err != nil {
			return nil, err
		}
		out[id] = [2]string{scheme, hash}
	}
	return out, rows.Err()
}

// MeaningStatus reports whether meaning-based search can be used, and what is missing if not. It
// reads the database only: it does not call the model.
func (s *Service) MeaningStatus(ctx context.Context, actor Actor) (*MeaningStatus, error) {
	if actor.Kind == KindAgent {
		return nil, fmt.Errorf("%w: only the owner may look at how meaning-based search is set up", ErrNotAllowed)
	}
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	st := &MeaningStatus{}
	e, err := s.engine(sn.m)
	if err != nil {
		if !errors.Is(err, vector.ErrNotSetUp) {
			return nil, err
		}
		st.Engine = "none"
		st.Next = "Meaning-based search is off. To turn it on, name an embedding model in set-up, under Meaning search (\"Meaning search: model\"). It needs a model server on this computer, such as Ollama."
		return st, nil
	}
	st.On, st.Engine = true, e.Describe()
	docs, thin, err := s.meaningDocs(ctx, sn, schemeOf(e))
	if err != nil {
		return nil, err
	}
	have, err := s.existingIndex(ctx)
	if err != nil {
		return nil, err
	}
	st.People, st.Thin = len(docs), thin
	for _, d := range docs {
		if h, ok := have[d.id]; ok && h[0] == schemeOf(e) && h[1] == d.hash {
			st.Indexed++
		}
	}
	st.Waiting = st.People - st.Indexed
	st.Ready = st.Indexed > 0
	switch {
	case st.People == 0:
		st.Next = "Nobody has anything to go on yet: no role, company, notes or history."
	case st.Indexed == 0:
		st.Next = "Nothing is indexed yet. Make the index: run `rolly embed`, or use the button on the Patterns screen."
	case st.Waiting > 0:
		st.Next = fmt.Sprintf("%d people are new or have changed since the index was made. Make the index again to include them.", st.Waiting)
	default:
		st.Next = "The index is up to date."
	}
	return st, nil
}

// IndexResult says what making the index did.
type IndexResult struct {
	Engine  string `json:"engine"`
	Made    int    `json:"made"`    // vectors made or made again
	Kept    int    `json:"kept"`    // people whose vector was still good
	Removed int    `json:"removed"` // vectors dropped: the person is hidden, merged away or gone
	Thin    int    `json:"thin"`    // people with nothing to go on but a name
}

// IndexMeaning brings the index up to date: it makes a vector for everyone who is new or has
// changed, and drops the vectors of people who are hidden or merged away. progress, when not nil,
// is told how far it has got. What was saved before a failure stays saved, so running it again
// carries on from there.
func (s *Service) IndexMeaning(ctx context.Context, actor Actor, progress func(done, total int)) (*IndexResult, error) {
	if actor.Kind == KindAgent {
		return nil, fmt.Errorf("%w: only the owner may make the index", ErrNotAllowed)
	}
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.engine(sn.m)
	if err != nil {
		return nil, err
	}
	scheme := schemeOf(e)
	docs, thin, err := s.meaningDocs(ctx, sn, scheme)
	if err != nil {
		return nil, err
	}
	have, err := s.existingIndex(ctx)
	if err != nil {
		return nil, err
	}
	res := &IndexResult{Engine: e.Describe(), Thin: thin}
	wanted := map[string]bool{}
	var todo []meaningDoc
	for _, d := range docs {
		wanted[d.id] = true
		if h, ok := have[d.id]; ok && h[0] == scheme && h[1] == d.hash {
			res.Kept++
			continue
		}
		todo = append(todo, d)
	}
	var gone []string
	for id := range have {
		if !wanted[id] {
			gone = append(gone, id)
		}
	}
	sort.Strings(gone)
	if len(gone) > 0 {
		err := s.db.Write(ctx, func(tx *sql.Tx) error {
			for _, id := range gone {
				if _, err := tx.ExecContext(ctx, `DELETE FROM embedding WHERE contact_id = ?`, id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		res.Removed = len(gone)
	}
	dims := 0
	for start := 0; start < len(todo); start += meaningBatch {
		if progress != nil {
			progress(start, len(todo))
		}
		batch := todo[start:min(start+meaningBatch, len(todo))]
		texts := make([]string, len(batch))
		for i, d := range batch {
			texts[i] = d.text
		}
		vecs, err := e.Documents(ctx, texts)
		if err != nil {
			return res, unavailable(err)
		}
		if len(vecs) != len(batch) {
			return res, fmt.Errorf("%w: the engine returned %d vectors for %d people", ErrUnavailable, len(vecs), len(batch))
		}
		now := s.nowMS()
		err = s.db.Write(ctx, func(tx *sql.Tx) error {
			for i, d := range batch {
				q, norm := vector.Quantize(vecs[i])
				if len(q) == 0 || norm == 0 || (dims != 0 && len(q) != dims) {
					return fmt.Errorf("%w: the engine returned a vector rolly cannot use. Is %s an embedding model?", ErrUnavailable, e.Describe())
				}
				dims = len(q)
				if _, err := tx.ExecContext(ctx, `INSERT INTO embedding (contact_id, scheme, text_hash, dims, norm, vector, made_at) VALUES (?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT (contact_id) DO UPDATE SET scheme = excluded.scheme, text_hash = excluded.text_hash, dims = excluded.dims, norm = excluded.norm, vector = excluded.vector, made_at = excluded.made_at`,
					d.id, scheme, d.hash, len(q), norm, vector.Bytes(q), now); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return res, err
		}
		res.Made += len(batch)
	}
	if progress != nil {
		progress(len(todo), len(todo))
	}
	return res, nil
}

// SimilarQuery asks for the people closest in meaning to a person, or to some words. Exactly one of
// ContactID and Text is set.
type SimilarQuery struct {
	ContactID string
	Text      string
	Limit     int
}

// SimilarPerson is one person found.
type SimilarPerson struct {
	ID      string  `json:"id"`
	Name    string  `json:"name,omitempty"`
	Role    string  `json:"role,omitempty"`
	Company string  `json:"company,omitempty"`
	Score   float64 `json:"score"`
}

// SimilarPeople is the answer to a SimilarQuery.
type SimilarPeople struct {
	// LikeID and LikeName are set when the question was "who is like this person".
	LikeID   string `json:"like_id,omitempty"`
	LikeName string `json:"like_name,omitempty"`
	// Text is set when the question was some words.
	Text    string          `json:"text,omitempty"`
	Engine  string          `json:"engine"`
	Indexed int             `json:"indexed"` // how many people the search looked through
	People  []SimilarPerson `json:"people"`
	// How to read the scores.
	About string `json:"about"`
}

const similarAbout = "Best first. The score runs from 1 (the same meaning) down to 0 (unrelated). It compares what is known about each person: role, company, place, LinkedIn text, how you know them, your notes and recent history. Nobody is left out for a low score, so the last ones may have little in common."

// Similar finds people by meaning. It fails, and says why, when there is no engine, the engine does
// not answer, or nothing is indexed: it never answers with a keyword search instead.
func (s *Service) Similar(ctx context.Context, actor Actor, q SimilarQuery) (*SimilarPeople, error) {
	sn, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	v := sightOf(sn.m, actor)
	if v.agent {
		// History also goes into the text, and needs no check here: an agent may read the history
		// of anyone it can see (list_interactions), and the owner has no switch to hold it back.
		var held []string
		for _, key := range meaningFields {
			if !v.reads(key) {
				label := key
				if fd, ok := sn.m.Field(key); ok {
					label = fd.Label
				}
				held = append(held, fmt.Sprintf("%q", label))
			}
		}
		if len(held) > 0 {
			return nil, fmt.Errorf("%w: meaning-based search is built on fields the owner has not let agents read (%s), and who comes up would give them away", ErrNotAllowed, strings.Join(held, ", "))
		}
	}
	text := pagerules.Trim(q.Text)
	if (q.ContactID == "") == (text == "") {
		return nil, fmt.Errorf("%w: say who to compare with (a contact id) or what to look for (some words), one or the other", ErrInvalid)
	}
	e, err := s.engine(sn.m)
	if err != nil {
		return nil, err
	}
	scheme := schemeOf(e)
	out := &SimilarPeople{Engine: e.Describe(), People: []SimilarPerson{}, About: similarAbout}
	if err := s.db.Reader().QueryRowContext(ctx, `SELECT count(*) FROM embedding WHERE scheme = ?`, scheme).Scan(&out.Indexed); err != nil {
		return nil, err
	}
	if out.Indexed == 0 {
		return nil, fmt.Errorf("%w: nothing is indexed yet for %s. The owner makes the index with `rolly embed`, or with the button on the Patterns screen", ErrUnavailable, e.Describe())
	}

	var (
		query []int8
		qnorm float64
		self  string
	)
	if q.ContactID != "" {
		p, err := sn.visible(v, q.ContactID)
		if err != nil {
			return nil, err
		}
		var blob []byte
		err = s.db.Reader().QueryRowContext(ctx, `SELECT vector, norm FROM embedding WHERE contact_id = ? AND scheme = ?`, p.c.ID, scheme).Scan(&blob, &qnorm)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s is not in the index. Either nothing is known about them beyond a name, or they were added or changed since the index was made", ErrUnavailable, p.c.ID)
		}
		if err != nil {
			return nil, err
		}
		query, self, out.LikeID = vector.Unpack(blob), p.c.ID, p.c.ID
		if v.reads(meta.FieldName) {
			out.LikeName = p.c.Name()
		}
	} else {
		if r := []rune(text); len(r) > meaningQueryMax {
			text = string(r[:meaningQueryMax])
		}
		vec, err := e.Query(ctx, text)
		if err != nil {
			return nil, unavailable(err)
		}
		if query, qnorm = vector.Quantize(vec); qnorm == 0 {
			return nil, fmt.Errorf("%w: the engine returned a vector rolly cannot use. Is %s an embedding model?", ErrUnavailable, e.Describe())
		}
		out.Text = text
	}

	rows, err := s.db.Reader().QueryContext(ctx, `SELECT contact_id, vector, norm FROM embedding WHERE scheme = ? AND dims = ?`, scheme, len(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	limit := pageSize(q.Limit, MeaningPageSize, MeaningMaxPeople)
	best := vector.NewBest(limit)
	for rows.Next() {
		var (
			id   string
			blob []byte
			norm float64
		)
		if err := rows.Scan(&id, &blob, &norm); err != nil {
			return nil, err
		}
		// The index may be a little behind: someone hidden or merged away since it was made is
		// left out here, whoever is asking.
		p := sn.byID[id]
		if id == self || p == nil || p.c.MergedInto != "" || p.c.Hidden {
			continue
		}
		best.Add(vector.Hit{ID: id, Score: vector.Score(query, qnorm, blob, norm)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, h := range best.Hits() {
		p := sn.byID[h.ID]
		found := SimilarPerson{ID: h.ID, Score: math.Round(h.Score*1000) / 1000}
		if v.reads(meta.FieldName) {
			found.Name = p.c.Name()
		}
		if v.reads(meta.FieldRole) {
			found.Role = p.c.Str(meta.FieldRole)
		}
		if v.reads(meta.FieldCompany) {
			found.Company = p.c.Str(meta.FieldCompany)
		}
		out.People = append(out.People, found)
	}
	return out, nil
}
