package server

import (
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestPipelineEnabledParsing(t *testing.T) {
	cases := map[string]bool{"": false, "0": false, "false": false, "off": false,
		"1": true, "true": true, "on": true, "garbage": false}
	for v, want := range cases {
		t.Setenv("ARTEX_PIPELINE_MODE", v)
		if got := pipelineEnabled(); got != want {
			t.Errorf("pipelineEnabled(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestIntentPhaseRank(t *testing.T) {
	mk := func(phase string) *db.Node {
		var payload []byte
		if phase == "<none>" {
			payload = []byte(`{"summary":"x"}`)
		} else {
			payload, _ = json.Marshal(map[string]any{"summary": "x", "phase": phase})
		}
		return &db.Node{Payload: payload}
	}
	rank, known := intentPhaseRank(mk("recon"))
	if !known || rank != 0 {
		t.Fatalf("recon: rank=%d known=%v", rank, known)
	}
	rank, known = intentPhaseRank(mk("EXPLOIT"))
	if !known || rank != 2 {
		t.Fatalf("exploit (case-insensitive): rank=%d known=%v", rank, known)
	}
	if _, known := intentPhaseRank(mk("<none>")); known {
		t.Fatal("untagged intent must be unknown (never gated)")
	}
	if _, known := intentPhaseRank(mk("lateral-movement")); known {
		t.Fatal("unknown phase must be unknown (never gated)")
	}
	if _, known := intentPhaseRank(nil); known {
		t.Fatal("nil intent must be unknown")
	}
}

// With pipeline mode off, pipelineMinActivePhase is inert regardless of state.
func TestPipelineMinActivePhaseDisabled(t *testing.T) {
	t.Setenv("ARTEX_PIPELINE_MODE", "")
	e := NewEngine(nil)
	if e.pipeline {
		t.Fatal("pipeline must be off")
	}
	if got := e.pipelineMinActivePhase(&Task{}); got != -1 {
		t.Fatalf("disabled pipelineMinActivePhase = %d, want -1", got)
	}
}
