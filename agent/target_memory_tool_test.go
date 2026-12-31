package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// remember_target then recall_target round-trips through the tool handlers and
// the global target-memory store (plan #8).
func TestTargetMemoryToolsRoundTripPG(t *testing.T) {
	d := testDB(t)
	t.Cleanup(func() { _ = d.Close() })

	ts := &ToolSet{worker: "worker", taskID: 123}
	ts.SetAssetStore(d.Assets(), d.Companies())

	host := fmt.Sprintf("tmtool-%d.example.com", time.Now().UnixNano())

	// remember
	raw, _ := json.Marshal(map[string]any{
		"host": host, "key": "tech_stack",
		"value": map[string]any{"server": "nginx/1.18"}, "confidence": 0.8,
	})
	res, err := ts.rememberTarget().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("remember_target call: %v", err)
	}
	var rem map[string]any
	if err := json.Unmarshal([]byte(res.Flatten()), &rem); err != nil {
		t.Fatalf("remember result not JSON: %v (%s)", err, res.Flatten())
	}
	if rem["host"] != host || rem["key"] != "tech_stack" {
		t.Fatalf("remember echoed wrong fields: %v", rem)
	}

	// recall single key
	raw2, _ := json.Marshal(map[string]any{"host": host, "key": "tech_stack"})
	res2, err := ts.recallTarget().Call(context.Background(), raw2, nil)
	if err != nil {
		t.Fatalf("recall_target call: %v", err)
	}
	var rc map[string]any
	if err := json.Unmarshal([]byte(res2.Flatten()), &rc); err != nil {
		t.Fatalf("recall result not JSON: %v (%s)", err, res2.Flatten())
	}
	if rc["found"] != true {
		t.Fatalf("recall should find the fact: %v", rc)
	}

	// recall all (no key)
	raw3, _ := json.Marshal(map[string]any{"host": host})
	res3, _ := ts.recallTarget().Call(context.Background(), raw3, nil)
	var rc3 map[string]any
	_ = json.Unmarshal([]byte(res3.Flatten()), &rc3)
	if cnt, _ := rc3["count"].(float64); cnt != 1 {
		t.Fatalf("recall-all count=%v want 1: %v", rc3["count"], rc3)
	}

	// Verify it actually landed in the store with the task id as source.
	e, err := d.LookupTargetMemory(host, "tech_stack")
	if err != nil || e == nil {
		t.Fatalf("store lookup: entry=%v err=%v", e, err)
	}
	if e.SourceTaskID != 123 {
		t.Fatalf("source_task_id=%d want 123", e.SourceTaskID)
	}
}

// Without an asset store the tools report unavailable instead of panicking.
func TestTargetMemoryToolsUnavailable(t *testing.T) {
	ts := &ToolSet{worker: "worker"}
	raw, _ := json.Marshal(map[string]any{"host": "x", "key": "y", "value": 1})
	res, err := ts.rememberTarget().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("call err: %v", err)
	}
	if got := res.Flatten(); got == "" {
		t.Fatal("expected an unavailable message")
	}
	_ = db.ErrTargetMemoryInvalid
}
