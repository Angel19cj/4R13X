package db

import "testing"

// TestMCPRiskForTool covers the server-side risk resolution the intercept gate
// relies on: per-tool override → server risk_level → "ask", with "ask" as the
// fail-safe for an unknown server and ok=false for a non-MCP tool name.
func TestMCPRiskForTool(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { d.Close() })

	mk := func(name string, risk any) int64 {
		t.Helper()
		var id int64
		if err := d.QueryRow(
			`INSERT INTO mcp_servers(name, transport, risk_level) VALUES($1,'stdio',$2) RETURNING id`,
			name, risk,
		).Scan(&id); err != nil {
			t.Fatalf("insert server %s: %v", name, err)
		}
		t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM mcp_servers WHERE id=$1`, id) }) // cascades to mcp_tools_cache
		return id
	}

	mk("artex_test_ask", nil) // NULL risk_level -> resolves to ask
	allowID := mk("artex_test_allow", "allow")
	mk("artex_test_deny", "deny")
	// Per-tool override: one tool of the allow server is denied.
	if _, err := d.Exec(`INSERT INTO mcp_tools_cache(server_id, tool_name, risk_level) VALUES($1,'danger','deny')`, allowID); err != nil {
		t.Fatalf("insert tool override: %v", err)
	}

	cases := []struct {
		name       string
		wantAction string
		wantOK     bool
	}{
		{"Bash", "", false},                             // not an MCP tool name
		{"mcp__artex_test_ask__anything", "ask", true},  // NULL server -> ask
		{"mcp__artex_test_allow__safe", "allow", true},  // server allow, tool not overridden
		{"mcp__artex_test_allow__danger", "deny", true}, // per-tool override wins over server
		{"mcp__artex_test_deny__x", "deny", true},       // server deny
		{"mcp__no_such_server__x", "ask", true},         // unknown server, still MCP -> ask (fail safe)
	}
	for _, c := range cases {
		got, ok := d.MCPRiskForTool(c.name)
		if got != c.wantAction || ok != c.wantOK {
			t.Errorf("MCPRiskForTool(%q) = (%q, %v), want (%q, %v)", c.name, got, ok, c.wantAction, c.wantOK)
		}
	}
}

// TestSaveMCPRiskLevelRoundTrip checks the write path the management API uses:
// SaveMCP persists risk_level, ListMCP reads it back, the gate resolver reflects
// it, and clearing it to "" stores NULL (resolver falls back to "ask").
func TestSaveMCPRiskLevelRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { d.Close() })

	id, err := d.SaveMCP(&MCPServer{Name: "artex_save_allow", Transport: "stdio", Command: "/bin/true", Enabled: true, RiskLevel: "allow"})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	t.Cleanup(func() { _ = d.DeleteMCP(id) })

	servers, err := d.ListMCP()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	got, found := "", false
	for _, s := range servers {
		if s.ID == id {
			got, found = s.RiskLevel, true
		}
	}
	if !found {
		t.Fatal("saved server not returned by ListMCP")
	}
	if got != "allow" {
		t.Errorf("ListMCP RiskLevel = %q, want allow", got)
	}
	if a, ok := d.MCPRiskForTool("mcp__artex_save_allow__x"); !ok || a != "allow" {
		t.Errorf("MCPRiskForTool after save = (%q, %v), want (allow, true)", a, ok)
	}

	// Clearing to "" must store NULL, so the resolver falls back to the safe ask.
	if _, err := d.SaveMCP(&MCPServer{ID: id, Name: "artex_save_allow", Transport: "stdio", Command: "/bin/true", Enabled: true, RiskLevel: ""}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if a, ok := d.MCPRiskForTool("mcp__artex_save_allow__x"); !ok || a != "ask" {
		t.Errorf("MCPRiskForTool after clear = (%q, %v), want (ask, true)", a, ok)
	}
}
