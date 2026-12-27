package report

import (
	"strings"

	"github.com/Autumn-27/artex/db"
)

// Gap #2 (CI gate): decide, without a human in the loop, whether a scan's
// confirmed findings should fail a pipeline. The threshold is a severity; a
// finding at or above it fails the gate. This is the headless substitute for
// the HITL approval — paired with scope + deny-list + budgets in the workflow.

// SeverityMeetsThreshold reports whether a finding of severity `have` is at
// least as severe as `want`. An unrecognized `want` (empty, "info", junk) means
// "never fail the gate"; an unrecognized `have` is treated as below Low.
func SeverityMeetsThreshold(have, want string) bool {
	if severityRank(want) >= len(severities) {
		return false
	}
	return severityRank(have) <= severityRank(want)
}

// GateResult summarizes a headless scan for a CI gate.
type GateResult struct {
	// Fail is true when at least one confirmed finding meets the threshold.
	Fail bool `json:"fail"`
	// FailOn echoes the threshold applied ("" when no gate was requested).
	FailOn string `json:"fail_on,omitempty"`
	// Counts is the number of confirmed findings per canonical severity, plus
	// "Other" for anything unlabeled; triaged-out findings are excluded.
	Counts map[string]int `json:"counts"`
	// Total is the number of confirmed findings counted.
	Total int `json:"total"`
	// MaxSeverity is the most severe canonical label present ("" when none).
	MaxSeverity string `json:"max_severity,omitempty"`
}

// Gate applies the same confirmed-findings view as the report (triaged-out
// findings excluded) and evaluates the fail-on threshold. An empty or
// unrecognized failOn produces counts with Fail=false.
func Gate(in Input, failOn string) GateResult {
	res := GateResult{FailOn: strings.TrimSpace(failOn), Counts: map[string]int{}}
	bestRank := len(severities)
	for _, n := range in.Findings {
		v := parseFinding(n)
		if row, ok := in.Quality[n.ID]; ok && strings.TrimSpace(row.Status) != "" {
			v.Status = row.Status
		}
		if db.FindingStatusInvalidatesGoal(v.Status) {
			continue
		}
		res.Total++
		rank := severityRank(v.Severity)
		if rank < len(severities) {
			res.Counts[severities[rank]]++
		} else {
			res.Counts["Other"]++
		}
		if rank < bestRank {
			bestRank = rank
		}
		if SeverityMeetsThreshold(v.Severity, failOn) {
			res.Fail = true
		}
	}
	if bestRank < len(severities) {
		res.MaxSeverity = severities[bestRank]
	}
	return res
}
