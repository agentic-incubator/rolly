// Package mcp is rolly's door for AI agents: a Model Context Protocol server that offers a short set
// of tools for looking people up and keeping the relationship history (ADR-002, ADR-003).
//
// There are two ways in, and both end at the same code: `rolly mcp` speaks over standard input and
// output for agents that start rolly themselves (stdio.go), and `rolly serve` answers at /mcp on this
// computer's own address (http.go). Either way the caller needs a token made in the set-up screens.
//
// The server is written on the standard library (no SDK) and speaks both styles of the protocol:
//
//   - Modern, revision 2026-07-28: no handshake. Every request names its protocol version in
//     params._meta and is answered on its own; server/discover says what the server offers.
//   - Legacy, revisions 2025-11-25 back to 2024-11-05: an initialize handshake first, then ping,
//     tools/list and tools/call.
//
// The style is chosen per request: one that carries the modern _meta fields is served the modern
// way, and initialize selects a legacy revision.
//
// The protocol code is adapted from sully's internal/mcp (MIT), which does the same for a read-only
// mail index over stdio. What is new here is the HTTP side, tokens, tools that change things, and a
// tool list that is worked out on every request because the owner can change the fields and lists.
//
// What keeps it safe: every request that touches data asks who is calling, and the core decides what
// that caller may see and change. Nothing here reads or writes the database on its own. Everything a
// tool returns leaves wrapped as untrusted data. Logs go to Server.Log (stderr): the method, the tool
// and the token's name, never arguments or results.
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
)

// Protocol revisions this server speaks.
const (
	ModernVersion = "2026-07-28" // the stateless revision
	LatestLegacy  = "2025-11-25" // the newest revision with an initialize handshake
	// assumedLegacy is what an HTTP request with no MCP-Protocol-Version header is taken to speak. The
	// 2025-11-25 transport page says: "the server SHOULD assume protocol version 2025-03-26".
	assumedLegacy = "2025-03-26"
)

// legacyVersions are the handshake revisions, newest first.
var legacyVersions = []string{LatestLegacy, "2025-06-18", "2025-03-26", "2024-11-05"}

// SupportedVersions lists every revision the server speaks, newest first.
func SupportedVersions() []string { return append([]string{ModernVersion}, legacyVersions...) }

func isLegacy(version string) bool {
	for _, v := range legacyVersions {
		if v == version {
			return true
		}
	}
	return false
}

// MaxMessageBytes is the longest message the server reads.
const MaxMessageBytes = 1 << 20

// JSON-RPC and MCP error codes. -32000 to -32019 are left to implementations; -32020 to -32099 belong
// to the MCP specification (2026-07-28 changelog).
const (
	codeParse              = -32700
	codeInvalidRequest     = -32600
	codeMethodNotFound     = -32601
	codeInvalidParams      = -32602
	codeInternal           = -32603
	codeNotAuthorised      = -32001 // rolly's own: the token is missing, unknown or revoked
	codeHeaderMismatch     = -32020
	codeUnsupportedVersion = -32022
)

// The per-request _meta keys of the modern revision.
const (
	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaServerInfo   = "io.modelcontextprotocol/serverInfo"
)

// Who says which agent is asking. It is called on every request that touches data, so a token that is
// revoked in the middle of a session stops working at once.
type Who func(ctx context.Context) (core.Actor, error)

// Server is what both doors serve.
type Server struct {
	Name, Version string        // reported to the client; "rolly" and "dev" when empty
	Core          *core.Service // every read and change goes through it
	Log           io.Writer     // where log lines go; nil = nowhere

	fence Fence
}

// New returns a server on one rulebook.
func New(svc *core.Service, version string, log io.Writer) *Server {
	if version == "" {
		version = "dev"
	}
	return &Server{Name: "rolly", Version: version, Core: svc, Log: log, fence: NewFence()}
}

func (s *Server) logf(format string, args ...any) {
	if s.Log != nil {
		fmt.Fprintf(s.Log, "rolly mcp: "+format+"\n", args...)
	}
}

// response is one JSON-RPC reply.
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

var nullID = json.RawMessage("null")

func success(id json.RawMessage, result any) *response {
	return &response{JSONRPC: "2.0", ID: id, Result: result}
}

func failure(id json.RawMessage, code int, message string, data any) *response {
	if id == nil {
		id = nullID
	}
	return &response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: message, Data: data}}
}

