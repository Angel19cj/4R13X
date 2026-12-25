package server

import "testing"

// The embedded MCP catalog must parse and every entry must be well-formed:
// a name, a known transport with the field that transport needs, and a
// suggested risk level of "ask" or "deny" — never "allow" and never empty, so
// adding from the catalog can never pre-authorize a server (the edition's
// governance guarantee).
func TestMCPCatalogWellFormed(t *testing.T) {
	c, err := mcpCatalog()
	if err != nil {
		t.Fatalf("catalog does not parse: %v", err)
	}
	if len(c) == 0 {
		t.Fatal("catalog is empty")
	}
	seen := map[string]bool{}
	for i, e := range c {
		if e.Name == "" {
			t.Errorf("entry %d: empty name", i)
		}
		if seen[e.Name] {
			t.Errorf("entry %d: duplicate name %q", i, e.Name)
		}
		seen[e.Name] = true
		switch e.Transport {
		case "stdio":
			if e.Command == "" {
				t.Errorf("%s: stdio entry has no command", e.Name)
			}
		case "http":
			if e.URL == "" {
				t.Errorf("%s: http entry has no url", e.Name)
			}
		default:
			t.Errorf("%s: unknown transport %q", e.Name, e.Transport)
		}
		if e.SuggestedRiskLevel != "ask" && e.SuggestedRiskLevel != "deny" {
			t.Errorf("%s: suggested_risk_level %q must be ask or deny (never allow/empty)", e.Name, e.SuggestedRiskLevel)
		}
		if e.Description == "" {
			t.Errorf("%s: empty description", e.Name)
		}
	}
}
