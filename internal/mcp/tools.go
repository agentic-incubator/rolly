package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
	"github.com/agentic-incubator/rolly/internal/meta"
)

// The tools. Each one is a thin wrapper: it reads its arguments, asks the core, and hands back what
// the core answered. What a caller may see and change is decided in the core (internal/core/agent.go),
// never here.
//
// Not offered at all, on purpose (ADR-003): merge, hide, import, export, photos, and anything in the
// set-up screens. Do not add a tool for any of them.

// tool is one tool an agent can call.
type tool struct {
	name, title, description string
	write                    bool // changes something; not shown to a token that may only read
	overwrites               bool // replaces or removes something that was there (it can still be undone)
	idempotent               bool // doing it twice is the same as doing it once
	schema                   func(sc *core.AgentSchema) map[string]any
	run                      func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error)
}

func toolNamed(name string) (tool, bool) {
	for _, t := range tools {
		if t.name == name {
			return t, true
		}
	}
	return tool{}, false
}

// ---- pieces of input schemas ----

type props = map[string]any

func object_(properties props, required ...string) map[string]any {
	out := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func text(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func yesNo(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

// oneOf is text that must be one of the values. With no values to offer it is plain text: an empty
// enum would accept nothing at all.
func oneOf(desc string, values []string) map[string]any {
	if len(values) == 0 {
		return text(desc)
	}
	return map[string]any{"type": "string", "enum": values, "description": desc}
}

// choices describes a list's choices: "key (Label), key (Label)".
func choices(sc *core.AgentSchema, list string) (keys []string, words string) {
	var parts []string
	for _, c := range sc.Lists[list] {
		keys = append(keys, c.Key)
		parts = append(parts, c.Key+" ("+c.Label+")")
	}
	return keys, strings.Join(parts, ", ")
}

func paging(p props, what string) props {
	p["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": core.AgentMaxPageSize,
		"description": fmt.Sprintf("How many %s to return. %d unless you say otherwise; at most %d.", what, core.AgentPageSize, core.AgentMaxPageSize)}
	p["offset"] = map[string]any{"type": "integer", "minimum": 0, "description": "Where to start. Use the next_offset from the answer before to read on."}
	return p
}

const idHelp = "The person's id, exactly as search_contacts gave it."

func contactID() map[string]any { return text(idHelp) }

func noInput(*core.AgentSchema) map[string]any { return object_(props{}) }

// fieldSchema is the JSON Schema of one field's value.
func fieldSchema(sc *core.AgentSchema, f core.AgentField) map[string]any {
	keys, words := choices(sc, f.List)
	strs := map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "maxItems": maxListItems}
	switch f.Type {
	case meta.TypeChoice:
		return map[string]any{"type": "string", "enum": append([]string{""}, keys...), "description": f.Label + ". One of: " + words + `. "" clears it.`}
	case meta.TypeMultiChoice:
		return map[string]any{"type": "array", "items": oneOf("", keys), "maxItems": maxListItems,
			"description": f.Label + ". The whole list, replacing what is there. Any of: " + words + "."}
	case meta.TypeEmails, meta.TypeLinks, meta.TypeList:
		strs["description"] = f.Label + ". The whole list, replacing what is there."
		return strs
	case meta.TypeBool:
		return yesNo(f.Label + ".")
	case meta.TypeNumber:
		return map[string]any{"type": "number", "description": f.Label + "."}
	case meta.TypeDate:
		return text(f.Label + `. A date written as YYYY-MM-DD. "" clears it.`)
	}
	return text(f.Label + `. "" clears it.`)
}

// The owner's marks that have tools of their own.
var relationshipFields = []string{meta.FieldCloseness, meta.FieldStatus, meta.FieldChannels}

func has(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// detailFields are the fields update_contact and add_contact may set: every field the token may
// write, apart from the notes (add_note adds to them) and the marks set_relationship sets.
func detailFields(sc *core.AgentSchema, skipName bool) []core.AgentField {
	var out []core.AgentField
	for _, f := range sc.Fields {
		if !f.MayWrite || f.Key == meta.FieldNote || has(relationshipFields, f.Key) || (skipName && f.Key == meta.FieldName) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func fieldsSchema(sc *core.AgentSchema, skipName bool, desc string) map[string]any {
	p := props{}
	for _, f := range detailFields(sc, skipName) {
		p[f.Key] = fieldSchema(sc, f)
	}
	out := object_(p)
	out["description"] = desc
	return out
}

// ---- reading field values ----

// choiceKey accepts a choice by its key or, failing that, by its label, and returns the key. A model
// that says "Warm" for "warm" has said the right thing.
func choiceKey(sc *core.AgentSchema, list, given string) string {
	for _, c := range sc.Lists[list] {
		if c.Key == given {
			return given
		}
	}
	for _, c := range sc.Lists[list] {
		if strings.EqualFold(c.Label, strings.TrimSpace(given)) {
			return c.Key
		}
	}
	return given // the core says what is wrong with it
}

// fieldValue checks one value's size and turns choice labels into keys. The core checks the rest.
func fieldValue(sc *core.AgentSchema, f core.AgentField, v any) (any, error) {
	tooLong := func(s string, limit int) bool { return len([]rune(s)) > limit }
	switch t := v.(type) {
	case string:
		limit := maxFieldText
		if f.Type == meta.TypeLongText {
			limit = core.AgentTextMax
		}
		if tooLong(t, limit) {
			return nil, invalid("%q may be at most %d characters", f.Key, limit)
		}
		if f.Type == meta.TypeChoice {
			return choiceKey(sc, f.List, t), nil
		}
	case []any:
		if len(t) > maxListItems {
			return nil, invalid("%q may hold at most %d items", f.Key, maxListItems)
		}
		out := make([]any, len(t))
		for i, item := range t {
			s, ok := item.(string)
			if !ok || tooLong(s, maxItemText) {
				return nil, invalid("%q takes a list of texts, each at most %d characters", f.Key, maxItemText)
			}
			if f.Type == meta.TypeMultiChoice {
				s = choiceKey(sc, f.List, s)
			}
			out[i] = s
		}
		return out, nil
	}
	return v, nil
}

// readFields checks an object of field values against the fields this tool may set.
func readFields(sc *core.AgentSchema, allowed []core.AgentField, given map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for key, v := range given {
		var field *core.AgentField
		for i := range allowed {
			if allowed[i].Key == key {
				field = &allowed[i]
			}
		}
		if field == nil {
			switch {
			case key == meta.FieldNote:
				return nil, invalid("the notes are added to with add_note, not set here")
			case has(relationshipFields, key):
				return nil, invalid("%q is set with set_relationship", key)
			}
			var names []string
			for _, f := range allowed {
				names = append(names, f.Key)
			}
			return nil, invalid("%q is not a field you can set here. You can set: %s", logName(key), strings.Join(names, ", "))
		}
		value, err := fieldValue(sc, *field, v)
		if err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, nil
}

// ---- answers ----

// done is what a tool that changes something answers with.
func done(what string, changes []int64, more map[string]any) map[string]any {
	out := map[string]any{"ok": true}
	for k, v := range more {
		out[k] = v
	}
	var ids []int64
	for _, id := range changes {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		out["changed"] = false
		out["note"] = "Nothing changed: it was already so."
		return out
	}
	out["changed"] = true
	out["change_ids"] = ids
	out["note"] = what + " To take it back, call undo_change with each change id, newest first."
	return out
}

func query(a *args) core.AgentQuery {
	q := core.AgentQuery{Search: a.opt("query", maxQuery), IncludeStaff: a.on("include_staff"), Sort: a.opt("sort", 40),
		Reverse: a.on("reverse"), Limit: a.whole("limit"), Offset: a.whole("offset")}
	return q
}

func listProps(sc *core.AgentSchema, p props) props {
	p["query"] = text("Words to look for in names, emails, companies, roles, locations and chat handles. Every word must be found. Leave out to list everyone.")
	p["sort"] = oneOf("The order. By last name unless you say otherwise. 'recent' is by last interaction, newest first; 'closeness' is closest first.", sc.Sorts)
	p["reverse"] = yesNo("Turn the order round.")
	p["include_staff"] = yesNo("Include people marked as staff of a course or community. They are left out unless you ask.")
	return paging(p, "people")
}

var tools = []tool{
	{
		name: "describe_schema", title: "Describe the rolodex",
		description: "Say what exists in this rolodex right now: the fields a person has, the choices in each list (closeness levels, outreach statuses, channels, kinds of interaction, sources), the saved views, the sort orders, today's date, and whether this token may make changes. The owner can change all of these, so call this before you use a choice or a view by name.",
		schema:      noInput,
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentSchema(ctx, actor)
		},
	},
	{
		name: "search_contacts", title: "Find people",
		description: "Find people by words and filters. Returns a short page of people, each with an id, name, emails, company, role, location, sources, closeness, outreach status and last interaction. Use get_contact with an id for everything about one person. Hidden people are never returned.",
		schema: func(sc *core.AgentSchema) map[string]any {
			_, sources := choices(sc, meta.VocabSource)
			return object_(listProps(sc, props{
				"source":    text("Only people from this source (a course, community or import). Give its key or label. The sources are: " + sources + "."),
				"has_email": yesNo("true for only people with an email address, false for only people without one."),
			}))
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			q := query(a)
			if src := a.opt("source", maxQuery); src != "" {
				q.Sources = []string{src}
			}
			q.HasEmail = a.flag("has_email")
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentSearch(ctx, actor, q)
		},
	},
	{
		name: "get_contact", title: "Show one person",
		description: fmt.Sprintf("Show everything this token may read about one person: every field, the sources they belong to, and their %d newest history entries. Use list_interactions for older history.", core.AgentHistory),
		schema:      func(*core.AgentSchema) map[string]any { return object_(props{"contact_id": contactID()}, "contact_id") },
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id := a.need("contact_id", maxQuery)
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentContact(ctx, actor, id)
		},
	},
	{
		name: "list_views", title: "List the saved views",
		description: "List the owner's saved views, such as \"ready to invite\" or \"warm or closer\". Run one with run_view.",
		schema:      noInput,
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			if err := a.done(); err != nil {
				return nil, err
			}
			sc, err := svc.AgentSchema(ctx, actor)
			if err != nil {
				return nil, err
			}
			return map[string]any{"views": sc.Views}, nil
		},
	},
	{
		name: "run_view", title: "Run a saved view",
		description: "List the people a saved view selects, a short page at a time. Words in query narrow it further.",
		schema: func(sc *core.AgentSchema) map[string]any {
			var keys, words []string
			for _, v := range sc.Views {
				keys = append(keys, v.Key)
				words = append(words, v.Key+" ("+v.Label+")")
			}
			return object_(listProps(sc, props{"view": oneOf("The view's key. The views are: "+strings.Join(words, ", ")+".", keys)}), "view")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			q := query(a)
			q.View = a.need("view", maxQuery)
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentSearch(ctx, actor, q)
		},
	},
	{
		name: "list_interactions", title: "List history entries",
		description: "List history entries, newest first: one person's, or everyone's when contact_id is left out. Each entry has an id, a date, a kind and what happened.",
		schema: func(sc *core.AgentSchema) map[string]any {
			_, kinds := choices(sc, meta.VocabType)
			return object_(paging(props{
				"contact_id": text(idHelp + " Leave out for everyone."),
				"since":      text("Only entries on or after this date, written as YYYY-MM-DD."),
				"until":      text("Only entries on or before this date, written as YYYY-MM-DD."),
				"type":       text("Only this kind of interaction. Give its key or label. The kinds are: " + kinds + "."),
			}, "entries"))
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			q := core.AgentHistoryQuery{ContactID: a.opt("contact_id", maxQuery), Since: a.opt("since", 20), Until: a.opt("until", 20),
				Type: a.opt("type", maxQuery), Limit: a.whole("limit"), Offset: a.whole("offset")}
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentInteractions(ctx, actor, q)
		},
	},
	{
		name: "find_duplicates", title: "Find possible duplicates",
		description: "List records that may be the same person, in groups: the same first and last name, the same email, or the same LinkedIn profile. You can only look. Merging is for the owner, in the rolodex itself, so tell them what you found.",
		schema: func(*core.AgentSchema) map[string]any {
			return object_(props{
				"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": core.AgentPageSize, "description": fmt.Sprintf("How many groups to return. %d unless you say otherwise.", core.AgentGroupPage)},
				"offset": map[string]any{"type": "integer", "minimum": 0, "description": "Where to start. Use the next_offset from the answer before to read on."},
			})
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			limit, offset := a.whole("limit"), a.whole("offset")
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.AgentDuplicates(ctx, actor, offset, limit)
		},
	},
	{
		name: "insights", title: "Read a pattern report",
		description: "Read one report on what the owner's history and marks say when you look at everyone at once: who is going cold, who is out of their usual rhythm, where the owner talks to people, who helped whom, and what people have in common. Each answer is a table, with a sentence on how it was worked out. The reports are counted from dates and kinds of interaction only, on the owner's computer. You can only read them.",
		schema: func(*core.AgentSchema) map[string]any {
			keys, words := []string{}, []string{}
			for _, r := range core.Reports() {
				keys = append(keys, r.Key)
				words = append(words, r.Key+" ("+r.Title+")")
			}
			return object_(props{
				"report": oneOf("Which report. One of: "+strings.Join(words, ", ")+".", keys),
				"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": core.AgentMaxPageSize, "description": fmt.Sprintf("How many rows to return. %d unless you say otherwise.", core.AgentPageSize)},
				"offset": map[string]any{"type": "integer", "minimum": 0, "description": "Where to start. Use the next_offset from the answer before to read on."},
			}, "report")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			key, limit, offset := a.need("report", maxQuery), a.whole("limit"), a.whole("offset")
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.Report(ctx, actor, key, offset, limit)
		},
	},
	{
		name: "similar_contacts", title: "Find people by meaning",
		description: "Find people by what is known about them, not by exact words: \"people who do bookkeeping for property firms\", or people most like one person. Give some words, or a contact id, not both. It works only when the owner has set up a model on their own computer and made the index. If it is not set up it says so. It does not fall back to a keyword search, so do not treat a refusal as \"nobody matches\": use search_contacts for exact words.",
		schema: func(*core.AgentSchema) map[string]any {
			return object_(props{
				"text":       text("What to look for, in plain words. Leave out when giving a contact_id."),
				"contact_id": text("Find people most like this person. " + idHelp + " Leave out when giving text."),
				"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": core.MeaningMaxPeople, "description": fmt.Sprintf("How many people to return. %d unless you say otherwise.", core.MeaningPageSize)},
			})
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			q := core.SimilarQuery{Text: a.opt("text", maxQuery*3), ContactID: a.opt("contact_id", maxQuery), Limit: a.whole("limit")}
			if err := a.done(); err != nil {
				return nil, err
			}
			return svc.Similar(ctx, actor, q)
		},
	},
	{
		name: "log_interaction", title: "Log an interaction", write: true,
		description: "Add an entry to a person's relationship history: a call, a meeting, a message. Use it when the owner tells you something happened. The channel that kind of interaction implies is switched on for the person too.",
		schema: func(sc *core.AgentSchema) map[string]any {
			keys, kinds := choices(sc, meta.VocabType)
			return object_(props{
				"contact_id": contactID(),
				"text":       text("What happened, in a sentence or two."),
				"date":       text("The day it happened, written as YYYY-MM-DD. Today (" + sc.Today + ") unless you say otherwise."),
				"type":       oneOf("The kind of interaction. One of: "+kinds+". The list's first kind unless you say otherwise.", keys),
			}, "contact_id", "text")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id := a.need("contact_id", maxQuery)
			in := core.EntryInput{Text: a.need("text", core.AgentTextMax), Date: a.opt("date", 20), Type: a.opt("type", maxQuery)}
			if err := a.done(); err != nil {
				return nil, err
			}
			sc, err := svc.AgentSchema(ctx, actor)
			if err != nil {
				return nil, err
			}
			in.Type = choiceKey(sc, meta.VocabType, in.Type)
			it, change, err := svc.LogInteraction(ctx, actor, id, in)
			if err != nil {
				return nil, err
			}
			return done("Logged.", []int64{change}, map[string]any{"interaction": core.AgentEntry{ID: it.ID, ContactID: it.ContactID, Date: it.Date, Type: it.Type, Text: it.Text}}), nil
		},
	},
	{
		name: "update_interaction", title: "Correct a history entry", write: true, overwrites: true, idempotent: true,
		description: "Correct a history entry: its text, its date or its kind. Give only what should change. The id of an entry comes from get_contact or list_interactions.",
		schema: func(sc *core.AgentSchema) map[string]any {
			keys, kinds := choices(sc, meta.VocabType)
			return object_(props{
				"contact_id":     contactID(),
				"interaction_id": text("The entry's id, exactly as get_contact or list_interactions gave it."),
				"text":           text("What happened, corrected."),
				"date":           text("The day it happened, written as YYYY-MM-DD."),
				"type":           oneOf("The kind of interaction. One of: "+kinds+".", keys),
			}, "contact_id", "interaction_id")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id, entry := a.need("contact_id", maxQuery), a.need("interaction_id", maxQuery)
			patch := core.EntryPatch{Text: a.ptr("text", core.AgentTextMax), Date: a.ptr("date", 20), Type: a.ptr("type", maxQuery)}
			if err := a.done(); err != nil {
				return nil, err
			}
			if patch.Type != nil {
				sc, err := svc.AgentSchema(ctx, actor)
				if err != nil {
					return nil, err
				}
				key := choiceKey(sc, meta.VocabType, *patch.Type)
				patch.Type = &key
			}
			change, err := svc.PatchInteraction(ctx, actor, id, entry, patch)
			if err != nil {
				return nil, err
			}
			return done("Corrected.", []int64{change}, nil), nil
		},
	},
	{
		name: "remove_interaction", title: "Remove a history entry", write: true, overwrites: true, idempotent: true,
		description: "Take a history entry out of a person's history, for example one logged by mistake. It can be brought back with undo_change.",
		schema: func(*core.AgentSchema) map[string]any {
			return object_(props{"contact_id": contactID(), "interaction_id": text("The entry's id, exactly as get_contact or list_interactions gave it.")}, "contact_id", "interaction_id")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id, entry := a.need("contact_id", maxQuery), a.need("interaction_id", maxQuery)
			if err := a.done(); err != nil {
				return nil, err
			}
			change, err := svc.RemoveInteraction(ctx, actor, id, entry)
			if err != nil {
				return nil, err
			}
			return done("Removed.", []int64{change}, nil), nil
		},
	},
	{
		name: "set_relationship", title: "Set closeness, status and channels", write: true, overwrites: true, idempotent: true,
		description: "Set how close the owner is to a person, the outreach status, or the channels they have talked on. Give only what should change. These are the owner's own judgements, so set them only when the owner says so.",
		schema: func(sc *core.AgentSchema) map[string]any {
			p := props{"contact_id": contactID()}
			for _, f := range sc.Fields {
				if f.MayWrite && has(relationshipFields, f.Key) {
					p[f.Key] = fieldSchema(sc, f)
				}
			}
			return object_(p, "contact_id")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id := a.need("contact_id", maxQuery)
			given := map[string]any{}
			for _, key := range relationshipFields {
				if v, ok := a.value(key); ok {
					given[key] = v
				}
			}
			if err := a.done(); err != nil {
				return nil, err
			}
			if len(given) == 0 {
				return nil, invalid("say what to set: closeness, status or channels")
			}
			sc, err := svc.AgentSchema(ctx, actor)
			if err != nil {
				return nil, err
			}
			// A mark this token may not read is not in the schema. It goes to the core as it is, and
			// the core refuses it in its own words.
			fields := given
			for _, f := range sc.Fields {
				if v, ok := given[f.Key]; ok {
					if fields[f.Key], err = fieldValue(sc, f, v); err != nil {
						return nil, err
					}
				}
			}
			changes, err := svc.SetFields(ctx, actor, id, fields)
			if err != nil {
				return nil, err
			}
			return done("Set.", changes, nil), nil
		},
	},
	{
		name: "add_note", title: "Add to the notes", write: true,
		description: "Add a line to the owner's notes about a person. It is added after what is already there; the notes are never replaced.",
		schema: func(*core.AgentSchema) map[string]any {
			return object_(props{"contact_id": contactID(), "text": text("What to add to the notes.")}, "contact_id", "text")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id, note := a.need("contact_id", maxQuery), a.need("text", core.AgentTextMax)
			if err := a.done(); err != nil {
				return nil, err
			}
			change, err := svc.AppendNote(ctx, actor, id, note)
			if err != nil {
				return nil, err
			}
			return done("Added to the notes.", []int64{change}, nil), nil
		},
	},
	{
		name: "add_contact", title: "Add a person", write: true,
		description: "Add a new person to the rolodex. Search first, with search_contacts, to make sure they are not there already. Answers with the new person's id.",
		schema: func(sc *core.AgentSchema) map[string]any {
			return object_(props{
				"name":   text("The person's full name."),
				"fields": fieldsSchema(sc, true, "What else is known about them. Leave out what you do not know."),
			}, "name")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			name, given := a.need("name", maxFieldText), a.fields("fields")
			if err := a.done(); err != nil {
				return nil, err
			}
			sc, err := svc.AgentSchema(ctx, actor)
			if err != nil {
				return nil, err
			}
			fields, err := readFields(sc, detailFields(sc, true), given)
			if err != nil {
				return nil, err
			}
			id, changes, err := svc.AddContactWith(ctx, actor, name, fields)
			if err != nil {
				return nil, err
			}
			return done("Added.", changes, map[string]any{"contact_id": id}), nil
		},
	},
	{
		name: "update_contact", title: "Correct a person's details", write: true, overwrites: true, idempotent: true,
		description: "Correct what is known about a person: name, emails, company, role and so on. Give only the fields that should change. A list field (emails, links) is replaced whole, so read the person first and send the full list. What an import brought in is kept underneath, and the owner can restore it.",
		schema: func(sc *core.AgentSchema) map[string]any {
			return object_(props{
				"contact_id": contactID(),
				"fields":     fieldsSchema(sc, false, "The fields to change, and their new values."),
			}, "contact_id", "fields")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id, given := a.need("contact_id", maxQuery), a.fields("fields")
			if err := a.done(); err != nil {
				return nil, err
			}
			if len(given) == 0 {
				return nil, invalid("say which fields to change, in \"fields\"")
			}
			sc, err := svc.AgentSchema(ctx, actor)
			if err != nil {
				return nil, err
			}
			fields, err := readFields(sc, detailFields(sc, false), given)
			if err != nil {
				return nil, err
			}
			changes, err := svc.SetFields(ctx, actor, id, fields)
			if err != nil {
				return nil, err
			}
			return done("Corrected.", changes, nil), nil
		},
	},
	{
		name: "undo_change", title: "Take back a change", write: true, overwrites: true,
		description: "Take back one change this token made, by the change id the change answered with. It is refused if the value has been changed again since, so that later work is never wiped out. A change made by the owner or by another token cannot be undone from here.",
		schema: func(*core.AgentSchema) map[string]any {
			return object_(props{"change_id": map[string]any{"type": "integer", "minimum": 1, "description": "The change id, as the tool that made the change gave it."}}, "change_id")
		},
		run: func(ctx context.Context, svc *core.Service, actor core.Actor, a *args) (any, error) {
			id := a.whole("change_id")
			if err := a.done(); err != nil {
				return nil, err
			}
			if id == 0 {
				return nil, invalid("\"change_id\" is needed")
			}
			undo, err := svc.Undo(ctx, actor, int64(id))
			if err != nil {
				return nil, err
			}
			return map[string]any{"ok": true, "changed": true, "note": "Taken back.", "change_ids": []int64{undo}}, nil
		},
	},
}
