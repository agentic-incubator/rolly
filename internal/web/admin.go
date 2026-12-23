package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"

	"github.com/agentic-incubator/rolly/internal/backup"
	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
	"github.com/agentic-incubator/rolly/internal/vector"
)

// The admin screens: lists, fields, views, settings, the set-up file, access tokens and the list of
// what agents changed. They are the
// owner's alone. Every route here sits behind the same checks as the rolodex (this computer's
// address, rolly's own page, a signed-in browser), and none of them accepts an access token: a token
// is for an agent, and agents get no admin tools (ADR-003).

// maxSetup is the largest set-up file rolly reads. A real one is a few dozen kilobytes.
const maxSetup = 4 << 20

func (h *handler) adminRoutes(mux *http.ServeMux, api func(pattern string, fn func(http.ResponseWriter, *http.Request) error)) {
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) { h.serveStatic(w, r, "admin.html") })
	api("GET /api/admin", h.adminBoot)
	api("POST /api/admin/lists", h.listAdd)
	api("POST /api/admin/lists/{list}", h.listRename)
	api("DELETE /api/admin/lists/{list}", h.listDelete)
	api("POST /api/admin/lists/{list}/choices", h.choiceAdd)
	api("POST /api/admin/lists/{list}/choices/{key}", h.choiceUpdate)
	api("DELETE /api/admin/lists/{list}/choices/{key}", h.choiceDelete)
	api("POST /api/admin/fields", h.fieldAdd)
	api("POST /api/admin/fields/{key}", h.fieldUpdate)
	api("DELETE /api/admin/fields/{key}", h.fieldDelete)
	api("POST /api/admin/views", h.viewAdd)
	api("POST /api/admin/views/{key}", h.viewUpdate)
	api("DELETE /api/admin/views/{key}", h.viewDelete)
	api("POST /api/admin/settings", h.settingsSave)
	api("GET /api/admin/setup", h.setupDownload)
	api("POST /api/admin/setup", h.setupUpload)
	api("POST /api/admin/tokens", h.tokenAdd)
	api("POST /api/admin/tokens/{id}/revoke", h.tokenRevoke)
	h.remoteRoutes(api)
	api("GET /api/admin/activity", h.activity)
	api("GET /api/admin/models", h.models)
	h.hunterRoutes(api)
	h.enrichRoutes(api)
}

// modelList is what the meaning-search screen picks from. Problem says why there is no list, in
// words for the owner: a stopped model server is an ordinary thing, not a fault in rolly.
type modelList struct {
	vector.ModelList
	Problem string `json:"problem,omitempty"`
}

func (h *handler) models(w http.ResponseWriter, r *http.Request) error {
	list, err := h.cfg.Core.MeaningModels(r.Context(), core.Owner)
	if errors.Is(err, core.ErrNotAllowed) {
		return err
	}
	out := modelList{ModelList: list}
	if err != nil {
		out.Problem = err.Error()
	}
	return send(w, out)
}

// activityPage is how many of the agents' changes the set-up screens show at a time.
const activityPage = 50

// activityList is one page of what agents changed, newest first.
type activityList struct {
	Changes []core.Activity `json:"changes"`
	More    bool            `json:"more"` // there are older ones
}

func (h *handler) activityBefore(ctx context.Context, before int64) (activityList, error) {
	list, err := h.cfg.Core.AgentActivity(ctx, before, activityPage+1)
	if err != nil {
		return activityList{}, err
	}
	out := activityList{Changes: list}
	if len(list) > activityPage {
		out.Changes, out.More = list[:activityPage], true
	}
	return out, nil
}

// activity sends an older page of what agents changed. ?before= is the last change already shown.
func (h *handler) activity(w http.ResponseWriter, r *http.Request) error {
	var before int64
	if v := r.URL.Query().Get("before"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 {
			return fmt.Errorf("%w: \"before\" is the number of a change", core.ErrInvalid)
		}
		before = n
	}
	list, err := h.activityBefore(r.Context(), before)
	if err != nil {
		return err
	}
	return send(w, list)
}

