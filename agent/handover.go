package agent

import (
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/harness"
)

// Plan item #3: context-saturation handover. When a worker run ends because the
// context window filled up — overflow recovery exhausted (ReasonPromptTooLong) or
// the hard pre-request limit hit (ReasonBlockingLimit) — the intent would
// otherwise just end and the run's momentum is lost: a re-dispatch starts cold.
//
// Instead the worker leaves a structured handover: a hint node anchored to the
// intent that records why the run stopped and what it had already written, so the
// planner re-dispatches with continuity ("resume from the recorded facts/assets,
// and narrow the next intent so it fits the window") rather than re-exploring
// from scratch. Facts, assets and findings the run produced are already persisted
// to the graph; the handover points the next run at them.
//
// On by default; ARTEX_HANDOVER=off disables it.

// isContextSaturationReason reports whether a terminal reason means the run hit
// the context window (as opposed to a turn/time budget, which already wraps up
// and exhausts the intent on purpose).
func isContextSaturationReason(r harness.TerminalReason) bool {
	return r == harness.ReasonPromptTooLong || r == harness.ReasonBlockingLimit
}

func handoverEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_HANDOVER"))) {
	case "off", "0", "false", "no":
		return false
	}
	return true
}

// buildHandoverText renders the handover note the planner reads. It is pure, so
// the wording is unit-testable.
func buildHandoverText(intentSummary string, reason harness.TerminalReason, writes WriteCounts) string {
	why := "the context window filled and overflow recovery was exhausted"
	if reason == harness.ReasonBlockingLimit {
		why = "the request hit the hard context limit before it could be sent"
	}
	summary := strings.TrimSpace(intentSummary)
	if summary == "" {
		summary = "(no summary)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[Context-saturation handover] This intent stopped because %s, not because the work was finished. ", why)
	fmt.Fprintf(&b, "Intent: %s. ", summary)
	if writes.Total() > 0 {
		fmt.Fprintf(&b, "Progress already persisted to the graph before it stopped: %d fact(s), %d asset(s), %d finding(s) — anchored to this intent. ",
			writes.Facts, writes.Assets, writes.Findings)
		b.WriteString("A fresh run should resume from those recorded facts/assets instead of re-exploring, ")
	} else {
		b.WriteString("Nothing was persisted before it stopped. A fresh run should start from a narrower first step, ")
	}
	b.WriteString("and the next intent should be scoped more narrowly (fewer targets / less tool output per turn) so it fits the context window.")
	return b.String()
}

// writeHandover records the handover hint for intent, anchored to it so the
// planner sees it on the next round. Best-effort: a write error is logged, never
// fatal to the run (the terminal reason is returned regardless).
func (w *Worker) writeHandover(ts *db.ExplorationStore, intent *db.Node, reason harness.TerminalReason, writes WriteCounts) {
	if ts == nil || intent == nil {
		return
	}
	payload := map[string]any{
		"text":      buildHandoverText(nodeSummary(intent), reason, writes),
		"handover":  true,
		"reason":    string(reason),
		"intent_id": intent.ID,
	}
	if _, err := ts.AddNode(db.KindHint, payload, 0, "active", "handover", []int64{intent.ID}); err != nil {
		slog.Warn("[handover] failed to record context-saturation handover", "intent", intent.ID, "err", err)
		return
	}
	slog.Info("[handover] recorded context-saturation handover", "intent", intent.ID, "reason", string(reason),
		"facts", writes.Facts, "assets", writes.Assets, "findings", writes.Findings)
}
