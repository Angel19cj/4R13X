package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestFindingChainToolsPG(t *testing.T) {
	d := testDB(t)
	t.Cleanup(func() { _ = d.Close() })
	tk, err := d.CreateTask("chain tool test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	es := d.Exploration(tk.ExplorationID)
	a, _ := es.AddNode(db.KindFinding, map[string]any{"summary": "dependent"}, 5, "confirmed", "worker", nil)
	b, _ := es.AddNode(db.KindFinding, map[string]any{"summary": "prerequisite"}, 5, "confirmed", "worker", nil)

	ts := &ToolSet{ts: es, worker: "worker", taskID: tk.ID}

	raw, _ := json.Marshal(map[string]any{"dependent_id": a, "prerequisite_id": b})
	if _, err := ts.linkFindingDependency().Call(context.Background(), raw, nil); err != nil {
		t.Fatalf("link call: %v", err)
	}

	rawG, _ := json.Marshal(map[string]any{"finding_id": a})
	res, err := ts.getFindingChain().Call(context.Background(), rawG, nil)
	if err != nil {
		t.Fatalf("get chain call: %v", err)
	}
	var out struct {
		DependsOn    []int64 `json:"depends_on"`
		DependedOnby []int64 `json:"depended_onby"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("chain result not JSON: %v (%s)", err, res.Flatten())
	}
	if len(out.DependsOn) != 1 || out.DependsOn[0] != b {
		t.Fatalf("depends_on = %v, want [%d]", out.DependsOn, b)
	}
}
