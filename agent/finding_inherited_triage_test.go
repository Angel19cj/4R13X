package agent

import "testing"

// Plan item #11: the inheritance policy fires only for a candidate that is
// inherited (from a prior related run), dismissed, and an exact fingerprint
// match — never for an active match, a same-task finding, or a different
// fingerprint.
func TestSelectInheritedDismissal(t *testing.T) {
	const fp = "fp:abc123"

	cases := []struct {
		name  string
		cands []fpTriageCandidate
		want  bool
		id    int64
	}{
		{
			name:  "inherited dismissed exact match",
			cands: []fpTriageCandidate{{FindingID: 7, Fingerprint: fp, Status: "false_positive", Inherited: true}},
			want:  true, id: 7,
		},
		{
			name:  "inherited but active -> no inherit (let dedup/normal path handle)",
			cands: []fpTriageCandidate{{FindingID: 7, Fingerprint: fp, Status: "confirmed", Inherited: true}},
			want:  false,
		},
		{
			name:  "dismissed but same-task (not inherited) -> no inherit",
			cands: []fpTriageCandidate{{FindingID: 7, Fingerprint: fp, Status: "ignored", Inherited: false}},
			want:  false,
		},
		{
			name:  "inherited dismissed but different fingerprint -> no match",
			cands: []fpTriageCandidate{{FindingID: 7, Fingerprint: "fp:other", Status: "duplicate", Inherited: true}},
			want:  false,
		},
		{
			name: "picks the first qualifying candidate",
			cands: []fpTriageCandidate{
				{FindingID: 1, Fingerprint: fp, Status: "confirmed", Inherited: true}, // active, skip
				{FindingID: 2, Fingerprint: fp, Status: "duplicate", Inherited: true}, // first qualifying
				{FindingID: 3, Fingerprint: fp, Status: "ignored", Inherited: true},
			},
			want: true, id: 2,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := selectInheritedDismissal(fp, c.cands)
			if ok != c.want {
				t.Fatalf("ok = %v, want %v", ok, c.want)
			}
			if ok && got.FindingID != c.id {
				t.Fatalf("matched finding %d, want %d", got.FindingID, c.id)
			}
		})
	}

	// An empty candidate fingerprint must never match (the finding was not
	// fingerprintable, so inheritance can't be deterministic).
	if _, ok := selectInheritedDismissal("", []fpTriageCandidate{{Fingerprint: "", Status: "ignored", Inherited: true}}); ok {
		t.Fatal("empty candidate fingerprint must not match")
	}
}
