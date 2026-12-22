package hunter

import "testing"

func TestFactsCannotSteerATerminal(t *testing.T) {
	if got := fact("Ana\x1b[2J \u202eAlmond\x07\n"); got != "Ana[2J Almond" {
		t.Errorf("%q", got)
	}
}
