package agent

import (
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// compactIntents surfaces the typed stop_reason (blocked_reason column) so the
// planner sees why a direction stopped, and omits it on normally-done intents
// (plan #3).
func TestCompactIntentsSurfacesStopReason(t *testing.T) {
	nodes := []*db.Node{
		{ID: 1, Kind: db.KindIntent, State: "exhausted", BlockedReason: db.IntentStopTurnCap, Payload: json.RawMessage(`{"summary":"fuzz login"}`)},
		{ID: 2, Kind: db.KindIntent, State: "blocked", BlockedReason: db.IntentBlockedLLMQuota, Payload: json.RawMessage(`{"summary":"enumerate api"}`)},
		{ID: 3, Kind: db.KindIntent, State: "done", Payload: json.RawMessage(`{"summary":"probe headers"}`)},
	}
	out := compactIntents(nodes, nil, nil)
	if len(out) != 3 {
		t.Fatalf("want 3 intents, got %d", len(out))
	}
	if out[0]["stop_reason"] != db.IntentStopTurnCap {
		t.Errorf("intent 1 stop_reason = %v, want %q", out[0]["stop_reason"], db.IntentStopTurnCap)
	}
	if out[1]["stop_reason"] != db.IntentBlockedLLMQuota {
		t.Errorf("intent 2 stop_reason = %v, want %q", out[1]["stop_reason"], db.IntentBlockedLLMQuota)
	}
	if _, ok := out[2]["stop_reason"]; ok {
		t.Errorf("done intent must not carry stop_reason, got %v", out[2]["stop_reason"])
	}
}
