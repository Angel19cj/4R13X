package agent

import (
	"os"
	"strings"
)

// Plan item #4: pick a model by role so a long run spends an expensive model
// only where judgment matters (planning / decisions) and a cheap one for volume
// (worker execution). This is the "elite brains decide, light brains
// mass-produce" idea, made a policy over the pricing table rather than a manual
// per-profile choice.
//
// It is advisory: it chooses among models the operator already configured
// (a profile chain). It never invents a provider and never overrides an explicit
// per-task profile binding.

// strongRoles are the roles that should get the most capable (here: highest
// priced, as a cost proxy for capability) model. Everything else is volume.
var strongRoles = map[string]bool{
	"planner":   true,
	"commander": true,
	"general":   true,
}

// RoleWantsStrongModel reports whether a role should be routed to the strong tier.
func RoleWantsStrongModel(role string) bool {
	return strongRoles[strings.ToLower(strings.TrimSpace(role))]
}

// SelectModelForRole chooses a model name from the candidates for the given
// role: the highest-priced priced candidate for a strong role, the lowest-priced
// priced candidate for a volume role. If no candidate has a known price, the
// first candidate is returned unchanged (we do not guess). Empty list → "".
func SelectModelForRole(role string, models []string) string {
	if len(models) == 0 {
		return ""
	}
	strong := RoleWantsStrongModel(role)

	best := ""
	var bestCost float64
	found := false
	for _, m := range models {
		// Use a fixed notional 1M-token blend as the ranking key.
		cost, ok := EstimateCostUSD(m, 1_000_000)
		if !ok {
			continue
		}
		if !found {
			best, bestCost, found = m, cost, true
			continue
		}
		if (strong && cost > bestCost) || (!strong && cost < bestCost) {
			best, bestCost = m, cost
		}
	}
	if !found {
		return models[0] // nothing priced: leave the operator's order as-is
	}
	return best
}

// RoleTieringEnabled reports whether role-based model tiering is turned on
// (ARTEX_LLM_ROLE_TIERING = 1/true/on). Off by default: tiering only ever
// changes selection when an operator opts in, so existing runs are untouched.
func RoleTieringEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_LLM_ROLE_TIERING"))) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

// RoleProfile pairs a profile id with the model it runs, for tiering over a chain.
type RoleProfile struct {
	ID    int64
	Model string
}

// SelectProfileForRole chooses which profile in a chain a role should use by
// applying SelectModelForRole over the candidates' models, and returns the id of
// the first candidate whose model is the selected one. ok is false when there
// are fewer than two candidates (nothing to tier) or none matched, so the caller
// keeps its normal selection. Candidates are considered in order; ties resolve to
// the earliest, so the result is deterministic for a fixed input order.
func SelectProfileForRole(role string, candidates []RoleProfile) (int64, bool) {
	if len(candidates) < 2 {
		return 0, false
	}
	models := make([]string, len(candidates))
	for i, c := range candidates {
		models[i] = c.Model
	}
	chosen := SelectModelForRole(role, models)
	for _, c := range candidates {
		if c.Model == chosen {
			return c.ID, true
		}
	}
	return 0, false
}