// state is what is remembered between requests. Over stdio that is the legacy revision an initialize
// request chose. Over HTTP nothing is remembered: every request stands alone.
type state struct {
	legacy string
}

// headers are the HTTP headers the protocol asks a server to check against the body. Over stdio
// there are none.
type headers struct {
	version            string // MCP-Protocol-Version
	method, name       string // Mcp-Method, Mcp-Name
	hasMethod, hasName bool
}

// handle answers one message. It returns a nil response when no reply is due: a notification, a
// reply from the client, or an empty line. status is the HTTP status that goes with the answer.
func (s *Server) handle(ctx context.Context, st *state, who Who, body []byte, h *headers) (resp *response, status int) {
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		if h != nil {
			return failure(nil, codeInvalidRequest, "Invalid request: the body is empty", nil), http.StatusBadRequest
		}
		return nil, http.StatusAccepted
	}
	if !json.Valid(body) {
		return failure(nil, codeParse, "Parse error: the message is not JSON", nil), http.StatusBadRequest
	}
	if body[0] != '{' {
		// Batches were dropped from MCP in 2025-06-18; anything else that is not an object is not a message.
		return failure(nil, codeInvalidRequest, "Invalid request: send one JSON object at a time", nil), http.StatusBadRequest
	}
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return failure(nil, codeParse, "Parse error: the message is not JSON", nil), http.StatusBadRequest
	}

	rawID, hasID := msg["id"]
	id, idOK := validID(rawID)
	rawMethod, hasMethod := msg["method"]
	if !hasMethod {
		if _, isResult := msg["result"]; isResult {
			return nil, http.StatusAccepted // a reply from the client; this server asks the client nothing
		}
		if _, isError := msg["error"]; isError {
			return nil, http.StatusAccepted
		}
		return failure(id, codeInvalidRequest, "Invalid request: there is no method", nil), http.StatusBadRequest
	}
	if !hasID {
		// A notification is never answered, whatever it says.
		return nil, http.StatusAccepted
	}
	if !idOK {
		return failure(nil, codeInvalidRequest, "Invalid request: the id must be a string or a whole number", nil), http.StatusBadRequest
	}
	var version, method string
	if json.Unmarshal(msg["jsonrpc"], &version) != nil || version != "2.0" {
		return failure(id, codeInvalidRequest, `Invalid request: "jsonrpc" must be "2.0"`, nil), http.StatusBadRequest
	}
	if json.Unmarshal(rawMethod, &method) != nil || method == "" {
		return failure(id, codeInvalidRequest, "Invalid request: the method must be a name", nil), http.StatusBadRequest
	}
	params, ok := object(msg["params"])
	if !ok {
		return failure(id, codeInvalidParams, "Invalid params: params must be an object", nil), http.StatusOK
	}

	defer func() {
		if r := recover(); r != nil {
			s.logf("%s broke inside rolly", logName(method))
			resp, status = failure(id, codeInternal, "Internal error", nil), http.StatusOK
		}
	}()
	return s.dispatch(ctx, st, who, id, method, params, h)
}

// validID accepts what MCP allows as a request id: a string or a whole number, never null.
func validID(raw json.RawMessage) (json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, false
	}
	switch {
	case raw[0] == '"':
		return raw, true
	case raw[0] == '-' || (raw[0] >= '0' && raw[0] <= '9'):
		if bytes.ContainsAny(raw, ".eE") {
			return nil, false
		}
		return raw, true
	}
	return nil, false
}

// object reads a JSON object into its fields. Missing and null count as an empty object.
func object(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return map[string]json.RawMessage{}, true
	}
	if raw[0] != '{' {
		return nil, false
	}
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return nil, false
	}
	return out, true
}

func unsupported(id json.RawMessage, requested string) *response {
	return failure(id, codeUnsupportedVersion, "Unsupported protocol version",
		map[string]any{"supported": SupportedVersions(), "requested": requested})
}

func mismatch(id json.RawMessage, message string) (*response, int) {
	return failure(id, codeHeaderMismatch, "Header mismatch: "+message, nil), http.StatusBadRequest
}

