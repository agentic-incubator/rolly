package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// Filling gaps (ADR-008), for the signed-in owner only. A preview sends nothing about anyone; only
// starting or carrying on a run does.

func newEnrich(cfg Config) *enrich.Service {
	return &enrich.Service{Core: cfg.Core, Keys: cfg.HunterKeys, BaseURL: cfg.HunterURL, Now: cfg.Now,
		Backup: func(ctx context.Context) error {
			_, err := backup.Create(ctx, cfg.DB, cfg.Folders.Photos, cfg.Folders.Backups, cfg.Now())
			return err
		}}
}

func (h *handler) enrichRoutes(api func(string, func(http.ResponseWriter, *http.Request) error)) {
	api("GET /api/enrich", h.enrichState)
	api("POST /api/enrich/preview", h.enrichPreview)
	api("POST /api/enrich/runs", h.enrichStart)
	api("POST /api/enrich/runs/{id}/stop", h.enrichStop)
	api("POST /api/enrich/runs/{id}/resume", h.enrichResume)
	api("POST /api/enrich/runs/{id}/undo", h.enrichUndo)
	api("POST /api/enrich/runs/{id}/close", h.enrichClose)
	api("GET /api/colleagues/{id}", h.colleaguePlace)
	api("POST /api/colleagues/count", h.colleagueCount)
	api("POST /api/colleagues/search", h.colleagueSearch)
	api("POST /api/colleagues/add", h.colleagueAdd)
	api("POST /api/colleagues/undo", h.colleagueUndo)
}

type enrichState struct {
	Ready bool           `json:"ready"` // Hunter is on and there is a key
	Run   *enrich.Report `json:"run"`
}

func (h *handler) enrichState(w http.ResponseWriter, r *http.Request) error {
	m, err := h.cfg.Core.Meta(r.Context())
	if err != nil {
		return err
	}
	_, from, err := h.cfg.HunterKeys.Load()
	if err != nil {
		return err
	}
	run, err := h.enrich.Report(r.Context(), 0)
	if err != nil {
		return err
	}
	return send(w, enrichState{Ready: m.Setting(meta.SettingHunterOn) == "1" && from != hunter.FromNowhere, Run: run})
}

type enrichAsk struct {
	Want []string   `json:"want"`
	Who  enrich.Who `json:"who"`
	enrich.Hints
}

func (h *handler) preview(w http.ResponseWriter, r *http.Request) (enrichAsk, enrich.Preview, error) {
	var in enrichAsk
	if err := read(w, r, &in); err != nil {
		return in, enrich.Preview{}, err
	}
	people, err := h.enrich.People(r.Context(), in.Who)
	if err != nil {
		return in, enrich.Preview{}, err
	}
	p, err := h.enrich.Preview(r.Context(), people, in.Want, in.Hints)
	return in, p, err
}

func (h *handler) enrichPreview(w http.ResponseWriter, r *http.Request) error {
	_, p, err := h.preview(w, r)
	if err != nil {
		return err
	}
	return send(w, p)
}

// enrichStart works the people out again from what was asked, so the list sent is never trusted.
func (h *handler) enrichStart(w http.ResponseWriter, r *http.Request) error {
	in, p, err := h.preview(w, r)
	if err != nil {
		return err
	}
	if h.enrich.Working() {
		return fmt.Errorf("%w: a run is already working", core.ErrConflict)
	}
	id, err := h.enrich.Start(r.Context(), p.People, in.Want)
	if err != nil {
		return err
	}
	if err := h.enrich.Go(id, in.Hints, h.runFailed); err != nil {
		return err
	}
	return h.enrichState(w, r)
}

// runFailed notes that a run broke off. No contact detail is in the message.
func (h *handler) runFailed(err error) {
	_, _ = fmt.Fprintf(h.cfg.Log, "rolly: filling gaps stopped: %v\n", err)
}

