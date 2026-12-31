package db

import "testing"

func TestSiblingTasksAndFacts(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })

	// A common parent source, and two peer tasks both derived from it.
	parent, err := d.CreateTask("sib parent", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	a, err := d.CreateTask("sib a", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.CreateTask("sib b", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	lone, err := d.CreateTask("sib lone", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, child := range []int64{a.ID, b.ID} {
		if _, err := d.Exec(`INSERT INTO task_relations(task_id, source_task_id) VALUES ($1,$2)`, child, parent.ID); err != nil {
			t.Fatalf("relate: %v", err)
		}
	}

	// a and b are siblings; lone shares no source.
	sibsOfA, err := d.SiblingTaskIDs(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(sibsOfA) != 1 || sibsOfA[0] != b.ID {
		t.Fatalf("siblings of a = %v, want [%d]", sibsOfA, b.ID)
	}
	if sibs, _ := d.SiblingTaskIDs(lone.ID); len(sibs) != 0 {
		t.Fatalf("lone should have no siblings, got %v", sibs)
	}

	// A fact recorded by sibling b is visible to a live, tagged inherited.
	bES := d.Exploration(b.ExplorationID)
	if _, err := bES.AddNode(KindFact, map[string]any{"summary": "b-discovered open port 8080"}, 0, "confirmed", "worker", nil); err != nil {
		t.Fatal(err)
	}
	facts, err := d.SiblingFacts(a.ID, 100)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range facts {
		if f.Inherited && f.SourceTaskID == b.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("sibling fact from b not surfaced to a: %+v", facts)
	}
}
