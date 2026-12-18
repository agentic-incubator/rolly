package pagerules

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

type collationGolden struct {
	Sorted [][]string  `json:"sorted"` // groups in order; strings in one group sort as equal
	Folds  [][2]string `json:"folds"`
}

func loadCollationGolden(t *testing.T) collationGolden {
	t.Helper()
	raw, err := os.ReadFile("testdata/collation_golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var g collationGolden
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if len(g.Sorted) < 150 || len(g.Folds) < 10 {
		t.Fatalf("the golden file looks cut short: %d groups, %d folds", len(g.Sorted), len(g.Folds))
	}
	return g
}

// Every pair of made-up strings must compare the way the JavaScript engine compared them.
func TestCompareMatchesTheBrowser(t *testing.T) {
	g := loadCollationGolden(t)
	wrong := 0
	for i, group := range g.Sorted {
		for _, a := range group {
			for _, b := range group {
				if c := Compare(a, b); c != 0 {
					t.Errorf("Compare(%q, %q) = %d, want 0: the browser sorts them as equal", a, b, c)
					wrong++
				}
			}
			for _, later := range g.Sorted[i+1:] {
				for _, b := range later {
					if Compare(a, b) >= 0 || Compare(b, a) <= 0 {
						if wrong < 40 {
							t.Errorf("%q must sort before %q", a, b)
						}
						wrong++
					}
				}
			}
		}
	}
	if wrong > 0 {
		t.Fatalf("%d pairs sort differently from the browser", wrong)
	}
}

func TestSortingByKeyGivesTheBrowsersOrder(t *testing.T) {
	g := loadCollationGolden(t)
	var all []string
	for i := len(g.Sorted) - 1; i >= 0; i-- { // start from the reverse order
		all = append(all, g.Sorted[i]...)
	}
	sort.SliceStable(all, func(i, j int) bool { return CollationKey(all[i]) < CollationKey(all[j]) })
	at := 0
	for _, group := range g.Sorted {
		want := map[string]bool{}
		for _, s := range group {
			want[s] = true
		}
		for range group {
			if !want[all[at]] {
				t.Fatalf("position %d holds %q, want one of %q", at, all[at], group)
			}
			at++
		}
	}
}

func TestFoldASCIIMatchesTheBrowser(t *testing.T) {
	for _, pair := range loadCollationGolden(t).Folds {
		if got := FoldASCII(pair[0]); got != pair[1] {
			t.Errorf("FoldASCII(%q) = %q, want %q", pair[0], got, pair[1])
		}
	}
}
