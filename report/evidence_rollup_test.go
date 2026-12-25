package report

import (
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// The summary must split confirmed findings by proof strength: those in a
// "verified" state are evidence-backed, the rest are reported but not
// independently confirmed. This is the report-level "evidence-backed vs
// possible" view, rolled up from the same per-finding verification state the
// detail section already renders.
func TestMarkdownEvidenceRollup(t *testing.T) {
	rows := map[int64]db.FindingQuality{
		1: {FindingMeta: db.FindingMeta{ID: 1, Status: db.FindingConfirmed}, VerificationStatus: db.VerificationVerified},
		2: {FindingMeta: db.FindingMeta{ID: 2, Status: db.FindingConfirmed}, VerificationStatus: db.VerificationVerified},
		3: {FindingMeta: db.FindingMeta{ID: 3, Status: db.FindingPending}, VerificationStatus: db.VerificationUnverified},
	}
	md := Markdown(Input{
		Title:       "t",
		GeneratedAt: time.Unix(0, 0),
		Findings:    []*db.Node{reportNode(1, "high", "a"), reportNode(2, "medium", "b"), reportNode(3, "low", "c")},
		Quality:     rows,
	})
	for _, want := range []string{
		"**Evidence-backed** (independently verified): **2**",
		"**Reported, not yet verified**: **1**",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in\n%s", want, md)
		}
	}
}

// With no findings the roll-up line must not appear (nothing to split), so an
// empty report does not claim "0 evidence-backed".
func TestMarkdownEvidenceRollupAbsentWhenNoFindings(t *testing.T) {
	md := Markdown(Input{Title: "t", GeneratedAt: time.Unix(0, 0)})
	if strings.Contains(md, "Evidence-backed") {
		t.Errorf("roll-up printed with no findings\n%s", md)
	}
}
