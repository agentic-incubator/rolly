package enrich

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// Service fills gaps. One run works at a time.
type Service struct {
	Core    *core.Service
	Keys    hunter.Keys
	BaseURL string // empty except in tests
	Now     func() time.Time
	Backup  func(context.Context) error // saves a copy before a run changes anything
	// Wait pauses between requests. Nil means a real pause.
	Wait func(context.Context, time.Duration) error

	mu     sync.Mutex
	cancel context.CancelFunc // set while a run is working
	done   chan struct{}
	found  *Found // the last colleague search, in memory only
}

// ErrOff says Hunter is not set up.
var ErrOff = fmt.Errorf("%w: Hunter is not set up. Turn it on in set-up, under Hunter", core.ErrInvalid)

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func number(m *meta.Meta, key string) int {
	i := slices.IndexFunc(meta.HunterNumbers, func(n meta.NumberSetting) bool { return n.Key == key })
	if n, err := strconv.Atoi(m.Setting(key)); err == nil {
		return n
	}
	return meta.HunterNumbers[i].Default
}

// Policy is the patience the owner set.
func Policy(m *meta.Meta) hunter.Policy {
	seconds := func(key string) time.Duration { return time.Duration(number(m, key)) * time.Second }
	return hunter.Policy{Retries: number(m, meta.SettingHunterRetries), FirstWait: seconds(meta.SettingHunterFirstWait),
		LongestWait: seconds(meta.SettingHunterLongestWait), Timeout: seconds(meta.SettingHunterTimeout)}
}

func checkWant(want []string) error {
	if len(want) == 0 {
		return fmt.Errorf("%w: tick at least one thing to look for", core.ErrInvalid)
	}
	for _, key := range want {
		if !slices.Contains(Fields, key) {
			return fmt.Errorf("%w: Hunter does not fill %q", core.ErrInvalid, key)
		}
	}
	return nil
}

// Preview says what looking these people up would do and cost. It sends nothing. With one person it
// asks again about someone asked about recently, since the owner chose them by name.
func (s *Service) Preview(ctx context.Context, people []*core.Contact, want []string, hints Hints) (Preview, error) {
	p := Preview{Chosen: len(people), Skipped: []Skip{}, People: []string{}}
	if err := checkWant(want); err != nil {
		return p, err
	}
	r, err := s.rules(ctx, len(people) == 1)
	if err != nil {
		return p, err
	}
	p.Limit = float64(number(r.m, meta.SettingHunterMaxCredits))
	counts := map[string]int{}
	var order []string
	for _, c := range people {
		family, err := s.family(ctx, c)
		if err != nil {
			return p, err
		}
		j, why := r.plan(family, want, hints)
		if why != "" {
			if counts[why] == 0 {
				order = append(order, why)
			}
			counts[why]++
			p.NeedsMatch = len(people) == 1 && why == whyNoMatch
			continue
		}
		p.People = append(p.People, c.ID)
		p.Most += j.most()
		if p.Most <= p.Limit+0.001 {
			p.Fits++
		}
	}
	p.Ready = len(p.People)
	for _, why := range order {
		p.Skipped = append(p.Skipped, Skip{why, counts[why]})
	}
	return p, nil
}

// client makes a Hunter client from the key and settings as they are now.
func (s *Service) client(m *meta.Meta) (*hunter.Client, error) {
	key, from, err := s.Keys.Load()
	if err != nil {
		return nil, err
	}
	if m.Setting(meta.SettingHunterOn) != "1" || from == hunter.FromNowhere {
		return nil, ErrOff
	}
	return &hunter.Client{Key: key, Policy: Policy(m), BaseURL: s.BaseURL, Wait: s.Wait}, nil
}

// Start files a run for these people. Call Work, or Go, to do it.
func (s *Service) Start(ctx context.Context, people []string, want []string) (int64, error) {
	if err := checkWant(want); err != nil {
		return 0, err
	}
	m, err := s.Core.Meta(ctx)
	if err != nil {
		return 0, err
	}
	if _, err := s.client(m); err != nil {
		return 0, err
	}
	if s.Backup != nil {
		if err := s.Backup(ctx); err != nil {
			return 0, fmt.Errorf("a copy could not be saved first, so nothing was looked up: %w", err)
		}
	}
	return s.Core.StartRun(ctx, core.Owner, want, float64(number(m, meta.SettingHunterMaxCredits)), people)
}

