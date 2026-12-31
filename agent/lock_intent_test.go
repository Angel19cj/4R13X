package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// lock_intent locks an intent; kill_work then refuses it; unlocking re-allows the
// kill. Exercises the real tool handlers + store (plan #17).
func TestLockIntentProtectsFromKill(t *testing.T) {
	s := guardTaskStore(t)
	ts := NewToolSet(s, "planner")

	intentID, err := s.AddIntent(map[string]any{"summary": "exact PoC: curl -X PUT /admin/promote"}, 8, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}

	// Record whether killWork was invoked, so we can assert it is NOT called while locked.
	var killed []int64
	ts.killWork = func(id int64) error { killed = append(killed, id); return nil }

	// Lock it.
	lraw, _ := json.Marshal(map[string]any{"intent_id": intentID})
	lres, err := ts.lockIntent().Call(context.Background(), lraw, nil)
	if err != nil {
		t.Fatalf("lock_intent: %v", err)
	}
	if !strings.Contains(lres.Flatten(), "locked") {
		t.Fatalf("unexpected lock result: %q", lres.Flatten())
	}

	// kill_work must refuse.
	kraw, _ := json.Marshal(map[string]any{"intent_id": intentID})
	kres, err := ts.killWorkTool().Call(context.Background(), kraw, nil)
	if err != nil {
		t.Fatalf("kill_work: %v", err)
	}
	if !strings.Contains(strings.ToLower(kres.Flatten()), "locked") {
		t.Fatalf("kill_work must refuse a locked intent, got %q", kres.Flatten())
	}
	if len(killed) != 0 {
		t.Fatalf("killWork must not have been invoked for a locked intent, got %v", killed)
	}

	// Unlock, then kill_work proceeds.
	uraw, _ := json.Marshal(map[string]any{"intent_id": intentID, "locked": false})
	if _, err := ts.lockIntent().Call(context.Background(), uraw, nil); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if _, err := ts.killWorkTool().Call(context.Background(), kraw, nil); err != nil {
		t.Fatalf("kill_work after unlock: %v", err)
	}
	if len(killed) != 1 || killed[0] != intentID {
		t.Fatalf("killWork should have run once for #%d after unlock, got %v", intentID, killed)
	}
}

// A locked intent surfaces locked=true in the planner overview projection.
func TestLockedIntentSurfacedInOverview(t *testing.T) {
	s := guardTaskStore(t)
	id, err := s.AddIntent(map[string]any{"summary": "poc"}, 8, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SetIntentLocked(id, true); err != nil || !ok {
		t.Fatalf("SetIntentLocked: ok=%v err=%v", ok, err)
	}
	node, err := s.GetNode(id)
	if err != nil {
		t.Fatal(err)
	}
	m := compactIntents([]*db.Node{node}, nil, nil)
	if len(m) != 1 || m[0]["locked"] != true {
		t.Fatalf("overview must mark the intent locked, got %#v", m)
	}

	// Unlock clears it.
	if ok, err := s.SetIntentLocked(id, false); err != nil || !ok {
		t.Fatalf("unlock: ok=%v err=%v", ok, err)
	}
	node, _ = s.GetNode(id)
	m = compactIntents([]*db.Node{node}, nil, nil)
	if _, present := m[0]["locked"]; present {
		t.Fatalf("unlocked intent must not carry locked, got %#v", m[0])
	}
}
