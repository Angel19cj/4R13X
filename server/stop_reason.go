package server

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

// Plan #3/#19: classify an intent's blocking error into a network-aware stop
// reason (WAF / rate limit / auth / redirect loop) so the planner overview and
// the retry queue act on the specific infra condition instead of a generic
// "blocked". The classifier is pure and marker-based, conservative like
// isRetriableBlock: an unrecognized error yields no reason (ok=false), leaving
// the intent a plain blocked.
//
// 404-wall and constant-response are deliberately NOT inferred here: they are
// multi-request patterns the worker's poll-loop detector already reports
// (IntentStopPollLoop), not something a single error string reveals.

type stopMarker struct {
	reason   string
	cooldown time.Duration // >0 ⇒ retriable after this delay; 0 ⇒ not auto-retried
	needles  []string
}

// stopMarkers are checked in order; the first whose needle appears in the
// lower-cased error wins. WAF is checked before auth so a WAF 403 is not
// mislabeled an auth requirement. Cooldowns follow the plan: WAF 5m, 429 2m;
// auth needs credentials (not auto-retried); a redirect loop is a logic
// dead-end (not retried).
var stopMarkers = []stopMarker{
	{db.IntentStopRateLimited, 2 * time.Minute, []string{"429", "too many requests", "rate limit", "rate-limit", "retry-after", "throttle"}},
	{db.IntentStopWafGate, 5 * time.Minute, []string{"waf", "cloudflare", "akamai", "mod_security", "modsecurity", "406 not acceptable", "request blocked", "blocked by security", "access denied by"}},
	{db.IntentStopMaxRedirects, 0, []string{"max redirect", "maximum redirect", "stopped after 10 redirect", "too many redirects", "redirect loop"}},
	{db.IntentStopAuthRequired, 0, []string{"401 unauthorized", "401 authorization", "authentication required", "authorization required", "www-authenticate", "login required"}},
}

// classifyNetworkStop returns the network-aware stop reason for a blocking error,
// or ok=false when none matches.
func classifyNetworkStop(err error) (reason string, ok bool) {
	if err == nil {
		return "", false
	}
	// A deliberate cancellation/shutdown is never a network condition.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "", false
	}
	msg := strings.ToLower(err.Error())
	for _, m := range stopMarkers {
		for _, n := range m.needles {
			if strings.Contains(msg, n) {
				return m.reason, true
			}
		}
	}
	return "", false
}

// networkStopCooldown reports whether a network stop reason is worth an automatic
// retry and, if so, after how long. Unknown or non-retriable reasons return
// (0, false).
func networkStopCooldown(reason string) (time.Duration, bool) {
	for _, m := range stopMarkers {
		if m.reason == reason {
			return m.cooldown, m.cooldown > 0
		}
	}
	return 0, false
}

// retryPlan combines the transient-infra policy (retry_policy.go) with the
// network-aware reasons into one decision for the terminal-routing retry block.
// It returns the cooldown to wait before requeue (0 = immediately) and whether
// the intent should be retried at all. A recognized retriable network reason
// takes its mapped cooldown; otherwise a transient infra error retries
// immediately exactly as before; anything else is not retried.
func retryPlan(err error, reason string) (cooldown time.Duration, retriable bool) {
	if reason != "" {
		if cd, ok := networkStopCooldown(reason); ok {
			return cd, true
		}
		// A classified but non-retriable network reason (auth/redirect) is a
		// dead-end for automatic retry even if its text looks transient.
		if reason == db.IntentStopAuthRequired || reason == db.IntentStopMaxRedirects {
			return 0, false
		}
	}
	if isRetriableBlock(err) {
		return 0, true
	}
	return 0, false
}
