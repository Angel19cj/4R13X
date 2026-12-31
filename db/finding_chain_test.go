package db

import (
	"errors"
	"testing"
)

func TestFindingChainLinkAndWalk(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("finding chain test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	es := d.Exploration(tk.ExplorationID)

	// a (SSRF) is reachable only because b (exposed metadata endpoint) holds.
	a, err := es.AddNode(KindFinding, map[string]any{"summary": "RCE via deserialization"}, 5, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := es.AddNode(KindFinding, map[string]any{"summary": "leaked gadget-chain dependency"}, 5, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	fact, err := es.AddNode(KindFact, map[string]any{"summary": "some fact"}, 0, "confirmed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := es.LinkFindingDependency(a, b); err != nil {
		t.Fatalf("link a depends_on b: %v", err)
	}
	// Idempotent re-link.
	if err := es.LinkFindingDependency(a, b); err != nil {
		t.Fatalf("re-link should be idempotent: %v", err)
	}

	prereqs, err := es.FindingPrerequisites(a)
	if err != nil || len(prereqs) != 1 || prereqs[0] != b {
		t.Fatalf("prerequisites of a = %v err=%v, want [%d]", prereqs, err, b)
	}
	deps, err := es.FindingDependents(b)
	if err != nil || len(deps) != 1 || deps[0] != a {
		t.Fatalf("dependents of b = %v err=%v, want [%d]", deps, err, a)
	}

	// Self-link rejected.
	if err := es.LinkFindingDependency(a, a); !errors.Is(err, ErrChainCycle) {
		t.Fatalf("self-link should be ErrChainCycle, got %v", err)
	}
	// Reverse edge (b depends_on a) now forms a 2-cycle -> rejected.
	if err := es.LinkFindingDependency(b, a); !errors.Is(err, ErrChainCycle) {
		t.Fatalf("reverse link should be ErrChainCycle, got %v", err)
	}
	// Non-finding endpoint rejected.
	if err := es.LinkFindingDependency(a, fact); !errors.Is(err, ErrNotFinding) {
		t.Fatalf("linking to a fact should be ErrNotFinding, got %v", err)
	}
}
