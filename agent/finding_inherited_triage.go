package agent

import (
	"encoding/json"
	"log/slog"
	"sort"

	"github.com/Autumn-27/artex/db"
)

// Plan item #11: when a run resumes against a target a prior related run already
// covered (its findings inherited through source_task_ids / task relations),
// carry that run's triage forward. If a new finding is a deterministic
// fingerprint match for one a prior run DISMISSED (false_positive / duplicate /
// ignored), it is not registered or re-triaged again — the operator's earlier
// ruling stands. force_register overrides, exactly like the duplicate path.
//
// This is the dismissed-match mirror of fingerprintDuplicate (which matches only
// ACTIVE findings): same deterministic fingerprint, opposite status filter, and
// scoped to inherited (other-task) findings so it speaks only to prior runs.

type findingInheritedTriage struct {
	FindingID    int64
	NodeID       int64
	SourceTaskID int64
	Status       string
	Fingerprint  string
}

// fpTriageCandidate is one already-registered finding reduced to what the
// inheritance policy needs: its fingerprint, disposition, whether it came from
// another (source/related) task, and ids for the caller's message.
type fpTriageCandidate struct {
	FindingID    int64
	NodeID       int64
	SourceTaskID int64
	Fingerprint  string
	Status       string
	Inherited    bool
}

// selectInheritedDismissal is the pure policy: the first candidate that is
// inherited, dismissed, and an exact fingerprint match. Deterministic for a
// fixed candidate order; an empty candidate fingerprint never matches.
func selectInheritedDismissal(candFP string, cands []fpTriageCandidate) (fpTriageCandidate, bool) {
	if candFP == "" {
		return fpTriageCandidate{}, false
	}
	for _, c := range cands {
		if c.Inherited && c.Fingerprint == candFP && isDismissedFindingStatus(c.Status) {
			return c, true
		}
	}
	return fpTriageCandidate{}, false
}

// fingerprintInheritedTriage returns a dismissed prior-run finding whose
// deterministic fingerprint equals the candidate's, or ok=false. It reads the
// lineage pool (own task + its direct source/related tasks via
// ListByKindWithSources) and keeps only inherited nodes, so it never inherits a
// disposition from an unrelated concurrent task.
func (t *ToolSet) fingerprintInheritedTriage(in db.RecordFindingInput) (findingInheritedTriage, bool) {
	if t.ts == nil {
		return findingInheritedTriage{}, false
	}
	candFP := FindingFingerprint(in)
	if candFP == "" {
		return findingInheritedTriage{}, false
	}
	nodes, err := t.ts.ListByKindWithSources(db.KindFinding, 500)
	if err != nil {
		slog.Warn("[triage] inherited-triage lookup skipped: list findings failed", "err", err)
		return findingInheritedTriage{}, false
	}
	// Keep only findings inherited from another (source/related) task.
	inherited := nodes[:0]
	for _, n := range nodes {
		if n != nil && n.Inherited {
			inherited = append(inherited, n)
		}
	}
	if len(inherited) == 0 {
		return findingInheritedTriage{}, false
	}
	if err := t.ts.PopulateFindingTrafficIDs(inherited); err != nil {
		slog.Warn("[triage] inherited-triage lookup skipped: populate finding ids failed", "err", err)
		return findingInheritedTriage{}, false
	}
	findingIDs := make([]int64, 0, len(inherited))
	for _, n := range inherited {
		if n.FindingID > 0 {
			findingIDs = append(findingIDs, n.FindingID)
		}
	}
	if len(findingIDs) == 0 {
		return findingInheritedTriage{}, false
	}
	meta, err := t.ts.FindingDedupMetadata(findingIDs)
	if err != nil {
		slog.Warn("[triage] inherited-triage lookup skipped: load finding metadata failed", "err", err)
		return findingInheritedTriage{}, false
	}
	// Newest first, for a deterministic pick.
	sort.SliceStable(inherited, func(i, j int) bool { return inherited[i].ID > inherited[j].ID })
	cands := make([]fpTriageCandidate, 0, len(inherited))
	for _, n := range inherited {
		if n.FindingID <= 0 {
			continue
		}
		m := meta[n.FindingID]
		var payload struct {
			VulnClass string `json:"vulnclass"`
			Name      string `json:"name"`
			Summary   string `json:"summary"`
			Status    string `json:"status"`
			Evidence  struct {
				PoC string `json:"poc"`
			} `json:"evidence"`
		}
		if json.Unmarshal(n.Payload, &payload) != nil {
			continue
		}
		status := m.Status
		if status == "" {
			status = payload.Status
		}
		fp := FindingFingerprint(db.RecordFindingInput{
			VulnClass: payload.VulnClass,
			Name:      payload.Name,
			Summary:   payload.Summary,
			Evidence:  payload.Evidence.PoC,
			AssetIDs:  m.AssetIDs,
		})
		cands = append(cands, fpTriageCandidate{
			FindingID:    n.FindingID,
			NodeID:       n.ID,
			SourceTaskID: n.SourceTaskID,
			Fingerprint:  fp,
			Status:       status,
			Inherited:    true,
		})
	}
	sel, ok := selectInheritedDismissal(candFP, cands)
	if !ok {
		return findingInheritedTriage{}, false
	}
	slog.Info("[triage] inherited dismissal matched a prior run's finding",
		"finding_id", sel.FindingID, "node_id", sel.NodeID, "source_task_id", sel.SourceTaskID,
		"status", sel.Status, "fingerprint", candFP)
	return findingInheritedTriage{
		FindingID:    sel.FindingID,
		NodeID:       sel.NodeID,
		SourceTaskID: sel.SourceTaskID,
		Status:       sel.Status,
		Fingerprint:  candFP,
	}, true
}
