package report

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func findingNode(id int64, name, vulnClass, severity, summary string) *db.Node {
	payload, _ := json.Marshal(map[string]any{
		"name": name, "vulnclass": vulnClass, "severity": severity, "summary": summary,
	})
	return &db.Node{ID: id, Payload: payload}
}

func TestSARIFWellFormed(t *testing.T) {
	in := Input{Findings: []*db.Node{
		findingNode(1, "SQLi in /login", "sqli", "High", "Auth bypass via ' OR 1=1"),
		findingNode(2, "SQLi in /search", "sqli", "High", "second instance"),
		findingNode(3, "Verbose stack trace", "misconfig", "Low", ""),
	}}
	out := SARIF(in)

	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("SARIF is not valid JSON: %v", err)
	}
	if doc["version"] != "2.1.0" {
		t.Errorf("version = %v", doc["version"])
	}
	runs := doc["runs"].([]any)
	run := runs[0].(map[string]any)
	results := run["results"].([]any)
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	rules := run["tool"].(map[string]any)["driver"].(map[string]any)["rules"].([]any)
	if len(rules) != 2 { // two sqli findings collapse to one rule
		t.Errorf("rules = %d, want 2 (deduped)", len(rules))
	}
	first := results[0].(map[string]any)
	if first["level"] != "error" {
		t.Errorf("High should map to error, got %v", first["level"])
	}
}

func TestSARIFExcludesTriagedOut(t *testing.T) {
	q := map[int64]db.FindingQuality{2: {FindingMeta: db.FindingMeta{Status: "false_positive"}}}
	in := Input{
		Findings: []*db.Node{
			findingNode(1, "Real", "sqli", "High", ""),
			findingNode(2, "Bogus", "xss", "High", ""),
		},
		Quality: q,
	}
	out := SARIF(in)
	if strings.Contains(out, "Bogus") {
		t.Error("a false-positive finding must not appear in SARIF")
	}
	if !strings.Contains(out, "Real") {
		t.Error("the confirmed finding must appear")
	}
}

func TestGateFailOn(t *testing.T) {
	in := Input{Findings: []*db.Node{
		findingNode(1, "a", "sqli", "High", ""),
		findingNode(2, "b", "misconfig", "Low", ""),
	}}
	if g := Gate(in, "high"); !g.Fail {
		t.Error("fail_on=high with a High finding should fail the gate")
	}
	if g := Gate(in, "critical"); g.Fail {
		t.Error("fail_on=critical with no Critical finding should pass")
	}
	g := Gate(in, "high")
	if g.Total != 2 || g.Counts["High"] != 1 || g.Counts["Low"] != 1 {
		t.Errorf("counts wrong: %+v", g)
	}
	if g.MaxSeverity != "High" {
		t.Errorf("max severity = %q", g.MaxSeverity)
	}
	if Gate(in, "").Fail {
		t.Error("empty fail_on must never fail the gate")
	}
}

func TestSeverityMeetsThreshold(t *testing.T) {
	if !SeverityMeetsThreshold("Critical", "high") {
		t.Error("Critical meets high")
	}
	if SeverityMeetsThreshold("Medium", "high") {
		t.Error("Medium does not meet high")
	}
	if SeverityMeetsThreshold("High", "info") {
		t.Error("an unrecognized threshold must never trip")
	}
}
