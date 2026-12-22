package vector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// DefaultURL is where Ollama listens on this computer.
const DefaultURL = "http://127.0.0.1:11434/v1"

// maxBatch is how many texts go into one request. Longer lists are sent as several requests.
const maxBatch = 32

// maxResponseBytes caps how much of an answer is read: a batch of vectors fits many times over.
const maxResponseBytes = 32 << 20

// requestLimit is the longest one request may take. A model that is still loading can need a while.
const requestLimit = 5 * time.Minute

// Local is the built-in engine. It calls POST {BaseURL}/embeddings on a server that speaks the
// OpenAI style (Ollama, LM Studio, llama.cpp), and only ever on this computer: other people's
// details are in the text, so an address anywhere else is refused before anything is sent.
type Local struct {
	BaseURL string // for example http://127.0.0.1:11434/v1
	Model   string // for example nomic-embed-text
	// HTTP is for tests. It is used as given, apart from the rule about passing a request on.
	HTTP *http.Client
}

// IsLocalURL reports whether a web address points at this computer: the name localhost, or an
// address in 127.0.0.0/8 or ::1. Anything else, including a name that merely starts with
// "localhost", is not.
func IsLocalURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return false
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

// isLoopbackAddress reports whether a host:port being connected to is on this computer.
func isLoopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}

// loopbackTransport refuses, at the moment of connecting, any address that is not this computer. It
// backs up the address check: a "localhost" that a hosts file points elsewhere still goes nowhere.
var loopbackTransport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil // a proxy is another computer
	t.DialContext = (&net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if !isLoopbackAddress(address) {
				return fmt.Errorf("%w: refused to connect to %s", ErrNotLocal, address)
			}
			return nil
		},
	}).DialContext
	return t
}()

func (c *Local) httpClient() *http.Client {
	hc := &http.Client{Timeout: requestLimit, Transport: loopbackTransport}
	if c.HTTP != nil {
		copied := *c.HTTP
		hc = &copied
	}
	// A server on this computer must not be able to pass the text on to another one.
	hc.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		if !IsLocalURL(req.URL.String()) {
			return fmt.Errorf("%w: the server tried to pass the request on to %s", ErrNotLocal, req.URL.Host)
		}
		return nil
	}
	return hc
}

// endpoint checks the address and returns where to POST. Anything that is not this computer is
// refused here, so no connection is ever attempted.
func (c *Local) endpoint() (string, error) {
	base, model := strings.TrimSpace(c.BaseURL), strings.TrimSpace(c.Model)
	if model == "" {
		return "", fmt.Errorf("%w: no model is named. Name one in set-up, under Meaning search", ErrNotSetUp)
	}
	if base == "" {
		return "", fmt.Errorf("%w: the model's address is empty. Set it in set-up, under Meaning search", ErrNotSetUp)
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("the model's address %q is not a web address like %s", base, DefaultURL)
	}
	if !IsLocalURL(base) {
		return "", fmt.Errorf("%w: %s. rolly sent nothing. Use a model on this computer, for example Ollama at %s", ErrNotLocal, base, DefaultURL)
	}
	return strings.TrimRight(base, "/") + "/embeddings", nil
}

// Scheme names how this engine's vectors are made.
func (c *Local) Scheme() string {
	model := strings.TrimSpace(c.Model)
	return "local|" + model + "|" + labelsFor(model).name
}

// Describe says what the engine is.
func (c *Local) Describe() string {
	return fmt.Sprintf("the model %s on this computer (%s)", strings.TrimSpace(c.Model), strings.TrimSpace(c.BaseURL))
}

// Documents returns one vector per text, in the same order. It keeps no copy of the texts.
func (c *Local) Documents(ctx context.Context, texts []string) ([][]float32, error) {
	l := labelsFor(c.Model)
	labelled := make([]string, len(texts))
	for i, t := range texts {
		labelled[i] = l.document(strings.TrimSpace(t))
	}
	return c.embed(ctx, labelled)
}

// Query returns the vector for something a person is looking for.
func (c *Local) Query(ctx context.Context, text string) ([]float32, error) {
	vecs, err := c.embed(ctx, []string{labelsFor(c.Model).query(strings.TrimSpace(text))})
	if err != nil {
		return nil, err
	}
	return vecs[0], nil
}