func runID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%w: there is no such run", core.ErrNotFound)
	}
	return id, nil
}

func (h *handler) enrichStop(w http.ResponseWriter, r *http.Request) error {
	h.enrich.Stop()
	return h.enrichState(w, r)
}

func (h *handler) enrichResume(w http.ResponseWriter, r *http.Request) error {
	id, err := runID(r)
	if err != nil {
		return err
	}
	if h.enrich.Working() {
		return fmt.Errorf("%w: a run is already working", core.ErrConflict)
	}
	if err := h.enrich.Resume(r.Context(), id); err != nil {
		return err
	}
	if err := h.enrich.Go(id, enrich.Hints{}, h.runFailed); err != nil {
		return err
	}
	return h.enrichState(w, r)
}

func (h *handler) enrichUndo(w http.ResponseWriter, r *http.Request) error {
	id, err := runID(r)
	if err != nil {
		return err
	}
	h.enrich.Stop()
	undone, kept, err := h.cfg.Core.UndoRun(r.Context(), core.Owner, id)
	if err != nil {
		return err
	}
	if err := h.cfg.Core.SetRun(r.Context(), core.Owner, id, core.RunClosed, ""); err != nil {
		return err
	}
	return send(w, map[string]int{"undone": undone, "kept": kept})
}

func (h *handler) enrichClose(w http.ResponseWriter, r *http.Request) error {
	id, err := runID(r)
	if err != nil {
		return err
	}
	h.enrich.Stop()
	if err := h.cfg.Core.SetRun(r.Context(), core.Owner, id, core.RunClosed, ""); err != nil {
		return err
	}
	return h.enrichState(w, r)
}

// colleaguePlace says where a person works, so the steps can start. It asks Hunter nothing.
func (h *handler) colleaguePlace(w http.ResponseWriter, r *http.Request) error {
	card, err := h.cfg.Core.Card(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	m, err := h.cfg.Core.Meta(r.Context())
	if err != nil {
		return err
	}
	_, from, err := h.cfg.HunterKeys.Load()
	if err != nil {
		return err
	}
	return send(w, struct {
		enrich.Place
		Ready       bool     `json:"ready"`
		Departments []string `json:"departments"`
		Seniorities []string `json:"seniorities"`
		Most        int      `json:"most"`
		Start       int      `json:"start"`
	}{enrich.PlaceOf(card.Contact), m.Setting(meta.SettingHunterOn) == "1" && from != hunter.FromNowhere,
		enrich.Departments, enrich.Seniorities, enrich.MostColleagues, enrich.DefaultColleagues})
}

func (h *handler) colleagueCount(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Domain string `json:"domain"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	out, err := h.enrich.Count(r.Context(), in.Domain)
	if err != nil {
		return err
	}
	return send(w, out)
}

func (h *handler) colleagueSearch(w http.ResponseWriter, r *http.Request) error {
	var in enrich.Wanted
	if err := read(w, r, &in); err != nil {
		return err
	}
	out, err := h.enrich.Find(r.Context(), in)
	if err != nil {
		return err
	}
	return send(w, out)
}

type colleaguePick struct {
	Search string `json:"search"`
	Picked []int  `json:"picked"`
}

func (h *handler) colleagueAdd(w http.ResponseWriter, r *http.Request) error {
	var in colleaguePick
	if err := read(w, r, &in); err != nil {
		return err
	}
	added, err := h.enrich.Add(r.Context(), in.Search, in.Picked)
	if err != nil {
		return err
	}
	return send(w, map[string]int{"added": added})
}

func (h *handler) colleagueUndo(w http.ResponseWriter, r *http.Request) error {
	var in colleaguePick
	if err := read(w, r, &in); err != nil {
		return err
	}
	kept, err := h.enrich.UndoAdd(r.Context(), in.Search)
	if err != nil {
		return err
	}
	return send(w, map[string]int{"kept": kept})
}
