package web

import (
	"net/http"
	"strconv"

	"github.com/pacphi/rolly/internal/core"
)

// The pattern reports screen (/patterns) and the two calls it makes. The counting is the core's;
// this only passes a report along to the signed-in owner.

func (h *handler) patternRoutes(mux *http.ServeMux, api func(string, func(http.ResponseWriter, *http.Request) error)) {
	mux.HandleFunc("GET /patterns", func(w http.ResponseWriter, r *http.Request) { h.serveStatic(w, r, "patterns.html") })
	api("GET /api/patterns", h.patternList)
	api("GET /api/patterns/{report}", h.pattern)
}

func (h *handler) patternList(w http.ResponseWriter, _ *http.Request) error {
	return send(w, map[string]any{"reports": core.Reports()})
}

func (h *handler) pattern(w http.ResponseWriter, r *http.Request) error {
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	rep, err := h.cfg.Core.Report(r.Context(), core.Owner, r.PathValue("report"), offset, limit)
	if err != nil {
		return err
	}
	return send(w, rep)
}
