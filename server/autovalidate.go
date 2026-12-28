package server

import (
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// Plan item #5: independent validation. When a finding is registered, an
// independent agent (the existing vulnerability-retest agent, in a fresh
// conversation + sandbox) re-runs the PoC from the attached evidence and records
// a verdict (reproduced / fixed / inconclusive) — a second set of eyes before a
// finding is trusted, instead of the reporting agent grading its own work.
//
// It reuses the retest machinery (CreateFindingRetest + runConversation): the
// same path the manual "Retest" button drives, started automatically for new
// findings. Off by default (ARTEX_AUTO_VALIDATE=on); it spends extra LLM +
// sandbox, and it is fail-open — if the retest agent is not configured it logs
// and skips, registering the finding exactly as before.

const schedKeyLastAutoValidate = "last_autovalidate_id"

func severityRankAV(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

// autoValidateQualifies reports whether a finding's severity meets the minimum
// configured for auto-validation.
func autoValidateQualifies(severity, minSeverity string) bool {
	return severityRankAV(severity) >= severityRankAV(minSeverity)
}

// autoValidateEnabled reads ARTEX_AUTO_VALIDATE (on/1/true/yes). Off by default.
func autoValidateEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_AUTO_VALIDATE"))) {
	case "on", "1", "true", "yes":
		return true
	}
	return false
}

// autoValidateMinSeverity reads ARTEX_AUTO_VALIDATE_MIN_SEVERITY (default high):
// only findings at or above it are independently validated, since each spends an
// extra agent run.
func autoValidateMinSeverity() string {
	if s := strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_AUTO_VALIDATE_MIN_SEVERITY"))); s != "" {
		return s
	}
	return "high"
}

// autoValidateFindings runs each scheduler tick: for new findings past its own
// watermark, start an independent validation when enabled and the finding meets
// the severity bar. The watermark advances whether or not auto-validation is on,
// so enabling it mid-run validates only findings from then on (no backlog
// replay) — the same discipline the trigger scans use.
func (sc *Scheduler) autoValidateFindings() {
	last, _ := strconv.ParseInt(sc.mustState(schedKeyLastAutoValidate), 10, 64)
	events, err := sc.pg.NewFindingsSince(last)
	if err != nil || len(events) == 0 {
		return
	}
	maxID := last
	for _, e := range events {
		if e.NodeID > maxID {
			maxID = e.NodeID
		}
		if !sc.autoValidate || !autoValidateQualifies(e.Severity, sc.autoValidateMinSev) {
			continue
		}
		fid, err := sc.pg.FindingIDForNode(e.NodeID)
		if err != nil || fid <= 0 {
			continue
		}
		go sc.s.launchFindingValidation(fid) // never block the tick; CreateFindingRetest dedups
	}
	_ = sc.pg.SetSchedState(schedKeyLastAutoValidate, strconv.FormatInt(maxID, 10))
}

// launchFindingValidation starts an independent retest for one finding, mirroring
// the manual startFindingRetest handler's preconditions. Fail-open: any missing
// precondition logs and returns, leaving the finding as registered.
func (s *Server) launchFindingValidation(findingID int64) {
	pg := s.m.pg
	if pg == nil || s.ctx == nil || s.ctx.Err() != nil {
		return
	}
	f, err := pg.GetFinding(findingID)
	if err != nil || f == nil {
		return
	}
	a, err := pg.GetAgentByKey(db.FindingRetestAgentKey)
	if err != nil || a == nil || !a.Enabled {
		log.Printf("[auto-validate] finding %d: retest agent not configured/enabled; skipping", findingID)
		return
	}
	for _, key := range []string{"get_finding_retest_context", "record_finding_retest_result"} {
		t, err := pg.GetTool(key)
		if err != nil || t == nil || !t.Enabled || !slices.Contains(t.Agents, a.Key) {
			log.Printf("[auto-validate] finding %d: tool %q not bound to the retest agent; skipping", findingID, key)
			return
		}
	}
	if s.resolveChatAgent(&db.Conversation{AgentKey: a.Key}) == nil {
		log.Printf("[auto-validate] finding %d: retest agent has no runnable LLM; skipping", findingID)
		return
	}
	retest, conv, created, err := pg.CreateFindingRetest(s.ctx, findingID,
		"auto-validation (plan #5): independent re-run of this finding's PoC from its evidence")
	if err != nil || !created || conv == nil || retest == nil {
		return // error, or a retest already pending/running (CreateFindingRetest dedups)
	}
	busyKey := s.convBusyKey(conv.ID)
	s.chatMu.Lock()
	s.chatBusy[busyKey] = true
	s.chatMu.Unlock()
	log.Printf("[auto-validate] finding %d: launched independent validation (retest conversation %d)", findingID, conv.ID)
	s.runConversation(conv, retest.InitialMessage(), busyKey)
}