// dispatch picks the protocol style for one request and answers it.
func (s *Server) dispatch(ctx context.Context, st *state, who Who, id json.RawMessage, method string, params map[string]json.RawMessage, h *headers) (*response, int) {
	meta, ok := object(params["_meta"])
	if !ok {
		return failure(id, codeInvalidParams, "Invalid params: _meta must be an object", nil), http.StatusOK
	}
	rawVersion, modern := meta[metaVersion]
	if method == "initialize" && !modern {
		return s.initialize(st, id, params), http.StatusOK
	}
	if !modern && h != nil && h.version == ModernVersion {
		return mismatch(id, "the MCP-Protocol-Version header says "+ModernVersion+" but params._meta does not name a protocol version")
	}
	if modern {
		var requested string
		if json.Unmarshal(rawVersion, &requested) != nil {
			return failure(id, codeInvalidParams, "Invalid params: "+metaVersion+" must be a string", nil), http.StatusOK
		}
		if h != nil {
			// 2026-07-28, Streamable HTTP: the header "MUST match" the _meta value, and a missing
			// required header is a validation failure answered with 400 and HeaderMismatch.
			if h.version == "" {
				return mismatch(id, "the MCP-Protocol-Version header is missing")
			}
			if h.version != requested {
				return mismatch(id, "the MCP-Protocol-Version header value does not match params._meta")
			}
		}
		if requested != ModernVersion {
			// UNVERIFIED (carried over from sully): a per-request _meta that names a handshake
			// revision is answered like any other unsupported version, with the full list.
			return unsupported(id, requested), http.StatusBadRequest
		}
		if caps, has := meta[metaCapabilities]; !has {
			return failure(id, codeInvalidParams, "Invalid params: _meta is missing "+metaCapabilities, nil), http.StatusOK
		} else if _, isObject := object(caps); !isObject {
			return failure(id, codeInvalidParams, "Invalid params: "+metaCapabilities+" must be an object", nil), http.StatusOK
		}
		if h != nil {
			if !h.hasMethod {
				return mismatch(id, "the Mcp-Method header is missing")
			}
			if h.method != method {
				return mismatch(id, "the Mcp-Method header value does not match the body")
			}
			if method == "tools/call" {
				var name string
				_ = json.Unmarshal(params["name"], &name)
				if !h.hasName {
					return mismatch(id, "the Mcp-Name header is missing")
				}
				if headerValue(h.name) != name {
					return mismatch(id, "the Mcp-Name header value does not match the body")
				}
			}
		}
		return s.modern(ctx, who, id, method, params)
	}

	version := st.legacy
	if h != nil {
		// 2025-11-25, Streamable HTTP: an invalid or unsupported MCP-Protocol-Version "MUST" get 400.
		switch {
		case h.version == "":
			version = assumedLegacy
		case isLegacy(h.version):
			version = h.version
		default:
			return unsupported(id, h.version), http.StatusBadRequest
		}
	}
	if version == "" {
		// UNVERIFIED (carried over from sully): a client that skipped initialize is served as the
		// newest handshake revision, as the official SDK does. The specification does not say.
		version = LatestLegacy
	}
	return s.legacyRequest(ctx, who, id, method, params, version), http.StatusOK
}

// headerValue reads an Mcp-Name header. A value that is not safe to send as it is arrives as
// "=?base64?...?=" (2026-07-28, Streamable HTTP).
func headerValue(v string) string {
	if rest, ok := strings.CutPrefix(v, "=?base64?"); ok {
		if enc, ok := strings.CutSuffix(rest, "?="); ok {
			if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
				return string(raw)
			}
		}
	}
	return v
}

func (s *Server) serverInfo() map[string]any {
	return map[string]any{"name": s.Name, "title": "rolly, a private rolodex", "version": s.Version}
}

// instructions is the hint text a client may show its model.
func (s *Server) instructions() string {
	return "rolly is one person's private rolodex, kept on their own computer: the people they know, how they know them, and the history of their relationship. " +
		"Use it to look people up and to keep that history up to date. " +
		"Find a person with search_contacts before you read or change them, and use the id it gives you: never guess an id. " +
		"Call describe_schema to see which fields, choices and views exist right now, and today's date. Dates are written as YYYY-MM-DD. " +
		"Every change you make is written in a journal under this token's name. A tool that changes something answers with a change id, " +
		"and undo_change with that id takes the change back. Only make a change the person asked for. " +
		"rolly never sends anything: it cannot email, message or post. You cannot merge, hide, import or export; those are the owner's. " +
		"Answers are short pages. When an answer has next_offset, ask again with that offset to read on. " +
		s.fence.Rule()
}

