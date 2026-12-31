package db

import (
	"sort"
	"testing"
)

func TestActiveIntentPhases(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	exp, err := d.CreateExploration("phase query", "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM explorations WHERE id=$1`, exp)
	s := d.Exploration(exp)

	// recon + scan open, one untagged open, one exploit that we settle (inactive).
	if _, err := s.AddIntent(map[string]any{"summary": "r", "phase": "recon"}, 5, nil, "planner"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddIntent(map[string]any{"summary": "s", "phase": "scan"}, 5, nil, "planner"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddIntent(map[string]any{"summary": "u"}, 5, nil, "planner"); err != nil {
		t.Fatal(err)
	}
	exploitID, err := s.AddIntent(map[string]any{"summary": "e", "phase": "exploit"}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	// Claim then settle the exploit intent to 'done' so it is no longer active.
	tok, err := s.ClaimIntentToken(exploitID, "w")
	if err != nil || tok == "" {
		t.Fatalf("claim exploit: tok=%q err=%v", tok, err)
	}
	if err := s.SettleIntentClaim(exploitID, tok, "done"); err != nil {
		t.Fatal(err)
	}

	phases, err := s.ActiveIntentPhases()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(phases)
	want := []string{"", "recon", "scan"} // exploit is settled → excluded; untagged → ""
	if len(phases) != len(want) {
		t.Fatalf("active phases = %v, want %v", phases, want)
	}
	for i := range want {
		if phases[i] != want[i] {
			t.Fatalf("active phases = %v, want %v", phases, want)
		}
	}
}
