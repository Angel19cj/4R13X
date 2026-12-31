package agent

import "testing"

// summary_only must keep the headline counts, operator/planner signals and the
// capped finding_list, drop the unbounded per-node windows and related_tasks,
// and turn the dropped intent windows into counts (plan #16, dashboard lite).
func TestSummarizeOverviewTrimsWindowsKeepsSignals(t *testing.T) {
	full := map[string]any{
		"findings_total":     3,
		"facts":              42,
		"frontier_open":      7,
		"done_intents_total": 100,
		"hints":              []map[string]any{{"id": int64(1), "text": "focus login"}},
		"goals":              []map[string]any{{"id": int64(2), "state": "open", "text": "xss"}},
		"finding_list":       []map[string]any{{"id": int64(9), "summary": "reflected xss"}},
		"unlocked_chains":    []any{"chain-a"},
		// windows that must be dropped (and counted):
		"open_intents":    []map[string]any{{"id": int64(11)}, {"id": int64(12)}},
		"running_intents": []map[string]any{{"id": int64(13)}},
		"recent_facts":    []map[string]any{{"id": int64(20)}},
		"cold_digests":    []any{"d1", "d2", "d3"},
		"related_tasks":   []any{"huge inherited blackboard"},
		"coverage":        map[string]any{"by_type": map[string]any{"endpoint": 500}},
	}

	got := summarizeOverview(full)

	if got["summary_only"] != true {
		t.Error("summary_only flag not set")
	}
	for _, k := range []string{"findings_total", "facts", "frontier_open", "done_intents_total", "hints", "goals", "finding_list", "unlocked_chains"} {
		if _, ok := got[k]; !ok {
			t.Errorf("summary dropped kept key %q", k)
		}
	}
	for _, k := range []string{"open_intents", "running_intents", "recent_facts", "cold_digests", "related_tasks", "coverage"} {
		if _, ok := got[k]; ok {
			t.Errorf("summary kept dropped window %q", k)
		}
	}
	if got["open_intents_count"] != 2 {
		t.Errorf("open_intents_count = %v, want 2", got["open_intents_count"])
	}
	if got["running_intents_count"] != 1 {
		t.Errorf("running_intents_count = %v, want 1", got["running_intents_count"])
	}
}

func TestSliceLen(t *testing.T) {
	cases := []struct {
		in   any
		want int
	}{
		{[]map[string]any{{}, {}}, 2},
		{[]any{1, 2, 3}, 3},
		{nil, 0},
		{"not a slice", 0},
		{42, 0},
	}
	for _, c := range cases {
		if got := sliceLen(c.in); got != c.want {
			t.Errorf("sliceLen(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}
