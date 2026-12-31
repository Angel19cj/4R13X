package server

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// Plan #7: pipeline mode (opt-in, default OFF). When enabled, workers claim
// intents in phase order — recon before scan before exploit — so a task finishes
// reconnaissance before it starts scanning and scanning before it starts
// exploiting, instead of all phases racing at once. Only the EARLIEST phase that
// still has an active (open or running) intent is claimable; a later phase's
// ready intents are deferred at claim time until the earlier phase fully drains.
//
// Intents with no phase tag, or a tag outside the known order, are never gated —
// so an untagged plan behaves exactly as before and nothing can be stranded by a
// misspelled phase. The allowed phase is derived from the live frontier state and
// is always the minimum active phase, so whenever any known-phase intent is ready
// there is something claimable: the gate can never block every phase at once, and
// a phase opens the moment the previous one has no open/running intent left, so
// the pipeline always advances.
//
// With ARTEX_PIPELINE_MODE unset/false (the default) e.pipeline is false and the
// gate short-circuits before any query, so claimNext does no extra work.

// pipelineOrder ranks the known phases. Lower runs first.
var pipelineOrder = map[string]int{"recon": 0, "scan": 1, "exploit": 2}

// pipelineEnabled reports whether pipeline mode is on. ARTEX_PIPELINE_MODE is
// truthy for 1/true/on/yes (case-insensitive); anything else (including unset) is
// off.
func pipelineEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_PIPELINE_MODE"))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

// intentPhaseRank reads an intent's pipeline phase rank from its payload. known
// is false when the intent has no phase tag or a tag outside pipelineOrder (such
// an intent is never gated).
func intentPhaseRank(intent *db.Node) (rank int, known bool) {
	if intent == nil || len(intent.Payload) == 0 {
		return 0, false
	}
	var p struct {
		Phase string `json:"phase"`
	}
	if json.Unmarshal(intent.Payload, &p) != nil {
		return 0, false
	}
	r, ok := pipelineOrder[strings.ToLower(strings.TrimSpace(p.Phase))]
	return r, ok
}

// pipelineMinActivePhase returns the rank of the earliest pipeline phase that
// still has an active (open/running) intent, or -1 when pipeline mode is off, the
// query fails (fail open — never strand on an error), or no known-phase intent is
// active. Computed once per claimNext so the gate adds at most one query.
func (e *Engine) pipelineMinActivePhase(t *Task) int {
	if !e.pipeline || t == nil || t.Store == nil {
		return -1
	}
	phases, err := t.Store.ActiveIntentPhases()
	if err != nil {
		return -1
	}
	min := -1
	for _, p := range phases {
		if r, ok := pipelineOrder[strings.ToLower(strings.TrimSpace(p))]; ok && (min < 0 || r < min) {
			min = r
		}
	}
	return min
}