func (c *Local) embed(ctx context.Context, texts []string) ([][]float32, error) {
	endpoint, err := c.endpoint()
	if err != nil {
		return nil, err
	}
	if len(texts) == 0 {
		return nil, nil
	}
	hc := c.httpClient()
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += maxBatch {
		end := min(start+maxBatch, len(texts))
		vecs, err := c.batch(ctx, hc, endpoint, texts[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

type embedRequest struct {
	Model          string   `json:"model"`
	Input          []string `json:"input"`
	EncodingFormat string   `json:"encoding_format"`
}

type embedResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     *int      `json:"index"`
	} `json:"data"`
	Error json.RawMessage `json:"error"`
}

func (c *Local) batch(ctx context.Context, hc *http.Client, endpoint string, texts []string) ([][]float32, error) {
	payload, err := json.Marshal(embedRequest{Model: strings.TrimSpace(c.Model), Input: texts, EncodingFormat: "float"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, ErrNotLocal) {
			return nil, err
		}
		// The error from the HTTP client names the address, never the text that was sent.
		return nil, fmt.Errorf("%w at %s. Start it and try again: open the Ollama app, or turn on the local server in LM Studio", ErrServerDown, c.BaseURL)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w at %s: the answer stopped part-way", ErrServerDown, c.BaseURL)
	}
	var parsed embedResponse
	parseErr := json.Unmarshal(raw, &parsed)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, c.statusError(resp.StatusCode, serverMessage(parsed.Error, raw))
	}
	if parseErr != nil {
		return nil, fmt.Errorf("the model server at %s sent an answer rolly could not read. Check that the address ends in /v1 and that %q is an embedding model", c.BaseURL, c.Model)
	}
	return c.vectors(parsed, len(texts))
}

// statusError turns a refusal into words a person can act on: the HTTP status and a fixed sentence.
//
// The server's own words are read only to tell a missing model from every other failure. They are
// never put in the error, not even shortened: a server may repeat what it was sent, the request held
// other people's details, and an error ends up on a screen or in a log.
func (c *Local) statusError(status int, message string) error {
	lower := strings.ToLower(message)
	// Ollama answers 404 with `model "x" not found, try pulling it first`. The wording other servers
	// use for a missing model was not observed: these patterns are a best guess for them.
	missing := strings.Contains(lower, "model") &&
		(strings.Contains(lower, "not found") || strings.Contains(lower, "not loaded") || strings.Contains(lower, "no models loaded") || strings.Contains(lower, "does not exist"))
	switch {
	case missing:
		return fmt.Errorf("%w: %q. Download it first (with Ollama: ollama pull %s), then try again", ErrModelMissing, c.Model, c.Model)
	case status == http.StatusNotFound:
		return fmt.Errorf("the server at %s has no embeddings page (HTTP %d). Check that the address ends in /v1", c.BaseURL, status)
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("the model server at %s refused the request because it wants a key (HTTP %d)", c.BaseURL, status)
	case status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge || status == http.StatusUnprocessableEntity:
		return fmt.Errorf("the model server at %s refused what it was sent (HTTP %d). %q may not be an embedding model", c.BaseURL, status, c.Model)
	case status == http.StatusNotImplemented:
		return fmt.Errorf("the model server at %s does not offer embeddings (HTTP %d). If it is llama.cpp, start it with --embeddings", c.BaseURL, status)
	default:
		return fmt.Errorf("the model server at %s answered with an error (HTTP %d)", c.BaseURL, status)
	}
}

// serverMessage pulls the error text out of an answer: OpenAI's {"error":{"message":...}}, Ollama's
// {"error":"..."}, or the raw answer when it is neither. It is for statusError to read, never to print.
func serverMessage(errField json.RawMessage, raw []byte) string {
	if len(errField) > 0 {
		var obj struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(errField, &obj) == nil && obj.Message != "" {
			return obj.Message
		}
		var s string
		if json.Unmarshal(errField, &s) == nil && s != "" {
			return s
		}
	}
	return string(raw)
}

// vectors checks the answer and puts the vectors in the order the texts were sent.
func (c *Local) vectors(parsed embedResponse, want int) ([][]float32, error) {
	if len(parsed.Data) != want {
		return nil, fmt.Errorf("the model server at %s returned %d vectors for %d texts", c.BaseURL, len(parsed.Data), want)
	}
	out := make([][]float32, want)
	byIndex := true
	for _, d := range parsed.Data {
		if d.Index == nil || *d.Index < 0 || *d.Index >= want || out[*d.Index] != nil {
			byIndex = false
			break
		}
		out[*d.Index] = d.Embedding
	}
	if !byIndex { // no usable index field: trust the order of the answer
		for i, d := range parsed.Data {
			out[i] = d.Embedding
		}
	}
	size := len(out[0])
	for _, v := range out {
		if len(v) == 0 {
			return nil, fmt.Errorf("the model server at %s returned an empty vector. Is %q an embedding model?", c.BaseURL, c.Model)
		}
		if len(v) != size {
			return nil, fmt.Errorf("the model server at %s returned vectors of different sizes", c.BaseURL)
		}
	}
	return out, nil
}

// Some embedding models only work well when each text starts with a short label saying whether it is
// something to be found or something being looked for. The table holds the labels each model's own
// card asks for. A model that is not listed gets none. The label set is part of the scheme: change a
// label here and give it a new name, so that vectors made the old way are made again.
type labels struct {
	name     string
	match    string // part of the model name, lower case
	document func(string) string
	query    func(string) string
}

func plain(s string) string { return s }

// Order matters: the first match wins.
var labelSets = []labels{
	// https://huggingface.co/nomic-ai/nomic-embed-text-v1.5 (v2 uses the same two labels).
	{name: "nomic", match: "nomic-embed-text",
		document: func(s string) string { return "search_document: " + s },
		query:    func(s string) string { return "search_query: " + s }},
	// https://huggingface.co/mixedbread-ai/mxbai-embed-large-v1 : a label on the query side only.
	{name: "mxbai", match: "mxbai-embed-large", document: plain,
		query: func(s string) string { return "Represent this sentence for searching relevant passages: " + s }},
	// https://huggingface.co/intfloat/e5-small-v2 : "passage: " and "query: ".
	{name: "e5", match: "e5-",
		document: func(s string) string { return "passage: " + s },
		query:    func(s string) string { return "query: " + s }},
}

func labelsFor(model string) labels {
	m := strings.ToLower(strings.TrimSpace(model))
	for _, l := range labelSets {
		if strings.Contains(m, l.match) {
			return l
		}
	}
	return labels{name: "none", document: plain, query: plain}
}
