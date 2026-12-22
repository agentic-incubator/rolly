package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/enrich"
	"github.com/agentic-incubator/rolly/internal/hunter"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// The set-up screens' Hunter.io calls (ADR-008). Only the signed-in owner reaches them. The key goes
// in and is never sent back out.

const hunterTestLimit = 45 * time.Second

func (h *handler) hunterRoutes(api func(string, func(http.ResponseWriter, *http.Request) error)) {
	api("GET /api/admin/hunter", h.hunterState)
	api("PUT /api/admin/hunter", h.hunterSave)
	api("DELETE /api/admin/hunter", h.hunterRemove)
	api("POST /api/admin/hunter/test", h.hunterTest)
	api("POST /api/people/{id}/hunter/accept", h.hunterAccept)
	api("DELETE /api/people/{id}/hunter", h.hunterForget)
}

type hunterState struct {
	Key string `json:"key"` // where the key comes from: none, file or env
}

func (h *handler) hunterState(w http.ResponseWriter, _ *http.Request) error {
	_, from, err := h.cfg.HunterKeys.Load()
	if err != nil {
		return err
	}
	return send(w, hunterState{Key: from})
}

// hunterSave keeps a new key, if one was sent, and switches Hunter on. It will not switch it on
// without a key.
func (h *handler) hunterSave(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Key string `json:"key"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if in.Key != "" {
		if err := h.cfg.HunterKeys.Save(in.Key); err != nil {
			return fmt.Errorf("%w: %s", core.ErrInvalid, err.Error())
		}
	}
	if _, from, err := h.cfg.HunterKeys.Load(); err != nil {
		return err
	} else if from == hunter.FromNowhere {
		return fmt.Errorf("%w: paste your Hunter key first", core.ErrInvalid)
	}
	if err := h.cfg.Core.SetSettings(r.Context(), core.Owner, map[string]string{meta.SettingHunterOn: "1"}); err != nil {
		return err
	}
	return h.hunterState(w, r)
}

// hunterRemove switches Hunter off and deletes the key file.
func (h *handler) hunterRemove(w http.ResponseWriter, r *http.Request) error {
	h.enrich.Stop()
	h.enrich.Forget()
	if err := h.cfg.Core.SetSettings(r.Context(), core.Owner, map[string]string{meta.SettingHunterOn: "0"}); err != nil {
		return err
	}
	if err := h.cfg.HunterKeys.Remove(); err != nil {
		return err
	}
	return h.hunterState(w, r)
}

type hunterAnswer struct {
	Account *hunter.Account `json:"account,omitempty"`
	Problem string          `json:"problem,omitempty"` // why not, in words
}

// hunterTest asks Hunter about the account behind a key: the one sent, or else the one kept. It runs
// only when the owner presses the button, costs nothing and sends nothing about anyone.
func (h *handler) hunterTest(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Key string `json:"key"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	key := in.Key
	if key != "" {
		var err error
		if key, err = hunter.CleanKey(key); err != nil {
			return send(w, hunterAnswer{Problem: err.Error()})
		}
	} else {
		kept, from, err := h.cfg.HunterKeys.Load()
		if err != nil {
			return err
		}
		if from == hunter.FromNowhere {
			return send(w, hunterAnswer{Problem: "Paste your Hunter key first."})
		}
		key = kept
	}
	m, err := h.cfg.Core.Meta(r.Context())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(r.Context(), hunterTestLimit)
	defer cancel()
	client := &hunter.Client{Key: key, Policy: enrich.Policy(m), BaseURL: h.cfg.HunterURL}
	account, err := client.Account(ctx)
	if err != nil {
		return send(w, hunterAnswer{Problem: err.Error() + "."})
	}
	return send(w, hunterAnswer{Account: &account})
}

// hunterAccept takes one thing Hunter said as the owner's own edit.
func (h *handler) hunterAccept(w http.ResponseWriter, r *http.Request) error {
	var in core.HunterSays
	if err := read(w, r, &in); err != nil {
		return err
	}
	change, err := h.cfg.Core.AcceptEnrichment(r.Context(), core.Owner, r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}

// hunterForget removes everything Hunter said about one person.
func (h *handler) hunterForget(w http.ResponseWriter, r *http.Request) error {
	change, err := h.cfg.Core.RemoveEnrichment(r.Context(), core.Owner, r.PathValue("id"))
	if err != nil {
		return err
	}
	return send(w, changed{Change: change})
}
