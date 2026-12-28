package agent

import (
	"os"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// Plan item #8: the advisory dollar cap must stop a run once estimated spend
// reaches the cap, enforce through the same gate planners already consult
// (PlannerMeter.HardExhausted), and stay inert for an unpriced model or no cap.

func TestDollarCapTripsAndStops(t *testing.T) {
	// deepseek blended rate ~ (0.27+1.10)/2 = 0.685 $/1M tokens.
	// A $0.01 cap trips at ~14.6k tokens; 20k tokens clears it.
	l := NewBudgetLedgerWithDollarCap(NewBudget(0, 0), NewBudget(0, 0), "deepseek/deepseek-v4-flash", 0.01)
	if l == nil {
		t.Fatal("a positive dollar cap must create a ledger even with no token/turn budget")
	}

	if st := l.State(); st.DollarExhausted || !st.Plan || !st.Dispatch {
		t.Fatalf("before spend: want running (DollarExhausted=false, Plan/Dispatch=true), got %+v", st)
	}

	// One planner round's meter is the gate planningProvider actually checks.
	m := l.StartPlannerRound(false)
	if m.HardExhausted() {
		t.Fatal("HardExhausted must be false before the cap is reached")
	}

	l.Record(llm.Usage{InputTokens: 10_000, OutputTokens: 10_000}) // 20k tokens total

	st := l.State()
	if !st.DollarExhausted {
		t.Fatalf("20k tokens at deepseek rates must exceed a $0.01 cap; cost=$%.5f", st.CostUSD)
	}
	if st.Plan || st.Dispatch || !st.HardExhausted {
		t.Fatalf("a tripped dollar cap must stop work: Plan=%v Dispatch=%v HardExhausted=%v", st.Plan, st.Dispatch, st.HardExhausted)
	}
	if st.CostUSD <= 0 || st.DollarCap != 0.01 {
		t.Fatalf("cost accounting wrong: CostUSD=%.5f DollarCap=%.5f", st.CostUSD, st.DollarCap)
	}
	if !m.HardExhausted() {
		t.Fatal("PlannerMeter.HardExhausted (the live gate) must be true once the cap is reached")
	}
}

func TestDollarCapInertForUnpricedModel(t *testing.T) {
	l := NewBudgetLedgerWithDollarCap(NewBudget(0, 0), NewBudget(0, 0), "some-unknown-model-v9", 0.01)
	if l == nil {
		t.Fatal("ledger should still exist for a positive cap")
	}
	l.Record(llm.Usage{InputTokens: 5_000_000, OutputTokens: 5_000_000}) // huge spend
	if st := l.State(); st.DollarExhausted || st.HardExhausted {
		t.Fatalf("an unpriced model must never trip the dollar cap, got %+v", st)
	}
}

func TestNoDollarCapNeverTrips(t *testing.T) {
	// No token budget and no dollar cap => nil ledger (passthrough), as before.
	if l := NewBudgetLedgerWithDollarCap(NewBudget(0, 0), NewBudget(0, 0), "deepseek", 0); l != nil {
		t.Fatal("no budget and no dollar cap must return a nil ledger")
	}
	// A token budget with no dollar cap: dollar accounting stays off.
	l := NewBudgetLedgerWithDollarCap(NewBudget(1_000_000, 0), NewBudget(0, 0), "deepseek", 0)
	l.Record(llm.Usage{InputTokens: 100_000, OutputTokens: 100_000})
	if st := l.State(); st.DollarExhausted || st.DollarCap != 0 {
		t.Fatalf("no dollar cap must mean DollarExhausted=false, DollarCap=0, got %+v", st)
	}
}

func TestDollarCapAndCostModelFromEnv(t *testing.T) {
	t.Setenv("ARTEX_LLM_DOLLAR_CAP", "4.50")
	if got := DollarCapFromEnv(); got != 4.50 {
		t.Fatalf("DollarCapFromEnv = %v, want 4.50", got)
	}
	for _, bad := range []string{"", "0", "-1", "abc"} {
		os.Setenv("ARTEX_LLM_DOLLAR_CAP", bad)
		if got := DollarCapFromEnv(); got != 0 {
			t.Fatalf("DollarCapFromEnv(%q) = %v, want 0", bad, got)
		}
	}
	os.Unsetenv("ARTEX_LLM_DOLLAR_CAP")

	t.Setenv("ARTEX_LLM_MODEL", "deepseek/deepseek-v4-flash")
	if got := CostModelFromEnv(); got != "deepseek/deepseek-v4-flash" {
		t.Fatalf("CostModelFromEnv fell back wrong: %q", got)
	}
	t.Setenv("ARTEX_LLM_COST_MODEL", "claude-opus")
	if got := CostModelFromEnv(); got != "claude-opus" {
		t.Fatalf("CostModelFromEnv override wrong: %q", got)
	}
}
