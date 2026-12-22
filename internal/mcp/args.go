package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
)

// Limits on what an agent may hand in. They keep junk and runaway text out of the rolodex.
const (
	maxQuery     = 200  // characters of search words
	maxFieldText = 2000 // characters of one text field
	maxListItems = 50   // items in one list field
	maxItemText  = 500  // characters of one item in a list
)

// args reads a tool's arguments. The first problem is kept and reported by done, together with any
// argument the tool does not take: a model that misspells a name should be told, not ignored.
type args struct {
	raw  map[string]json.RawMessage
	used map[string]bool
	err  error
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{core.ErrInvalid}, a...)...)
}

func (a *args) fail(format string, v ...any) {
	if a.err == nil {
		a.err = invalid(format, v...)
	}
}

// get returns one argument's JSON. Missing and null are the same: not given.
func (a *args) get(name string) (json.RawMessage, bool) {
	a.used[name] = true
	raw := bytes.TrimSpace(a.raw[name])
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false
	}
	return raw, true
}

// text reads a piece of text, at most limit characters long.
func (a *args) text(name string, limit int) (string, bool) {
	raw, ok := a.get(name)
	if !ok {
		return "", false
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		a.fail("%q must be text", name)
		return "", false
	}
	if len([]rune(s)) > limit {
		a.fail("%q may be at most %d characters", name, limit)
		return "", false
	}
	return s, true
}

// need is text that must be given and must not be blank.
func (a *args) need(name string, limit int) string {
	s, ok := a.text(name, limit)
	if a.err == nil && (!ok || strings.TrimSpace(s) == "") {
		a.fail("%q is needed", name)
	}
	return s
}

// opt is text that may be left out.
func (a *args) opt(name string, limit int) string {
	s, _ := a.text(name, limit)
	return s
}

// ptr is text that may be left out, where leaving it out and giving "" mean different things.
func (a *args) ptr(name string, limit int) *string {
	if s, ok := a.text(name, limit); ok {
		return &s
	}
	return nil
}

// whole reads a whole number that is not negative.
func (a *args) whole(name string) int {
	raw, ok := a.get(name)
	if !ok {
		return 0
	}
	var n float64
	if json.Unmarshal(raw, &n) != nil || n < 0 || n != float64(int64(n)) || n > 1e9 {
		a.fail("%q must be a whole number, 0 or more", name)
		return 0
	}
	return int(n)
}

func (a *args) flag(name string) *bool {
	raw, ok := a.get(name)
	if !ok {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) != nil {
		a.fail("%q must be true or false", name)
		return nil
	}
	return &b
}

func (a *args) on(name string) bool {
	b := a.flag(name)
	return b != nil && *b
}

// value reads any JSON value, with null meaning "clear this". given is false when it was left out.
func (a *args) value(name string) (v any, given bool) {
	a.used[name] = true
	raw := bytes.TrimSpace(a.raw[name])
	if len(raw) == 0 {
		return nil, false
	}
	if json.Unmarshal(raw, &v) != nil {
		a.fail("%q could not be read", name)
		return nil, false
	}
	return v, true
}

// fields reads an object of field values.
func (a *args) fields(name string) map[string]any {
	raw, ok := a.get(name)
	if !ok {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(raw, &out) != nil {
		a.fail("%q must be an object of field names and values", name)
		return nil
	}
	return out
}

// done reports the first problem, or an argument the tool does not take.
func (a *args) done() error {
	if a.err != nil {
		return a.err
	}
	var extra, known []string
	for name := range a.raw {
		if !a.used[name] {
			extra = append(extra, name)
		}
	}
	if len(extra) == 0 {
		return nil
	}
	for name := range a.used {
		known = append(known, name)
	}
	sort.Strings(extra)
	sort.Strings(known)
	return invalid("this tool does not take %s. It takes: %s", quoted(extra), strings.Join(known, ", "))
}

func quoted(names []string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = `"` + logName(n) + `"`
	}
	return strings.Join(out, ", ")
}

// refusal turns an error from the core into words for the model. known is false for an error that
// is rolly's own fault, whose text is not handed out.
func refusal(err error) (msg string, known bool) {
	for _, kind := range []error{core.ErrInvalid, core.ErrNotFound, core.ErrNotAllowed, core.ErrConflict, core.ErrUnavailable} {
		if errors.Is(err, kind) {
			return sentence(strings.ReplaceAll(err.Error(), kind.Error()+": ", "")), true
		}
	}
	return "", false
}

// plain is refusal for a place where there is always something to say.
func plain(err error) string {
	if msg, ok := refusal(err); ok {
		return msg
	}
	return "rolly could not work out who is asking."
}

// sentence starts a message with a capital letter and ends it with a full stop.
func sentence(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return msg
	}
	msg = strings.ToUpper(msg[:1]) + msg[1:]
	if !strings.HasSuffix(msg, ".") && !strings.HasSuffix(msg, "?") && !strings.HasSuffix(msg, "!") {
		msg += "."
	}
	return msg
}
