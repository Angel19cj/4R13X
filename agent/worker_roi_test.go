package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// worker_roi aggregates per-worker output (findings/facts by origin). Two workers
// with different output must appear as distinct ROI lines.
func TestWorkerROIAggregatesOutput(t *testing.T) {
	s := guardTaskStore(t)

	// work#1 produces 2 facts + 1 finding; work#2 produces 1 fact.
	if _, err := s.AddNode(db.KindFact, map[string]any{"summary": "f1"}, 0, "confirmed", "work#1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddNode(db.KindFact, map[string]any{"summary": "f2"}, 0, "confirmed", "work#1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddNode(db.KindFinding, map[string]any{"summary": "vuln", "severity": "high"}, 0, "confirmed", "work#1", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddNode(db.KindFact, map[string]any{"summary": "f3"}, 0, "confirmed", "work#2", nil); err != nil {
		t.Fatal(err)
	}

	stats, err := s.WorkerROI()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]db.WorkerROIStat{}
	for _, r := range stats {
		got[r.Worker] = r
	}
	if w := got["work#1"]; w.Facts != 2 || w.Findings != 1 {
		t.Fatalf("work#1 ROI wrong: %+v", w)
	}
	if w := got["work#2"]; w.Facts != 1 || w.Findings != 0 {
		t.Fatalf("work#2 ROI wrong: %+v", w)
	}

	// Through the tool handler.
	res, err := NewToolSet(s, "mainagent").workerROI().Call(context.Background(), []byte(`{}`), nil)
	if err != nil {
		t.Fatalf("worker_roi tool: %v", err)
	}
	var out struct {
		Count   int                `json:"count"`
		Workers []db.WorkerROIStat `json:"workers"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("worker_roi result not JSON: %v (%s)", err, res.Flatten())
	}
	if out.Count < 2 {
		t.Fatalf("expected at least 2 workers, got %d (%s)", out.Count, res.Flatten())
	}
}