// Resume readies a stopped run to carry on, with the limit as it is now on top of what it spent.
func (s *Service) Resume(ctx context.Context, id int64) error {
	run, err := s.Core.LoadRun(ctx, id)
	if err != nil || run == nil {
		return errors.Join(err, fmt.Errorf("%w: there is no run to carry on", core.ErrNotFound))
	}
	m, err := s.Core.Meta(ctx)
	if err != nil {
		return err
	}
	if _, err := s.client(m); err != nil {
		return err
	}
	return s.Core.ResumeRun(ctx, core.Owner, id, run.Spent+float64(number(m, meta.SettingHunterMaxCredits)))
}

// Go works a run in the background.
func (s *Service) Go(id int64, hints Hints, failed func(error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return fmt.Errorf("%w: a run is already working", core.ErrConflict)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.cancel, s.done = cancel, done
	go func() {
		defer func() {
			cancel()
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
			close(done)
		}()
		if err := s.Work(ctx, id, hints); err != nil && failed != nil {
			failed(err)
		}
	}()
	return nil
}

// Working says whether a run is being worked in this program.
func (s *Service) Working() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancel != nil
}

// Stop asks the working run to stop, and waits until it has.
func (s *Service) Stop() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

// Work looks up everyone still waiting in a run. It saves as it goes, so it can be carried on.
func (s *Service) Work(ctx context.Context, id int64, hints Hints) error {
	// What has been learnt is filed even after a Stop.
	keep := context.WithoutCancel(ctx)
	run, err := s.Core.LoadRun(keep, id)
	if err != nil {
		return err
	}
	if run == nil {
		return fmt.Errorf("%w: there is no such run", core.ErrNotFound)
	}
	stop := func(note string) error { return s.Core.SetRun(keep, core.Owner, id, core.RunPaused, note) }
	// The people were chosen when the run started, so a recent ask does not leave anyone out now.
	r, err := s.rules(keep, true)
	if err != nil {
		return errors.Join(err, stop("rolly could not carry on."))
	}
	client, err := s.client(r.m)
	if err != nil {
		return errors.Join(err, stop("Hunter is not set up."))
	}
	gap := time.Second / time.Duration(number(r.m, meta.SettingHunterRate))
	pauseAfter, row, spent := number(r.m, meta.SettingHunterPauseAfter), 0, run.Spent
	for _, item := range run.Items {
		if item.State != core.ItemWaiting {
			continue
		}
		if ctx.Err() != nil {
			return stop("You stopped it.")
		}
		// Hunter switched off, or its key taken away, stops a run that is already going. So does a
		// change to who may be looked up.
		if r, err = s.rules(keep, true); err != nil {
			return errors.Join(err, stop("rolly could not carry on."))
		}
		now, err := s.client(r.m)
		if err != nil {
			return stop("Hunter was switched off.")
		}
		client.Key, client.Policy = now.Key, now.Policy
		card, err := s.Core.Card(keep, item.ContactID)
		if err != nil {
			return errors.Join(err, stop("rolly could not carry on."))
		}
		family, err := s.family(keep, card.Contact)
		if err != nil {
			return errors.Join(err, stop("rolly could not carry on."))
		}
		j, why := r.plan(family, run.Want, hints)
		if why != "" {
			item.State, item.Detail = core.ItemNothing, why
			if err := s.Core.RecordLookup(keep, core.Owner, id, item, 0, ""); err != nil {
				return err
			}
			continue
		}
		if spent+j.most() > run.MaxCredits+0.001 {
			return stop("It reached the most credits one run may use.")
		}
		answer, credits, err := s.look(ctx, client, j, gap)
		spent += credits
		item.ContactID = card.Contact.ID
		switch {
		case err == nil:
			item.State, item.Detail, item.ChangeID, err = s.file(keep, card.Contact, j, answer)
			if err != nil {
				item.State, item.Detail = core.ItemFailed, "rolly could not keep the answer."
			}
			row = 0
		case errors.Is(err, hunter.ErrNotFound):
			item.State, item.Detail, row = core.ItemNothing, "Hunter has nothing on them.", 0
		case errors.Is(err, hunter.ErrClaimed):
			item.State, item.Detail, row = core.ItemBlocked, "They asked Hunter to stop using their data. rolly kept nothing and will not ask again.", 0
		case ctx.Err() != nil:
			return errors.Join(s.Core.RecordLookup(keep, core.Owner, id, core.RunItem{ContactID: item.ContactID, State: core.ItemWaiting}, credits, ""), stop("You stopped it."))
		case errors.Is(err, hunter.ErrBadKey), errors.Is(err, hunter.ErrNoCredits):
			return errors.Join(s.Core.RecordLookup(keep, core.Owner, id, core.RunItem{ContactID: item.ContactID, State: core.ItemWaiting}, credits, ""), stop(err.Error()+"."))
		default:
			item.State, item.Detail = core.ItemFailed, err.Error()+"."
			row++
			if errors.Is(err, hunter.ErrTooFast) {
				gap *= 2
			}
		}
		if err := s.Core.RecordLookup(keep, core.Owner, id, item, credits, s.now().Format(time.DateOnly)); err != nil {
			return err
		}
		if row >= pauseAfter {
			return stop(fmt.Sprintf("%d people in a row failed. %s", row, item.Detail))
		}
	}
	return s.Core.SetRun(keep, core.Owner, id, core.RunDone, "")
}

