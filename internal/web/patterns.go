package web

import (
	"net/http"
	"strconv"

	"github.com/agentic-incubator/rolly/internal/core"
)

// The pattern reports screen (/patterns) and the calls it makes: the reports, and finding people by
// meaning. The counting and the searching are the core's; this only passes them along to the
// signed-in owner.

func (h *handler) patternRoutes(mux *http.ServeMux, api func(string, func(http.ResponseWriter, *http.Request) error)) {
	mux.HandleFunc("GET /patterns", func(w http.ResponseWriter, r *http.Request) { h.serveStatic(w, r, "patterns.html") })
	api("GET /api/patterns", h.patternList)
	api("GET /api/patterns/{report}", h.pattern)
	api("GET /api/meaning", h.meaningStatus)
	api("POST /api/meaning/index", h.meaningIndex)
	api("POST /api/meaning/search", h.meaningSearch)
}

func (h *handler) meaningStatus(w http.ResponseWriter, r *http.Request) error {
	st, err := h.cfg.Core.MeaningStatus(r.Context(), core.Owner)
	if err != nil {
		return err
	}
	return send(w, st)
}

// meaningIndex makes the index, or brings it up to date. It answers when it is done. If the browser
// goes away first the work stops, and what was saved stays saved.
func (h *handler) meaningIndex(w http.ResponseWriter, r *http.Request) error {
	res, err := h.cfg.Core.IndexMeaning(r.Context(), core.Owner, nil)
	if err != nil {
		return err
	}
	return send(w, res)
}

// meaningSearch takes the words in the body of the request, not in its address, so that what the
// owner is looking for is not left in a log or a history.
func (h *handler) meaningSearch(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Text      string `json:"text"`
		ContactID string `json:"contact_id"`
		Limit     int    `json:"limit"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	found, err := h.cfg.Core.Similar(r.Context(), core.Owner, core.SimilarQuery{Text: in.Text, ContactID: in.ContactID, Limit: in.Limit})
	if err != nil {
		return err
	}
	return send(w, found)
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
