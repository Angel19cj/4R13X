package intercept

import (
	"testing"

	"github.com/Autumn-27/artex/db"
)

// TestMatchMCPRiskFallback checks that when no explicit intercept rule matches an
// MCP tool call, Match returns the server-side risk classification (default ask)
// instead of no-match — so an unclassified MCP tool is never auto-allowed.
func TestMatchMCPRiskFallback(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		db.SkipPGUnavailable(t, err)
	}
	d, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { d.Close() })

	var id int64
	if err := d.QueryRow(
		`INSERT INTO mcp_servers(name, transport, risk_level) VALUES('artex_gate_deny','stdio','deny') RETURNING id`,
	).Scan(&id); err != nil {
		t.Fatalf("insert server: %v", err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM mcp_servers WHERE id=$1`, id) })

	ic := New(d)
	input := []byte(`{}`)

	// A "deny" server with no explicit rule -> deny decision, matched.
	if dec, ok := ic.Match("mcp__artex_gate_deny__exec", input); !ok || dec.Action != "deny" {
		t.Fatalf("Match(deny server) = (%+v, %v), want action=deny ok=true", dec, ok)
	}
	// An unregistered MCP server is not this gate's concern: the fallback does not
	// fire, so Match returns no-match and the rest of the gate (rules, target
	// pins, judge) decides — exactly as before the risk wiring.
	if dec, ok := ic.Match("mcp__artex_gate_unknown__x", input); ok {
		t.Fatalf("Match(unregistered server) = (%+v, %v), want ok=false", dec, ok)
	}
	// A non-MCP tool with no matching rule still returns no-match (fallback does
	// not fire), leaving the guard's existing behavior untouched.
	if dec, ok := ic.Match("ZZZNoSuchToolForTest", input); ok {
		t.Fatalf("Match(non-mcp, no rule) = (%+v, %v), want ok=false", dec, ok)
	}
}
