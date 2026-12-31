package agent

import (
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// PhaseTurnCap must only ever reduce the base cap (plan #4): an untagged intent
// is unchanged, a phase/budget_turns tighter than base wins, and a cap looser
// than a finite base is ignored.
func TestPhaseTurnCapOnlyReduces(t *testing.T) {
	cases := []struct {
		name        string
		phase       string
		budgetTurns int
		base        int
		want        int
	}{
		{"untagged keeps finite base", "", 0, 30, 30},
		{"untagged keeps unlimited base", "", 0, 0, 0},
		{"recon tighter than base", "recon", 0, 30, 10},
		{"exploit looser than finite base is ignored", "exploit", 0, 20, 20},
		{"exploit applies under unlimited base", "exploit", 0, 0, 40},
		{"explicit budget_turns wins over phase", "exploit", 5, 30, 5},
		{"explicit budget_turns reduces unlimited base", "", 12, 0, 12},
		{"explicit budget_turns above finite base ignored", "", 100, 30, 30},
		{"unknown phase imposes nothing", "mystery", 0, 25, 25},
	}
	for _, c := range cases {
		if got := PhaseTurnCap(c.phase, c.budgetTurns, c.base); got != c.want {
			t.Errorf("%s: PhaseTurnCap(%q,%d,%d)=%d want %d", c.name, c.phase, c.budgetTurns, c.base, got, c.want)
		}
	}
}

func TestIntentBudgetHints(t *testing.T) {
	n := &db.Node{Payload: json.RawMessage(`{"summary":"x","phase":"recon","budget_turns":7}`)}
	if ph, bt := intentBudgetHints(n); ph != "recon" || bt != 7 {
		t.Errorf("got (%q,%d), want (recon,7)", ph, bt)
	}
	if ph, bt := intentBudgetHints(&db.Node{Payload: json.RawMessage(`{"summary":"x"}`)}); ph != "" || bt != 0 {
		t.Errorf("untagged got (%q,%d), want (\"\",0)", ph, bt)
	}
	if ph, bt := intentBudgetHints(nil); ph != "" || bt != 0 {
		t.Errorf("nil got (%q,%d), want (\"\",0)", ph, bt)
	}
}