// reply is what one person's lookups gave.
type reply struct {
	hunter.Answer
	found bool // the email came from the email search
}

// look asks about one person, the cheapest way first. It returns the credits to count, which is the
// most it could have cost when an answer never arrived.
func (s *Service) look(ctx context.Context, c *hunter.Client, j job, gap time.Duration) (reply, float64, error) {
	var out reply
	var spent float64
	wait := func() error {
		if s.Wait != nil {
			return s.Wait(ctx, gap)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(gap):
			return nil
		}
	}
	missed := false
	if j.byEnrich() {
		if err := wait(); err != nil {
			return out, spent, err
		}
		a, err := c.Enrich(ctx, hunter.Query{Email: j.email, LinkedIn: j.linkedin})
		spent += a.Credits
		switch {
		case err == nil:
			out.Answer = a
		case errors.Is(err, hunter.ErrNotFound):
			missed = true
		default:
			if errors.Is(err, hunter.ErrUnavailable) {
				spent += costEnrich
			}
			return out, spent, err
		}
	}
	if j.byFind() && out.Email == "" {
		if err := wait(); err != nil {
			return out, spent, err
		}
		a, err := c.Find(ctx, hunter.Query{LinkedIn: j.linkedin, Name: j.name, Company: j.company, Domain: j.domain})
		spent += a.Credits
		switch {
		case err == nil && a.Email != "":
			first := out.Answer
			out.Answer, out.found = a, true
			// Keep what the first lookup said that the search did not.
			if first.Role != "" {
				out.Role = first.Role
			}
			if first.Company != "" {
				out.Company = first.Company
			}
			out.Location = first.Location
		case err == nil, errors.Is(err, hunter.ErrNotFound):
			missed = missed || !j.byEnrich()
		default:
			if errors.Is(err, hunter.ErrUnavailable) {
				spent += costFind
			}
			return out, spent, err
		}
	}
	if missed && !out.found {
		return out, spent, hunter.ErrNotFound
	}
	return out, spent, nil
}

// file keeps what was asked for. A sure answer fills the empty box; the rest wait for the owner.
func (s *Service) file(ctx context.Context, c *core.Contact, j job, a reply) (state, detail string, change int64, err error) {
	in := core.Enrichment{Fields: map[string]any{}, Waiting: map[string]any{},
		Lookup: core.Lookup{Date: s.now().Format(time.DateOnly), Kind: "enrichment"}}
	same := sameName(c.Name(), a.Name)
	in.Lookup.Name = a.Name
	if a.found {
		in.Lookup.Kind, in.Lookup.Score = "email_finder", a.Score
		if a.Guess {
			in.Lookup.Email = "inferred"
		}
	}
	for _, key := range j.missing {
		value := map[string]string{meta.FieldRole: a.Role, meta.FieldEmails: a.Email, meta.FieldCompany: a.Company,
			meta.FieldLocation: a.Location, meta.FieldPhones: a.Phone}[key]
		if value == "" {
			continue
		}
		var sure bool
		switch key {
		case meta.FieldEmails:
			sure = same && (!a.found || a.Verified && a.Score >= 90)
		case meta.FieldRole, meta.FieldCompany, meta.FieldLocation:
			// Matched on the person's own email or profile, and the name agrees.
			sure = same && j.byEnrich() && (!a.found || key == meta.FieldLocation)
		}
		var v any = value
		if key == meta.FieldEmails || key == meta.FieldPhones {
			v = []any{value}
		}
		if sure {
			in.Fields[key] = v
		} else {
			in.Waiting[key] = v
		}
	}
	if len(in.Fields)+len(in.Waiting) == 0 {
		return core.ItemNothing, "Hunter had nothing for what you asked.", 0, nil
	}
	change, err = s.Core.AddEnrichment(ctx, core.Owner, c.ID, in)
	if errors.Is(err, core.ErrInvalid) {
		return core.ItemFailed, "Hunter's answer could not be kept: " + err.Error(), 0, nil
	}
	return core.ItemFound, "", change, err
}
