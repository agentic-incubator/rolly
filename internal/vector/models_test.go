package vector

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func listing(t *testing.T, h http.HandlerFunc) (ModelList, error) {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return (&Local{BaseURL: ts.URL + "/v1"}).List(context.Background())
}

func TestOnlyMeaningModelsOnThisComputerAreListed(t *testing.T) {
	got, err := listing(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_, _ = io.WriteString(w, `{"models":[
				{"name":"chatty:7b","capabilities":["completion"]},
				{"name":"far:latest","remote_host":"https://example.com","capabilities":["embedding"]},
				{"name":"big-cloud","capabilities":["embedding"]},
				{"name":"pretend-embed","size":2000,"modified_at":"2026-05-23T10:00:00Z","capabilities":["embedding"],
				 "details":{"family":"bert","parameter_size":"23M","quantization_level":"F16"}},
				{"name":"old-embed"}]}`)
		case "/api/show":
			var in struct{ Model string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in.Model != "pretend-embed" && in.Model != "old-embed" {
				t.Errorf("asked about %q", in.Model)
			}
			_, _ = io.WriteString(w, `{"capabilities":["embedding"],"license":"Apache License\nmore","model_info":{"bert.embedding_length":384,"bert.context_length":512}}`)
		default:
			http.NotFound(w, r)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Sorted || len(got.Models) != 2 || got.Models[0].Name != "old-embed" {
		t.Fatalf("got %+v", got)
	}
	want := Model{Name: "pretend-embed", Size: 2000, Family: "bert", Parameters: "23M", Quant: "F16",
		Modified: "2026-05-23", Dimensions: 384, Context: 512, Licence: "Apache License"}
	if got.Models[1] != want {
		t.Errorf("got %+v, want %+v", got.Models[1], want)
	}
}

func TestAServerThatIsNotOllamaGivesNames(t *testing.T) {
	got, err := listing(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"b-model"},{"id":"a-model"}]}`)
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Sorted || len(got.Models) != 2 || got.Models[0].Name != "a-model" {
		t.Errorf("got %+v", got)
	}
}

func TestListingAsksOnlyThisComputer(t *testing.T) {
	_, err := (&Local{BaseURL: "http://example.com/v1"}).List(context.Background())
	if !errors.Is(err, ErrNotLocal) {
		t.Errorf("got %v", err)
	}
	ts := httptest.NewServer(http.NotFoundHandler())
	address := ts.URL
	ts.Close()
	if _, err := (&Local{BaseURL: address + "/v1"}).List(context.Background()); !errors.Is(err, ErrServerDown) {
		t.Errorf("a stopped server: %v", err)
	}
}