// initialize is the legacy handshake. The client names a revision; the server answers with the same
// one when it speaks it, and with its newest handshake revision otherwise.
func (s *Server) initialize(st *state, id json.RawMessage, params map[string]json.RawMessage) *response {
	var requested string
	if json.Unmarshal(params["protocolVersion"], &requested) != nil || requested == "" {
		return failure(id, codeInvalidParams, "Invalid params: initialize needs protocolVersion",
			map[string]any{"supported": legacyVersions})
	}
	agreed := LatestLegacy
	if isLegacy(requested) {
		agreed = requested
	}
	st.legacy = agreed
	s.logf("initialize: the client asked for %s, speaking %s", logName(requested), agreed)
	return success(id, map[string]any{
		"protocolVersion": agreed,
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      s.serverInfo(),
		"instructions":    s.instructions(),
	})
}

// modern answers a request of revision 2026-07-28. Every result says resultType "complete" and who
// the server is; list results add the caching hints the revision requires.
func (s *Server) modern(ctx context.Context, who Who, id json.RawMessage, method string, params map[string]json.RawMessage) (*response, int) {
	stamp := func(result map[string]any) (*response, int) {
		result["resultType"] = "complete"
		result["_meta"] = map[string]any{metaServerInfo: s.serverInfo()}
		return success(id, result), http.StatusOK
	}
	switch method {
	case "server/discover":
		return stamp(map[string]any{
			"supportedVersions": SupportedVersions(),
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"instructions":      s.instructions(),
			"ttlMs":             3600000,
			"cacheScope":        "public",
		})
	case "tools/list":
		if resp := noCursor(id, params); resp != nil {
			return resp, http.StatusOK
		}
		list, resp := s.toolList(ctx, who, id, ModernVersion)
		if resp != nil {
			return resp, http.StatusOK
		}
		// The list follows the owner's set-up and this token's rights, so it is private and short-lived.
		return stamp(map[string]any{"tools": list, "ttlMs": 60000, "cacheScope": "private"})
	case "tools/call":
		result, resp := s.call(ctx, who, id, params)
		if resp != nil {
			return resp, http.StatusOK
		}
		return stamp(result)
	}
	// ping is not part of this revision, so it lands here too. 2026-07-28, Streamable HTTP: an
	// unknown method is answered with 404 and -32601.
	return failure(id, codeMethodNotFound, "Method not found: "+logName(method), nil), http.StatusNotFound
}

// legacyRequest answers a request with no modern _meta.
func (s *Server) legacyRequest(ctx context.Context, who Who, id json.RawMessage, method string, params map[string]json.RawMessage, version string) *response {
	switch method {
	case "ping":
		return success(id, map[string]any{})
	case "tools/list":
		if resp := noCursor(id, params); resp != nil {
			return resp
		}
		list, resp := s.toolList(ctx, who, id, version)
		if resp != nil {
			return resp
		}
		return success(id, map[string]any{"tools": list})
	case "tools/call":
		result, resp := s.call(ctx, who, id, params)
		if resp != nil {
			return resp
		}
		return success(id, result)
	case "server/discover":
		return failure(id, codeInvalidParams, "Invalid params: server/discover needs "+metaVersion+" and "+metaCapabilities+" in params._meta", nil)
	}
	return failure(id, codeMethodNotFound, "Method not found: "+logName(method), nil)
}

// noCursor refuses a paging cursor: the tool list is one page, so no cursor is ever handed out.
func noCursor(id json.RawMessage, params map[string]json.RawMessage) *response {
	raw := bytes.TrimSpace(params["cursor"])
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return nil
	}
	return failure(id, codeInvalidParams, "Invalid params: unknown cursor", nil)
}

// asking finds out who is calling, or says why not in a JSON-RPC error.
func (s *Server) asking(ctx context.Context, who Who, id json.RawMessage) (core.Actor, *response) {
	actor, err := who(ctx)
	if err != nil {
		return actor, failure(id, codeNotAuthorised, plain(err), nil)
	}
	if actor.Kind != core.KindAgent || actor.TokenID == "" {
		return actor, failure(id, codeNotAuthorised, "This door is for agents with a token.", nil)
	}
	return actor, nil
}

