package agent

import (
	"math"
	"testing"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPriceForMostSpecific(t *testing.T) {
	// gpt-4o-mini must not be swallowed by the gpt-4o rule.
	p, ok := PriceFor("gpt-4o-mini-2024")
	if !ok || p.InputPer1M != 0.15 {
		t.Errorf("gpt-4o-mini = %+v ok=%v", p, ok)
	}
	p, ok = PriceFor("openai/gpt-4o")
	if !ok || p.InputPer1M != 2.50 {
		t.Errorf("gpt-4o = %+v ok=%v", p, ok)
	}
	if _, ok := PriceFor("some-unknown-model"); ok {
		t.Error("unknown model must be unpriced")
	}
	if _, ok := PriceFor(""); ok {
		t.Error("empty must be unpriced")
	}
}

func TestCostUSD(t *testing.T) {
	// claude-opus: 15 in / 75 out per 1M.
	c, ok := CostUSD("claude-opus-4-8", 1_000_000, 1_000_000)
	if !ok || !approx(c, 90) {
		t.Errorf("cost = %v ok=%v, want 90", c, ok)
	}
	if _, ok := CostUSD("mystery", 1000, 1000); ok {
		t.Error("unpriced model → ok false")
	}
}

func TestDollarCap(t *testing.T) {
	// sonnet blended = (3+15)/2 = 9 per 1M. 3M tokens → $27.
	if !DollarCapExceeded("claude-sonnet-5-5", 3_000_000, 20) {
		t.Error("27 should exceed a $20 cap")
	}
	if DollarCapExceeded("claude-sonnet-5-5", 1_000_000, 20) {
		t.Error("9 should not exceed a $20 cap")
	}
	if DollarCapExceeded("claude-sonnet-5-5", 10_000_000, 0) {
		t.Error("cap<=0 means no dollar cap")
	}
	if DollarCapExceeded("unpriced-model", 10_000_000, 1) {
		t.Error("unpriced model must never trip the dollar cap")
	}
}
