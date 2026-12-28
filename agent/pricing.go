package agent

import (
	"os"
	"sort"
	"strconv"
	"strings"
)

// Plan item #8: a spend cap in DOLLARS, on top of the token/turn budgets. A
// token budget is not legible to an operator who thinks in money; a run that
// says "stop at $20" is. Pricing is a small, versioned table of approximate
// public list prices (USD per 1M tokens). An unpriced model falls back to the
// time/token budget only — the same honest behavior as other tools: never guess
// a cost for a model whose price we do not know.
//
// This is advisory accounting layered over the existing Spend; it does not
// replace the token/turn budget engine.

// ModelPrice is USD per 1,000,000 tokens, split by direction.
type ModelPrice struct {
	InputPer1M  float64
	OutputPer1M float64
}

// modelPrices maps a lower-cased model-name substring to its price. Matching is
// by longest substring so "gpt-4o-mini" wins over "gpt-4o". Prices are
// approximate public list prices as of late 2026 — update as they change; they
// are an operator convenience, not billing truth.
var modelPrices = map[string]ModelPrice{
	"claude-opus":      {15, 75},
	"claude-sonnet":    {3, 15},
	"claude-haiku":     {0.80, 4},
	"gpt-4o-mini":      {0.15, 0.60},
	"gpt-4o":           {2.50, 10},
	"gpt-4.1-mini":     {0.40, 1.60},
	"gpt-4.1":          {2, 8},
	"o3":               {2, 8},
	"deepseek":         {0.27, 1.10},
	"gemini-1.5-flash": {0.075, 0.30},
	"gemini-1.5-pro":   {1.25, 5},
	"gemini-2.0-flash": {0.10, 0.40},
	"mistral-large":    {2, 6},
	"grok":             {2, 10},
	"llama-3.1-70b":    {0.59, 0.79},
	"qwen":             {0.40, 1.20},
}

// pricedKeys is modelPrices' keys sorted longest-first, so PriceFor matches the
// most specific name.
var pricedKeys = func() []string {
	ks := make([]string, 0, len(modelPrices))
	for k := range modelPrices {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool { return len(ks[i]) > len(ks[j]) })
	return ks
}()

// PriceFor returns the price for a model name and whether one is known. Matching
// is case-insensitive and by the most specific known substring.
func PriceFor(model string) (ModelPrice, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" {
		return ModelPrice{}, false
	}
	for _, k := range pricedKeys {
		if strings.Contains(m, k) {
			return modelPrices[k], true
		}
	}
	return ModelPrice{}, false
}

// CostUSD computes the cost of a precise input/output token split. ok is false
// when the model is unpriced.
func CostUSD(model string, inputTokens, outputTokens int64) (float64, bool) {
	p, ok := PriceFor(model)
	if !ok {
		return 0, false
	}
	return float64(inputTokens)/1e6*p.InputPer1M + float64(outputTokens)/1e6*p.OutputPer1M, true
}

// EstimateCostUSD approximates cost when only a combined token count is known
// (as the Spend ledger folds input+output into one number). It blends the two
// rates evenly — an estimate, flagged as such by ok. Unpriced → ok false.
func EstimateCostUSD(model string, totalTokens int64) (float64, bool) {
	p, ok := PriceFor(model)
	if !ok {
		return 0, false
	}
	blended := (p.InputPer1M + p.OutputPer1M) / 2
	return float64(totalTokens) / 1e6 * blended, true
}

// DollarCapFromEnv reads ARTEX_LLM_DOLLAR_CAP (USD, e.g. "20" or "4.50"). Unset,
// 0, negative or unparseable = no dollar cap.
func DollarCapFromEnv() float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv("ARTEX_LLM_DOLLAR_CAP")), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// CostModelFromEnv returns the model name the dollar cap prices spend at:
// ARTEX_LLM_COST_MODEL if set, else ARTEX_LLM_MODEL (the model the run uses).
// Empty when neither is set, which leaves the dollar cap inert.
func CostModelFromEnv() string {
	if m := strings.TrimSpace(os.Getenv("ARTEX_LLM_COST_MODEL")); m != "" {
		return m
	}
	return strings.TrimSpace(os.Getenv("ARTEX_LLM_MODEL"))
}

// DollarCapExceeded reports whether an estimated spend has reached a dollar cap.
// capUSD <= 0 means "no dollar cap". An unpriced model never trips the dollar
// cap (the token/turn/time budgets still apply), matching the documented
// fall-back behavior.
func DollarCapExceeded(model string, totalTokens int64, capUSD float64) bool {
	if capUSD <= 0 {
		return false
	}
	cost, ok := EstimateCostUSD(model, totalTokens)
	if !ok {
		return false
	}
	return cost >= capUSD
}
