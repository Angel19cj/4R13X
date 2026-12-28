package agent

import (
	"strings"
	"testing"

	"github.com/Autumn-27/norma/harness"
)

// Plan item #3: only context-window reasons trigger a handover, and the note
// records why + what progress was already persisted.

func TestIsContextSaturationReason(t *testing.T) {
	sat := []harness.TerminalReason{harness.ReasonPromptTooLong, harness.ReasonBlockingLimit}
	for _, r := range sat {
		if !isContextSaturationReason(r) {
			t.Errorf("%s should be a context-saturation reason", r)
		}
	}
	notSat := []harness.TerminalReason{
		harness.ReasonMaxTurns, harness.ReasonTimeout, harness.ReasonCompleted,
		harness.ReasonModelError, harness.ReasonHookStopped,
	}
	for _, r := range notSat {
		if isContextSaturationReason(r) {
			t.Errorf("%s must NOT be treated as context saturation", r)
		}
	}
}

func TestBuildHandoverText(t *testing.T) {
	withProgress := buildHandoverText("probe /login for SQLi", harness.ReasonPromptTooLong, WriteCounts{Facts: 2, Assets: 5, Findings: 1})
	for _, want := range []string{"handover", "probe /login for SQLi", "2 fact", "5 asset", "1 finding", "resume", "narrow"} {
		if !strings.Contains(strings.ToLower(withProgress), strings.ToLower(want)) {
			t.Errorf("handover text missing %q:\n%s", want, withProgress)
		}
	}

	hardLimit := buildHandoverText("", harness.ReasonBlockingLimit, WriteCounts{})
	if !strings.Contains(hardLimit, "hard context limit") {
		t.Errorf("blocking-limit reason should be explained: %s", hardLimit)
	}
	if !strings.Contains(strings.ToLower(hardLimit), "nothing was persisted") {
		t.Errorf("zero-progress handover should say nothing was persisted: %s", hardLimit)
	}
}

func TestHandoverEnabledDefaultOn(t *testing.T) {
	t.Setenv("ARTEX_HANDOVER", "")
	if !handoverEnabled() {
		t.Fatal("handover must be on by default")
	}
	for _, off := range []string{"off", "0", "false", "no"} {
		t.Setenv("ARTEX_HANDOVER", off)
		if handoverEnabled() {
			t.Fatalf("ARTEX_HANDOVER=%q must disable handover", off)
		}
	}
}