// adminBoot sends everything the admin screens draw: the metadata, how much each part is used, what
// may be done to each list, the tokens (never their secrets, which rolly does not have), and the
// newest of what agents changed.
func (h *handler) adminBoot(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	m, err := h.cfg.Core.Meta(ctx)
	if err != nil {
		return err
	}
	usage, err := h.cfg.Core.Usage(ctx)
	if err != nil {
		return err
	}
	tokens, err := h.cfg.Core.Tokens(ctx)
	if err != nil {
		return err
	}
	activity, err := h.activityBefore(ctx, 0)
	if err != nil {
		return err
	}
	door, err := h.remoteView(ctx)
	if err != nil {
		return err
	}
	rules := map[string]meta.ListRules{}
	for key := range m.Vocabs {
		rules[key] = meta.RulesFor(key)
	}
	ops := map[string][]meta.Op{}
	for _, ft := range meta.FieldTypes {
		ops[ft.Key] = meta.OpsFor(ft.Key)
	}
	for _, f := range m.Fields { // the built-in fields have kinds of their own
		if ops[f.Type] == nil {
			ops[f.Type] = meta.OpsFor(f.Type)
		}
	}
	return send(w, map[string]any{
		"meta": m, "usage": usage, "rules": rules, "field_types": meta.FieldTypes, "ops": ops,
		"settings": core.SettingInfos, "tokens": tokens, "max_conditions": meta.MaxConditions, "activity": activity, "remote": door,
		"agent_command": h.cfg.AgentCommand,
	})
}

func (h *handler) listAdd(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Label string `json:"label"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	v, err := h.cfg.Core.AddList(r.Context(), core.Owner, in.Label)
	if err != nil {
		return err
	}
	return send(w, v)
}

func (h *handler) listRename(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Label string `json:"label"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := h.cfg.Core.RenameList(r.Context(), core.Owner, r.PathValue("list"), in.Label); err != nil {
		return err
	}
	return send(w, ok{})
}

type ok struct{}

func (h *handler) listDelete(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.DeleteList(r.Context(), core.Owner, r.PathValue("list")); err != nil {
		return err
	}
	return send(w, ok{})
}

type choiceForm struct {
	Label    *string        `json:"label"`
	Short    *string        `json:"short"`
	Active   *bool          `json:"active"`
	Flags    map[string]any `json:"flags"`
	Position *int           `json:"position"` // 1 is the top
}

func (f choiceForm) input() core.OptionInput {
	return core.OptionInput{Label: f.Label, Short: f.Short, Active: f.Active, Flags: f.Flags}
}

func (h *handler) choiceAdd(w http.ResponseWriter, r *http.Request) error {
	var in choiceForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	o, err := h.cfg.Core.AddOption(r.Context(), core.Owner, r.PathValue("list"), in.input())
	if err != nil {
		return err
	}
	return send(w, o)
}

func (h *handler) choiceUpdate(w http.ResponseWriter, r *http.Request) error {
	var in choiceForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	ctx, list, key := r.Context(), r.PathValue("list"), r.PathValue("key")
	if in.Position != nil {
		if err := h.cfg.Core.MoveOption(ctx, core.Owner, list, key, *in.Position); err != nil {
			return err
		}
	}
	o, err := h.cfg.Core.UpdateOption(ctx, core.Owner, list, key, in.input())
	if err != nil {
		return err
	}
	return send(w, o)
}

func (h *handler) choiceDelete(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.DeleteOption(r.Context(), core.Owner, r.PathValue("list"), r.PathValue("key")); err != nil {
		return err
	}
	return send(w, ok{})
}

type fieldForm struct {
	Label       *string `json:"label"`
	Type        string  `json:"type"`
	Layer       string  `json:"layer"`
	List        string  `json:"list"`
	AgentAccess *string `json:"agent_access"`
	Searchable  *bool   `json:"searchable"`
	Active      *bool   `json:"active"`
	OnCard      *bool   `json:"on_card"`
	Exported    *bool   `json:"exported"`
	Position    *int    `json:"position"`
}

func (f fieldForm) input() core.FieldInput {
	return core.FieldInput{Label: f.Label, Type: f.Type, Layer: f.Layer, List: f.List, AgentAccess: f.AgentAccess,
		Searchable: f.Searchable, Active: f.Active, OnCard: f.OnCard, Exported: f.Exported}
}

func (h *handler) fieldAdd(w http.ResponseWriter, r *http.Request) error {
	var in fieldForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	f, err := h.cfg.Core.AddField(r.Context(), core.Owner, in.input())
	if err != nil {
		return err
	}
	return send(w, f)
}

