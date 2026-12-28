package agent

import "testing"

func TestSelectModelForRole(t *testing.T) {
	models := []string{"claude-opus-4-8", "deepseek-chat", "gpt-4o-mini"}

	// Strong role → the most expensive (opus).
	if got := SelectModelForRole("planner", models); got != "claude-opus-4-8" {
		t.Errorf("planner got %q, want claude-opus-4-8", got)
	}
	// Volume role → the cheapest (gpt-4o-mini blended 0.375 < deepseek 0.685).
	if got := SelectModelForRole("worker", models); got != "gpt-4o-mini" {
		t.Errorf("worker got %q, want gpt-4o-mini", got)
	}
}

func TestSelectModelForRoleUnpriced(t *testing.T) {
	// No candidate priced → keep the operator's first choice.
	models := []string{"local-model-a", "local-model-b"}
	if got := SelectModelForRole("worker", models); got != "local-model-a" {
		t.Errorf("got %q, want the first candidate", got)
	}
	if SelectModelForRole("worker", nil) != "" {
		t.Error("empty list → empty string")
	}
}

func TestRoleWantsStrongModel(t *testing.T) {
	if !RoleWantsStrongModel("Planner") {
		t.Error("planner is a strong role")
	}
	if RoleWantsStrongModel("scout") {
		t.Error("scout is volume")
	}
}