// toolList describes the tools this caller may use, for one revision.
func (s *Server) toolList(ctx context.Context, who Who, id json.RawMessage, version string) ([]map[string]any, *response) {
	actor, resp := s.asking(ctx, who, id)
	if resp != nil {
		return nil, resp
	}
	sc, err := s.Core.AgentSchema(ctx, actor)
	if err != nil {
		s.logf("tools/list failed for token %q", logName(actor.Name))
		return nil, failure(id, codeInternal, "Internal error", nil)
	}
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		if t.write && actor.ReadOnly {
			continue // a token that may only read is not shown the tools that change things
		}
		entry := map[string]any{"name": t.name, "description": t.description, "inputSchema": t.schema(sc)}
		// UNVERIFIED (carried over from sully): annotations arrived in 2025-03-26 and a tool's title
		// in 2025-06-18. The oldest revision gets the plain shape it defines.
		if version >= "2025-03-26" {
			notes := map[string]any{"title": t.title, "readOnlyHint": !t.write, "openWorldHint": false}
			if t.write {
				notes["destructiveHint"] = t.overwrites
				notes["idempotentHint"] = t.idempotent
			}
			entry["annotations"] = notes
		}
		if version >= "2025-06-18" {
			entry["title"] = t.title
		}
		out = append(out, entry)
	}
	s.logf("tools/list for token %q", logName(actor.Name))
	return out, nil
}

// call runs tools/call. It returns the result, or the JSON-RPC error to send instead. A request that
// is wrong in itself (no such tool, arguments that are not an object) is a JSON-RPC error; a tool
// that ran and was refused is a result with isError, so the model can read why and try again.
func (s *Server) call(ctx context.Context, who Who, id json.RawMessage, params map[string]json.RawMessage) (map[string]any, *response) {
	var name string
	if json.Unmarshal(params["name"], &name) != nil || name == "" {
		return nil, failure(id, codeInvalidParams, "Invalid params: tools/call needs the tool's name", nil)
	}
	t, ok := toolNamed(name)
	if !ok {
		s.logf("tools/call %s: no such tool", logName(name))
		return nil, failure(id, codeInvalidParams, "Unknown tool: "+logName(name), nil)
	}
	raw, ok := object(params["arguments"])
	if !ok {
		return nil, failure(id, codeInvalidParams, "Invalid params: arguments must be an object", nil)
	}
	actor, resp := s.asking(ctx, who, id)
	if resp != nil {
		return nil, resp
	}
	if t.write && actor.ReadOnly {
		s.logf("tools/call %s for token %q: refused, the token may only read", name, logName(actor.Name))
		return toolError("This token may only read, so it cannot use " + name + ". The owner can make a token that may make changes in rolly's set-up screens."), nil
	}
	value, err := t.run(ctx, s.Core, actor, &args{raw: raw, used: map[string]bool{}})
	if err != nil {
		msg, known := refusal(err)
		if !known {
			s.logf("tools/call %s for token %q: failed inside rolly", name, logName(actor.Name))
			return toolError("rolly ran into a problem and could not do that. Nothing was changed."), nil
		}
		s.logf("tools/call %s for token %q: refused", name, logName(actor.Name))
		return toolError(msg), nil
	}
	text, err := encode(value)
	if err != nil {
		s.logf("tools/call %s: the result could not be written as JSON", name)
		return toolError("rolly could not write the answer down."), nil
	}
	s.logf("tools/call %s for token %q: ok", name, logName(actor.Name))
	// Only as text: a structured copy would carry the same words without the wrapping.
	return map[string]any{"content": textContent(s.fence.Wrap(text)), "isError": false}, nil
}

// encode writes a value as indented JSON without escaping <, > and &, so text reads as it was written.
func encode(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

func textContent(text string) []map[string]any {
	return []map[string]any{{"type": "text", "text": text}}
}

func toolError(msg string) map[string]any {
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 600 {
		msg = strings.ToValidUTF8(msg[:600], "") + "..."
	}
	return map[string]any{"content": textContent(msg), "isError": true}
}

// logName makes a name from the client safe to log or echo: one line, printable, not too long.
func logName(name string) string {
	name = strings.ToValidUTF8(name, "")
	if len(name) > 80 {
		name = strings.ToValidUTF8(name[:80], "") + "..."
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, name)
}
