package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/remote"
)

// The owner's side of the remote door (ADR-007): the switch, the public address, the sign-ins
// waiting for an answer, and the connections already approved. These addresses are on the main
// port, behind the same three checks as the rest of set-up. The remote port cannot reach them, so
// an app can never approve itself.

func (h *handler) remoteRoutes(api func(string, func(http.ResponseWriter, *http.Request) error)) {
	api("GET /api/admin/remote", h.remoteGet)
	api("POST /api/admin/remote", h.remoteSet)
	api("POST /api/admin/remote/connect", h.remoteConnect)
	api("POST /api/admin/remote/approve", h.remoteApprove)
	api("POST /api/admin/remote/requests/{id}/refuse", h.remoteRefuse)
	api("POST /api/admin/remote/connections/{id}/end", h.remoteEnd)
}

// remoteView is what the set-up screens draw.
func (h *handler) remoteView(ctx context.Context) (map[string]any, error) {
	st, err := h.cfg.Core.Remote(ctx)
	if err != nil {
		return nil, err
	}
	waiting := []remote.Waiting{}
	var takingUntil int64 // until when a new app may connect; 0 means none may
	if h.cfg.Remote != nil && st.Open() {
		// The list of connections should not call one working that can no longer work.
		h.cfg.Remote.Tidy(ctx)
		waiting = h.cfg.Remote.Waiting()
		if until := h.cfg.Remote.TakingNewUntil(st); !until.IsZero() {
			takingUntil = until.UnixMilli()
		}
	}
	grants, err := h.cfg.Core.RemoteGrants(ctx)
	if err != nil {
		return nil, err
	}
	link := ""
	if st.Address != "" {
		link = st.Resource()
	}
	return map[string]any{
		"on": st.On, "address": st.Address, "link": link,
		"listening": h.cfg.RemoteLocal, // where the remote port is open on this computer, or ""
		"waiting":   waiting, "connections": grants, "taking_until": takingUntil,
	}, nil
}

func (h *handler) remoteGet(w http.ResponseWriter, r *http.Request) error {
	view, err := h.remoteView(r.Context())
	if err != nil {
		return err
	}
	return send(w, view)
}

func (h *handler) remoteSet(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		On      bool   `json:"on"`
		Address string `json:"address"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	on := "0"
	if in.On {
		on = "1"
	}
	err := h.cfg.Core.SetSettings(r.Context(), core.Owner, map[string]string{meta.SettingRemoteOn: on, meta.SettingRemoteAddress: in.Address})
	if err != nil {
		return err
	}
	// A change to the switch or the address also ends the time for connecting a new app.
	if h.cfg.Remote != nil {
		h.cfg.Remote.StopTakingNew()
	}
	return send(w, ok{})
}

// remoteConnect is the owner saying "I am about to connect an app", or taking that back. Until the
// owner says so, the remote door takes no new app and starts no sign-in.
func (h *handler) remoteConnect(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Open bool `json:"open"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if h.cfg.Remote == nil {
		return remote.ErrNotOpen
	}
	if !in.Open {
		h.cfg.Remote.StopTakingNew()
		return send(w, map[string]any{"taking_until": 0})
	}
	until, err := h.cfg.Remote.TakeNew(r.Context())
	if err != nil {
		return err
	}
	return send(w, map[string]any{"taking_until": until.UnixMilli()})
}

// remoteApprove is the owner's yes. It names the sign-in by the short code the owner read in the
// browser that started it. The set-up screens never show that code, so a request a stranger
// started cannot be picked from the list by mistake.
func (h *handler) remoteApprove(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Code  string `json:"code"`
		Scope string `json:"scope"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if h.cfg.Remote == nil {
		return remote.ErrGone
	}
	g, err := h.cfg.Remote.Approve(r.Context(), in.Code, in.Scope)
	if err != nil {
		return err
	}
	return send(w, map[string]any{"connection": g})
}

func (h *handler) remoteRefuse(w http.ResponseWriter, r *http.Request) error {
	if h.cfg.Remote == nil {
		return remote.ErrGone
	}
	if err := h.cfg.Remote.Refuse(r.PathValue("id")); err != nil {
		return err
	}
	return send(w, ok{})
}

func (h *handler) remoteEnd(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.EndRemoteGrant(r.Context(), core.Owner, r.PathValue("id")); err != nil {
		return err
	}
	return send(w, ok{})
}

// throughProxy says whether a request was passed on by a proxy or a tunnel. Those add headers of
// their own, and nothing that runs on this computer and talks to rolly directly does.
//
// The main port is for this computer only. A tunnel pointed at it by mistake would put the screens
// on the internet, so the main port refuses anything that came through one. This is a second
// guard, not the first: a tunnel can be told to strip its headers. The first is that the remote
// door has a port of its own, and that is the one the owner is told to use.
func throughProxy(r *http.Request) bool {
	for name := range r.Header {
		switch {
		case name == "Forwarded", name == "Via", name == "X-Real-Ip", name == "True-Client-Ip",
			strings.HasPrefix(name, "X-Forwarded-"), strings.HasPrefix(name, "Cf-"),
			strings.HasPrefix(name, "Ngrok-"), strings.HasPrefix(name, "Tailscale-"):
			return true
		}
	}
	return false
}
