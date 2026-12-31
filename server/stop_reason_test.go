package server

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestClassifyNetworkStop(t *testing.T) {
	cases := []struct {
		msg    string
		reason string
		ok     bool
	}{
		{"server returned HTTP 429 Too Many Requests", db.IntentStopRateLimited, true},
		{"rate limit exceeded, retry-after 30", db.IntentStopRateLimited, true},
		{"request blocked by Cloudflare WAF", db.IntentStopWafGate, true},
		{"406 Not Acceptable (mod_security)", db.IntentStopWafGate, true},
		{"stopped after 10 redirects", db.IntentStopMaxRedirects, true},
		{"401 Unauthorized: authentication required", db.IntentStopAuthRequired, true},
		{"www-authenticate: Basic realm=x", db.IntentStopAuthRequired, true},
		{"connection reset by peer", "", false}, // transient, but not a classified network reason
		{"some logical dead end", "", false},
	}
	for _, c := range cases {
		reason, ok := classifyNetworkStop(errors.New(c.msg))
		if ok != c.ok || reason != c.reason {
			t.Errorf("classify(%q) = (%q,%v), want (%q,%v)", c.msg, reason, ok, c.reason, c.ok)
		}
	}
	if _, ok := classifyNetworkStop(nil); ok {
		t.Error("nil error must not classify")
	}
	// A deliberate cancellation is never a network condition.
	if _, ok := classifyNetworkStop(context.Canceled); ok {
		t.Error("context.Canceled must not classify")
	}
	if _, ok := classifyNetworkStop(context.DeadlineExceeded); ok {
		t.Error("context.DeadlineExceeded must not classify")
	}
}

// WAF must win over auth when both could match, so a WAF 403 is not mislabeled.
func TestClassifyNetworkStopWafBeforeAuth(t *testing.T) {
	reason, ok := classifyNetworkStop(errors.New("access denied by WAF; 401 authorization also seen"))
	if !ok || reason != db.IntentStopWafGate {
		t.Fatalf("expected waf_gate, got (%q,%v)", reason, ok)
	}
}

func TestNetworkStopCooldown(t *testing.T) {
	if cd, ok := networkStopCooldown(db.IntentStopWafGate); !ok || cd != 5*time.Minute {
		t.Fatalf("waf: %s,%v", cd, ok)
	}
	if cd, ok := networkStopCooldown(db.IntentStopRateLimited); !ok || cd != 2*time.Minute {
		t.Fatalf("rate: %s,%v", cd, ok)
	}
	if _, ok := networkStopCooldown(db.IntentStopAuthRequired); ok {
		t.Fatal("auth must not be auto-retriable")
	}
	if _, ok := networkStopCooldown(db.IntentStopMaxRedirects); ok {
		t.Fatal("redirect loop must not be auto-retriable")
	}
	if _, ok := networkStopCooldown("unknown"); ok {
		t.Fatal("unknown reason must not be retriable")
	}
}

func TestRetryPlan(t *testing.T) {
	// Network reason with cooldown.
	if cd, ok := retryPlan(errors.New("429"), db.IntentStopRateLimited); !ok || cd != 2*time.Minute {
		t.Fatalf("rate-limited: cd=%s ok=%v", cd, ok)
	}
	if cd, ok := retryPlan(errors.New("waf"), db.IntentStopWafGate); !ok || cd != 5*time.Minute {
		t.Fatalf("waf: cd=%s ok=%v", cd, ok)
	}
	// Classified but non-retriable network reasons are dead-ends.
	if _, ok := retryPlan(errors.New("401"), db.IntentStopAuthRequired); ok {
		t.Fatal("auth must not retry")
	}
	if _, ok := retryPlan(errors.New("redirect loop"), db.IntentStopMaxRedirects); ok {
		t.Fatal("redirect must not retry")
	}
	// No network reason: fall back to the transient-infra policy (immediate retry).
	if cd, ok := retryPlan(errors.New("connection reset by peer"), ""); !ok || cd != 0 {
		t.Fatalf("transient: cd=%s ok=%v", cd, ok)
	}
	// Neither network nor transient: no retry.
	if _, ok := retryPlan(errors.New("logical dead end"), ""); ok {
		t.Fatal("non-retriable error must not retry")
	}
}
