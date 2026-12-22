package vector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Model is what a model server says about one model. Every part but the name may be missing: not
// every server says it.
type Model struct {
	Name       string `json:"name"`
	Size       int64  `json:"size,omitempty"`       // bytes on disk
	Family     string `json:"family,omitempty"`     // the kind of model, such as nomic-bert
	Parameters string `json:"parameters,omitempty"` // how many, such as 137M
	Quant      string `json:"quant,omitempty"`      // how the numbers are compressed, such as F16
	Modified   string `json:"modified,omitempty"`   // the date it was downloaded or changed
	Dimensions int    `json:"dimensions,omitempty"` // numbers in one vector
	Context    int    `json:"context,omitempty"`    // the longest text it reads, in tokens
	Licence    string `json:"licence,omitempty"`    // the first line of its licence
}

// ModelList is the models a server offers for meaning-based search.
type ModelList struct {
	Models []Model `json:"models"`
	// Sorted says the server told which models are made for meaning-based search, and only those
	// are listed. When it is false the list is every model the server has.
	Sorted bool `json:"sorted"`
}

const (
	listLimit    = 15 * time.Second // the longest listing may take
	maxModels    = 200
	maxWordRunes = 120
)

type taggedModel struct {
	Name         string   `json:"name"`
	Size         int64    `json:"size"`
	Modified     string   `json:"modified_at"`
	RemoteHost   string   `json:"remote_host"`
	RemoteModel  string   `json:"remote_model"`
	Capabilities []string `json:"capabilities"`
	Details      struct {
		Family     string `json:"family"`
		Parameters string `json:"parameter_size"`
		Quant      string `json:"quantization_level"`
	} `json:"details"`
}

type shownModel struct {
	Capabilities []string       `json:"capabilities"`
	Info         map[string]any `json:"model_info"`
	Licence      string         `json:"license"`
	RemoteHost   string         `json:"remote_host"`
}

// List asks the server which models it already has. It only reads: nothing is downloaded, and no
// contact text is sent. Like the rest of this engine it talks to this computer only.
//
// Ollama says what each model is for, so only the meaning-search ones are listed. A model that
// Ollama runs on another computer is left out: using it would send people's details away. Other
// servers give names and nothing else.
func (c *Local) List(ctx context.Context) (ModelList, error) {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if !IsLocalURL(base) {
		return ModelList{}, fmt.Errorf("%w: %s. rolly asked it nothing", ErrNotLocal, base)
	}
	ctx, cancel := context.WithTimeout(ctx, listLimit)
	defer cancel()
	hc := c.httpClient()

	var tags struct {
		Models []taggedModel `json:"models"`
	}
	status, err := c.ask(ctx, hc, http.MethodGet, strings.TrimSuffix(base, "/v1")+"/api/tags", nil, &tags)
	if err != nil {
		return ModelList{}, err
	}
	if status != http.StatusOK || tags.Models == nil {
		return c.listNames(ctx, hc, base)
	}

	out := ModelList{Models: []Model{}, Sorted: true}
	for _, t := range tags.Models {
		if len(out.Models) == maxModels {
			break
		}
		// "-cloud" is how Ollama names a model it runs elsewhere, kept as a second guard.
		if t.RemoteHost != "" || t.RemoteModel != "" || strings.HasSuffix(t.Name, "-cloud") || strings.HasSuffix(t.Name, ":cloud") {
			continue
		}
		if t.Capabilities != nil && !slices.Contains(t.Capabilities, "embedding") {
			continue
		}
		var show shownModel
		body, err := json.Marshal(map[string]string{"model": t.Name})
		if err != nil {
			return ModelList{}, err
		}
		status, err := c.ask(ctx, hc, http.MethodPost, strings.TrimSuffix(base, "/v1")+"/api/show", body, &show)
		if err != nil {
			return ModelList{}, err
		}
		kinds := t.Capabilities
		if kinds == nil && status == http.StatusOK {
			kinds = show.Capabilities
		}
		if !slices.Contains(kinds, "embedding") || show.RemoteHost != "" {
			continue
		}
		m := Model{
			Name: short(t.Name), Size: t.Size, Family: short(t.Details.Family),
			Parameters: short(t.Details.Parameters), Quant: short(t.Details.Quant),
			Dimensions: infoNumber(show.Info, ".embedding_length"),
			Context:    infoNumber(show.Info, ".context_length"),
		}
		if len(t.Modified) >= len("2006-01-02") {
			m.Modified = short(t.Modified[:len("2006-01-02")])
		}
		first, _, _ := strings.Cut(strings.TrimSpace(show.Licence), "\n")
		m.Licence = short(first)
		out.Models = append(out.Models, m)
	}
	slices.SortFunc(out.Models, func(a, b Model) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// listNames is the OpenAI-style list, for servers that are not Ollama. It says names only.
func (c *Local) listNames(ctx context.Context, hc *http.Client, base string) (ModelList, error) {
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	status, err := c.ask(ctx, hc, http.MethodGet, base+"/models", nil, &list)
	if err != nil {
		return ModelList{}, err
	}
	if status != http.StatusOK || list.Data == nil {
		return ModelList{}, fmt.Errorf("the server at %s did not give a list of its models. Check that the address ends in /v1", c.BaseURL)
	}
	out := ModelList{Models: []Model{}}
	for _, d := range list.Data {
		if len(out.Models) == maxModels {
			break
		}
		if d.ID != "" {
			out.Models = append(out.Models, Model{Name: short(d.ID)})
		}
	}
	slices.SortFunc(out.Models, func(a, b Model) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// ask sends one request and reads a JSON answer into out. An answer that is not JSON leaves out as
// it was, and the status says the rest.
func (c *Local) ask(ctx context.Context, hc *http.Client, method, address string, body []byte, out any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		if errors.Is(err, ErrNotLocal) {
			return 0, err
		}
		return 0, fmt.Errorf("%w at %s. Start it and try again: open the Ollama app, or turn on the local server in LM Studio", ErrServerDown, c.BaseURL)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, fmt.Errorf("%w at %s: the answer stopped part-way", ErrServerDown, c.BaseURL)
	}
	_ = json.Unmarshal(raw, out)
	return resp.StatusCode, nil
}

func short(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxWordRunes {
		return string(r[:maxWordRunes])
	}
	return s
}

// infoNumber reads the one number in info whose key ends in suffix, such as
// "nomic-bert.embedding_length".
func infoNumber(info map[string]any, suffix string) int {
	for k, v := range info {
		if n, ok := v.(float64); ok && strings.HasSuffix(k, suffix) && n > 0 && n < 1<<30 {
			return int(n)
		}
	}
	return 0
}
