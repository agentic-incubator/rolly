package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/agentic-incubator/rolly/internal/core"
)

// Path is where `rolly serve` answers agents.
const Path = "/mcp"

// HTTP is the local HTTP door: MCP's Streamable HTTP transport, answered with plain JSON and with
// nothing kept between requests.
//
// Any web page open in a browser can try to call an address on this computer, so the door checks
// four things before it reads a request (ADR-002):
//
//   - The request names rolly's own address. This stops an outside name that was pointed at this
//     computer (DNS rebinding).
//   - It did not come from a web page on another site. Agents are programs, not pages, and send no
//     Origin at all. The specification: "Servers MUST validate the Origin header on all incoming
//     connections", and an invalid one "MUST" get 403.
//   - It carries a token made in the set-up screens. A signed-in browser's cookie is never accepted
//     here, so a page cannot borrow the owner's session to act as an agent.
//   - Its body is JSON, said to be JSON. A browser cannot send that across sites without asking
//     first, and rolly never says yes.
type HTTP struct {
	Server *Server
	Hosts  map[string]bool // the Host values this computer's address goes by, with the port
}

type httpError struct {
	Error string `json:"error"`
}

// Refuse writes a short JSON error, the way both HTTP doors do.
func Refuse(w http.ResponseWriter, status int, msg string) { refuse(w, status, msg) }

func refuse(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(httpError{Error: msg})
}

func (h HTTP) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	head := w.Header()
	head.Set("Cache-Control", "no-store")
	head.Set("X-Content-Type-Options", "nosniff")
	head.Set("Referrer-Policy", "no-referrer")
	head.Set("Cross-Origin-Resource-Policy", "same-origin")
	if !h.Hosts[r.Host] {
		refuse(w, http.StatusForbidden, "rolly only answers at its own address on this computer.")
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		refuse(w, http.StatusForbidden, "That request came from a web page on another site, so rolly refused it.")
		return
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		refuse(w, http.StatusForbidden, "That request came from a web page on another site, so rolly refused it.")
		return
	}
	// 2026-07-28: there is no GET stream, and a server "SHOULD respond with 405" to GET and DELETE.
	// 2025-11-25 allows the same answer to GET when the server offers no stream.
	if r.Method != http.MethodPost {
		head.Set("Allow", http.MethodPost)
		refuse(w, http.StatusMethodNotAllowed, "Send MCP requests to this address with POST.")
		return
	}
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var actor core.Actor
	var err error
	if ok {
		actor, err = h.Server.Core.TokenActor(r.Context(), strings.TrimSpace(secret))
	}
	if !ok || err != nil {
		if err != nil && !errors.Is(err, core.ErrNotAllowed) {
			h.Server.logf("could not check a token")
			refuse(w, http.StatusInternalServerError, "rolly could not check the token.")
			return
		}
		// "Invalid or expired tokens MUST receive a HTTP 401 response" (authorization).
		head.Set("WWW-Authenticate", `Bearer realm="rolly"`)
		refuse(w, http.StatusUnauthorized, "This address needs a token. Make one in rolly's set-up screens, under Agents, and send it as: Authorization: Bearer <token>")
		return
	}
	h.Server.ServeFor(w, r, actor)
}

// ServeFor answers one MCP request for a caller a door has already let in. Both doors that speak
// HTTP end here: the local one above, and the remote one (internal/remote), which has its own way
// of deciding who is calling.
func (s *Server) ServeFor(w http.ResponseWriter, r *http.Request, actor core.Actor) {
	head := w.Header()
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		refuse(w, http.StatusUnsupportedMediaType, "Send the request as JSON, with Content-Type: application/json.")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxMessageBytes))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			refuse(w, http.StatusRequestEntityTooLarge, "That request is too large.")
			return
		}
		refuse(w, http.StatusBadRequest, "The request could not be read.")
		return
	}
	hdr := &headers{version: r.Header.Get("MCP-Protocol-Version")}
	if v := r.Header.Values("Mcp-Method"); len(v) > 0 {
		hdr.method, hdr.hasMethod = v[0], true
	}
	if v := r.Header.Values("Mcp-Name"); len(v) > 0 {
		hdr.name, hdr.hasName = v[0], true
	}
	who := func(context.Context) (core.Actor, error) { return actor, nil }
	resp, status := s.handle(r.Context(), &state{}, who, body, hdr)
	if resp == nil {
		// A notification, or a reply from the client: "202 Accepted with no body".
		w.WriteHeader(http.StatusAccepted)
		return
	}
	head.Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(resp)
}
