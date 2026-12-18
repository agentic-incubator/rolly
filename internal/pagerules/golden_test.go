package pagerules

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// golden is testdata/page_golden.json: the answers the rolodex page's own JavaScript gives on
// made-up input. Every test in this file checks a Go function against them.
type golden struct {
	Clean []struct {
		In  string   `json:"in"`
		Out []string `json:"out"`
	} `json:"clean"`
	Slug []struct {
		In, Slug, URL string
	} `json:"slug"`
	Key []struct {
		Row Row    `json:"row"`
		Key string `json:"key"`
		ID  string `json:"id"`
	} `json:"key"`
	Date []struct{ In, Out string } `json:"date"`
	Tidy []struct{ First, Last, Out string }
	CSV  []struct {
		Name string     `json:"name"`
		In   string     `json:"in"`
		Out  [][]string `json:"out"`
	} `json:"csv"`
	Parse []struct {
		Name string `json:"name"`
		In   string `json:"in"`
		Out  *struct {
			Rows     []Row `json:"rows"`
			Redacted int   `json:"redacted"`
			IsExport bool  `json:"isExport"`
		} `json:"out"`
	} `json:"parse"`
	Merge []struct {
		Name       string `json:"name"`
		Existing   []Row  `json:"existing"`
		Incoming   []Row  `json:"incoming"`
		FromExport bool   `json:"fromExport"`
		Out        []Row  `json:"out"`
		Added      int    `json:"added"`
		Updated    int    `json:"updated"`
	} `json:"merge"`
}

func loadGolden(t *testing.T) golden {
	t.Helper()
	raw, err := os.ReadFile("testdata/page_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Clean) == 0 || len(g.Slug) == 0 || len(g.Key) == 0 || len(g.Date) == 0 || len(g.Tidy) == 0 || len(g.CSV) == 0 || len(g.Parse) == 0 || len(g.Merge) == 0 {
		t.Fatal("the golden file is missing a section")
	}
	return g
}

func TestNameTokensMatchThePage(t *testing.T) {
	for _, c := range loadGolden(t).Clean {
		got := NameTokens(c.In)
		if got == nil {
			got = []string{}
		}
		if !reflect.DeepEqual(got, c.Out) {
			t.Errorf("NameTokens(%q) = %q, the page gives %q", c.In, got, c.Out)
		}
	}
}

func TestSlugAndProfileURLMatchThePage(t *testing.T) {
	for _, c := range loadGolden(t).Slug {
		if got := Slug(c.In); got != c.Slug {
			t.Errorf("Slug(%q) = %q, the page gives %q", c.In, got, c.Slug)
		}
		if got := ProfileURL(c.In); got != c.URL {
			t.Errorf("ProfileURL(%q) = %q, the page gives %q", c.In, got, c.URL)
		}
	}
}

func TestKeyAndIDMatchThePage(t *testing.T) {
	for _, c := range loadGolden(t).Key {
		if got := Key(c.Row); got != c.Key {
			t.Errorf("Key(%v) = %q, the page gives %q", c.Row, got, c.Key)
		}
		if got := ID(c.Row); got != c.ID {
			t.Errorf("ID(%v) = %q, the page gives %q", c.Row, got, c.ID)
		}
	}
}

func TestDateMatchesThePage(t *testing.T) {
	for _, c := range loadGolden(t).Date {
		if got := Date(c.In); got != c.Out {
			t.Errorf("Date(%q) = %q, the page gives %q", c.In, got, c.Out)
		}
	}
}

func TestTidyMatchesThePage(t *testing.T) {
	for _, c := range loadGolden(t).Tidy {
		if got := Tidy(c.First, c.Last); got != c.Out {
			t.Errorf("Tidy(%q, %q) = %q, the page gives %q", c.First, c.Last, got, c.Out)
		}
	}
}

func TestParseCSVMatchesThePage(t *testing.T) {
	for _, c := range loadGolden(t).CSV {
		if got := ParseCSV(c.In); !reflect.DeepEqual(got, c.Out) {
			t.Errorf("%s: ParseCSV = %q, the page gives %q", c.Name, got, c.Out)
		}
	}
}

func TestParseMatchesThePage(t *testing.T) {
	for _, c := range loadGolden(t).Parse {
		got, ok := Parse(c.In)
		if c.Out == nil {
			if ok {
				t.Errorf("%s: Parse accepted a file the page rejects", c.Name)
			}
			continue
		}
		if !ok {
			t.Errorf("%s: Parse rejected a file the page accepts", c.Name)
			continue
		}
		if !reflect.DeepEqual(got.Rows, c.Out.Rows) {
			t.Errorf("%s: rows = %v\nthe page gives %v", c.Name, got.Rows, c.Out.Rows)
		}
		if got.Redacted != c.Out.Redacted || got.IsExport != c.Out.IsExport {
			t.Errorf("%s: redacted %d, export %v; the page gives %d, %v", c.Name, got.Redacted, got.IsExport, c.Out.Redacted, c.Out.IsExport)
		}
	}
}

func TestMergeMatchesThePage(t *testing.T) {
	for _, c := range loadGolden(t).Merge {
		got, added, updated := Merge(c.Existing, c.Incoming, c.FromExport)
		if !reflect.DeepEqual(got, c.Out) {
			t.Errorf("%s:\n got %v\npage %v", c.Name, got, c.Out)
		}
		if added != c.Added || updated != c.Updated {
			t.Errorf("%s: added %d, updated %d; the page gives %d, %d", c.Name, added, updated, c.Added, c.Updated)
		}
	}
}

func TestLower(t *testing.T) {
	for in, want := range map[string]string{"İstanbul": "i\u0307stanbul", "ΟΔΟΣ": "οδος", "Σ": "σ", "ΑΣΑ": "ασα", "Plain": "plain"} {
		if got := Lower(in); got != want {
			t.Errorf("Lower(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIsPictographic(t *testing.T) {
	for _, r := range []rune{'🚀', '✨', '©', '👩'} {
		if !IsPictographic(r) {
			t.Errorf("%q should be a pictograph", r)
		}
	}
	for _, r := range []rune{'a', '1', '#', ' ', 'é'} {
		if IsPictographic(r) {
			t.Errorf("%q should not be a pictograph", r)
		}
	}
}
