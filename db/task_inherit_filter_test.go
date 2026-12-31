package db

import (
	"testing"
)

// hasInheritedKind reports whether any INHERITED node of the given kind is
// present (a task always has its own origin fact, so plain kind presence cannot
// tell own from inherited).
func hasInheritedKind(nodes []*Node, kind string) bool {
	for _, n := range nodes {
		if n.Kind == kind && n.Inherited {
			return true
		}
	}
	return false
}

func TestTaskInheritFilterSelectsKinds(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	src, err := d.CreateTask("inherit source", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := d.CreateTask("inherit owner", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// owner inherits from src.
	if _, err := d.Exec(`INSERT INTO task_relations(task_id, source_task_id) VALUES ($1,$2)`, owner.ID, src.ID); err != nil {
		t.Fatalf("relate: %v", err)
	}

	srcES := d.Exploration(src.ExplorationID)
	if _, err := srcES.AddNode(KindFact, map[string]any{"summary": "src fact"}, 0, "confirmed", "worker", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := srcES.AddNode(KindFinding, map[string]any{"summary": "src finding", "severity": "high"}, 5, "confirmed", "worker", nil); err != nil {
		t.Fatal(err)
	}

	ownerES := d.Exploration(owner.ExplorationID)

	// Default (no filter): owner inherits both the fact and the finding.
	facts, err := ownerES.ListByKindWithSources(KindFact, 100)
	if err != nil {
		t.Fatal(err)
	}
	finds, err := ownerES.ListByKindWithSources(KindFinding, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !hasInheritedKind(facts, KindFact) {
		t.Fatal("default: expected inherited fact")
	}
	if !hasInheritedKind(finds, KindFinding) {
		t.Fatal("default: expected inherited finding")
	}

	// Filter to findings only: the fact must no longer be inherited.
	if err := d.SetTaskInheritFilter(owner.ID, src.ID, &TaskInheritFilter{Kinds: []string{KindFinding}}); err != nil {
		t.Fatalf("set filter: %v", err)
	}
	facts, _ = ownerES.ListByKindWithSources(KindFact, 100)
	finds, _ = ownerES.ListByKindWithSources(KindFinding, 100)
	if hasInheritedKind(facts, KindFact) {
		t.Fatal("filtered: fact should NOT be inherited")
	}
	if !hasInheritedKind(finds, KindFinding) {
		t.Fatal("filtered: finding should still be inherited")
	}

	// Clearing the filter restores full inheritance.
	if err := d.SetTaskInheritFilter(owner.ID, src.ID, nil); err != nil {
		t.Fatalf("clear filter: %v", err)
	}
	facts, _ = ownerES.ListByKindWithSources(KindFact, 100)
	if !hasInheritedKind(facts, KindFact) {
		t.Fatal("cleared: fact inheritance should be restored")
	}
}

func TestTaskInheritFilterInheritsHelper(t *testing.T) {
	all := TaskInheritFilter{}
	if !all.Inherits(KindFact) || !all.Inherits(KindFinding) {
		t.Fatal("empty filter must inherit all kinds")
	}
	only := TaskInheritFilter{Kinds: []string{KindFinding}}
	if only.Inherits(KindFact) || !only.Inherits(KindFinding) {
		t.Fatalf("allowlist filter wrong: fact=%v finding=%v", only.Inherits(KindFact), only.Inherits(KindFinding))
	}
}
