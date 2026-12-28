package agent

import "testing"

// Plan item #4: role→profile tiering over a configured chain. The policy routes
// strong roles (planner) to the costliest priced profile and volume roles
// (worker) to the cheapest, never inventing a provider and staying a no-op for a
// single-profile chain or an all-unpriced chain.

func TestSelectProfileForRoleTiers(t *testing.T) {
	chain := []RoleProfile{
		{ID: 10, Model: "deepseek/deepseek-v4-flash"}, // cheap
		{ID: 11, Model: "claude-opus-4-8"},            // expensive
		{ID: 12, Model: "gpt-4o"},                     // mid
	}

	planner, ok := SelectProfileForRole("planner", chain)
	if !ok || planner != 11 {
		t.Fatalf("planner (strong) should pick the costliest profile 11 (opus), got id=%d ok=%v", planner, ok)
	}
	worker, ok := SelectProfileForRole("worker", chain)
	if !ok || worker != 10 {
		t.Fatalf("worker (volume) should pick the cheapest profile 10 (deepseek), got id=%d ok=%v", worker, ok)
	}
}

func TestSelectProfileForRoleNoopCases(t *testing.T) {
	// Single-profile chain: nothing to tier.
	if _, ok := SelectProfileForRole("planner", []RoleProfile{{ID: 1, Model: "claude-opus-4-8"}}); ok {
		t.Fatal("a single-profile chain must return ok=false")
	}
	// All unpriced: SelectModelForRole returns models[0]; the earliest candidate wins deterministically.
	id, ok := SelectProfileForRole("worker", []RoleProfile{
		{ID: 5, Model: "mystery-a"}, {ID: 6, Model: "mystery-b"},
	})
	if !ok || id != 5 {
		t.Fatalf("all-unpriced chain must fall back to the first candidate (id=5), got id=%d ok=%v", id, ok)
	}
}

func TestRoleTieringEnabledFlag(t *testing.T) {
	for _, on := range []string{"1", "true", "on", "YES"} {
		t.Setenv("ARTEX_LLM_ROLE_TIERING", on)
		if !RoleTieringEnabled() {
			t.Fatalf("value %q should enable tiering", on)
		}
	}
	for _, off := range []string{"", "0", "false", "off", "nope"} {
		t.Setenv("ARTEX_LLM_ROLE_TIERING", off)
		if RoleTieringEnabled() {
			t.Fatalf("value %q should leave tiering off (default)", off)
		}
	}
}
