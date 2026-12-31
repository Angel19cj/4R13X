package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// A pinned decision is an ordinary hint node, so it is never folded by the
// cold-digest compactor — this is what makes a pin survive context compaction
// (plan #14).
func TestPinnedHintIsNeverFolded(t *testing.T) {
	if foldableKind(db.KindHint) {
		t.Fatal("hints (and therefore pins) must not be foldable — pins must survive compaction")
	}
	// Sanity: facts/intents are the ones that do get folded.
	if !foldableKind(db.KindFact) || !foldableKind(db.KindIntent) {
		t.Fatal("facts and intents are expected to be foldable")
	}
}

// pin_decision stores a durable pinned hint that the overview surfaces as a
// fixed decision (directive="pin", pinned=true) with the legend present.
func TestPinDecisionToolSurfacedInOverview(t *testing.T) {
	s := guardTaskStore(t)
	ts := NewToolSet(s, "planner")

	raw, _ := json.Marshal(map[string]any{
		"text": "Confirmed in scope: admin.example.com. Do NOT touch the /billing flow.",
	})
	res, err := ts.pinDecision().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("pin_decision call: %v", err)
	}
	if !strings.Contains(res.Flatten(), "decision pinned:") {
		t.Fatalf("unexpected pin result: %q", res.Flatten())
	}

	ov := ts.graphOverviewData()
	hints, _ := ov["hints"].([]map[string]any)
	if len(hints) != 1 {
		t.Fatalf("expected 1 hint, got %d (%#v)", len(hints), ov["hints"])
	}
	h := hints[0]
	if h["directive"] != "pin" {
		t.Fatalf("pinned hint must carry directive=pin, got %#v", h["directive"])
	}
	if pinned, _ := h["pinned"].(bool); !pinned {
		t.Fatalf("pinned hint must carry pinned=true, got %#v", h["pinned"])
	}
	if txt, _ := h["text"].(string); !strings.Contains(txt, "admin.example.com") {
		t.Fatalf("pin text not preserved: %#v", h["text"])
	}
	legend, _ := ov["hints_legend"].(string)
	if !strings.Contains(legend, "pin=") {
		t.Fatalf("hints_legend must document the pin directive, got %q", legend)
	}

	// The pin is stored as a KindHint node (so it survives compaction).
	nodes, err := s.ListByKind(db.KindHint, 10)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("expected 1 hint node, got %d err=%v", len(nodes), err)
	}
	var p map[string]any
	_ = json.Unmarshal(nodes[0].Payload, &p)
	if pinned, _ := p["pinned"].(bool); !pinned {
		t.Fatalf("stored hint must have pinned=true, got %#v", p)
	}
}

func TestPinDecisionRejectsEmpty(t *testing.T) {
	s := guardTaskStore(t)
	ts := NewToolSet(s, "planner")
	raw, _ := json.Marshal(map[string]any{"text": "   "})
	res, err := ts.pinDecision().Call(context.Background(), raw, nil)
	if err != nil {
		t.Fatalf("call err: %v", err)
	}
	if !strings.Contains(strings.ToLower(res.Flatten()), "must not be empty") {
		t.Fatalf("expected empty-text error, got %q", res.Flatten())
	}
}