func (h *handler) fieldUpdate(w http.ResponseWriter, r *http.Request) error {
	var in fieldForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	if in.Type != "" || in.Layer != "" || in.List != "" {
		return fmt.Errorf("%w: what kind of field it is cannot change once people may hold values in it. Add a new field instead", core.ErrInvalid)
	}
	ctx, key := r.Context(), r.PathValue("key")
	if in.Position != nil {
		if err := h.cfg.Core.MoveField(ctx, core.Owner, key, *in.Position); err != nil {
			return err
		}
	}
	f, err := h.cfg.Core.UpdateField(ctx, core.Owner, key, in.input())
	if err != nil {
		return err
	}
	return send(w, f)
}

func (h *handler) fieldDelete(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.DeleteField(r.Context(), core.Owner, r.PathValue("key")); err != nil {
		return err
	}
	return send(w, ok{})
}

type viewForm struct {
	Label    *string         `json:"label"`
	Filter   json.RawMessage `json:"filter"`
	Active   *bool           `json:"active"`
	Position *int            `json:"position"`
}

func (h *handler) viewAdd(w http.ResponseWriter, r *http.Request) error {
	var in viewForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	v, err := h.cfg.Core.AddView(r.Context(), core.Owner, core.ViewInput{Label: in.Label, Filter: in.Filter, Active: in.Active})
	if err != nil {
		return err
	}
	return send(w, v)
}

func (h *handler) viewUpdate(w http.ResponseWriter, r *http.Request) error {
	var in viewForm
	if err := read(w, r, &in); err != nil {
		return err
	}
	ctx, key := r.Context(), r.PathValue("key")
	if in.Position != nil {
		if err := h.cfg.Core.MoveView(ctx, core.Owner, key, *in.Position); err != nil {
			return err
		}
	}
	v, err := h.cfg.Core.UpdateView(ctx, core.Owner, key, core.ViewInput{Label: in.Label, Filter: in.Filter, Active: in.Active})
	if err != nil {
		return err
	}
	return send(w, v)
}

func (h *handler) viewDelete(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.DeleteView(r.Context(), core.Owner, r.PathValue("key")); err != nil {
		return err
	}
	return send(w, ok{})
}

func (h *handler) settingsSave(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Values map[string]string `json:"values"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	if err := h.cfg.Core.SetSettings(r.Context(), core.Owner, in.Values); err != nil {
		return err
	}
	return send(w, ok{})
}

func (h *handler) setupDownload(w http.ResponseWriter, r *http.Request) error {
	data, name, err := h.cfg.Core.ExportSetup(r.Context())
	if err != nil {
		return err
	}
	head := w.Header()
	head.Set("Content-Type", "application/json; charset=utf-8")
	head.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, err = w.Write(data)
	return err
}

// setupUpload reads a set-up file. Like every import, it saves a backup first: a set-up file can
// rename and re-flag many things at once, and the journal cannot take that back.
func (h *handler) setupUpload(w http.ResponseWriter, r *http.Request) error {
	data, err := body(w, r, maxSetup)
	if err != nil {
		return err
	}
	ctx := r.Context()
	if _, err := core.ParseSetup(data); err != nil { // checked before a backup is made for it
		return err
	}
	saved, err := backup.Create(ctx, h.cfg.DB, h.cfg.Folders.Photos, h.cfg.Folders.Backups, h.cfg.Now())
	if err != nil {
		return fmt.Errorf("a backup could not be saved, so the set-up file was not read: %w", err)
	}
	sum, err := h.cfg.Core.ImportSetup(ctx, core.Owner, data)
	if err != nil {
		return err
	}
	return send(w, map[string]any{"summary": sum, "backup": saved.Path})
}

func (h *handler) tokenAdd(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
	}
	if err := read(w, r, &in); err != nil {
		return err
	}
	token, secret, err := h.cfg.Core.CreateToken(r.Context(), core.Owner, in.Name, in.Scope)
	if err != nil {
		return err
	}
	// The one time the secret leaves rolly. The guard has already marked every answer "no-store".
	return send(w, map[string]any{"token": token, "secret": secret})
}

func (h *handler) tokenRevoke(w http.ResponseWriter, r *http.Request) error {
	if err := h.cfg.Core.RevokeToken(r.Context(), core.Owner, r.PathValue("id")); err != nil {
		return err
	}
	return send(w, ok{})
}
