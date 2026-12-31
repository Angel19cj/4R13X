package server

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
)

// Plan #5: bounded auto-retry for intents that blocked on a *transient* infra
// failure (a network blip, a connection reset, a 5xx from the target) rather
// than on a logical dead-end. It is OFF by default: with ARTEX_INTENT_RETRY_MAX
// unset or 0 the engine behaves exactly as before — the retry branch in the
// terminal-routing path is skipped entirely, so default behavior is unchanged.
//
// The policy here is pure and unit-tested. Retry attempts are counted in memory
// per intent (no schema change); the requeue reuses the existing, tested
// ReopenIntent transition. This is deliberately a first cut: in-memory counts do
// not survive a restart and there is no backoff delay — both are documented
// limitations, acceptable because the feature is opt-in and bounded.

// intentRetryMax reads the configured maximum auto-retries per intent. 0 (the
// default) disables the feature. Clamped to [0,10] so a typo cannot spin.
func intentRetryMax() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("ARTEX_INTENT_RETRY_MAX")))
	if err != nil || n < 0 {
		return 0
	}
	if n > 10 {
		return 10
	}
	return n
}

// transientMarkers are substrings that identify an infra-level failure worth a
// retry. Kept conservative: anything not clearly transient is treated as a real
// dead-end and left blocked (no retry), so retries never mask logic/scope errors.
var transientMarkers = []string{
	"connection refused",
	"connection reset",
	"connection reset by peer",
	"broken pipe",
	"i/o timeout",
	"timeout awaiting",
	"temporary failure",
	"temporarily unavailable",
	"no route to host",
	"network is unreachable",
	"eof",
	"502 bad gateway",
	"503 service unavailable",
	"504 gateway timeout",
	"tls handshake",
	"unexpected eof",
}

// isRetriableBlock reports whether a worker error that would block an intent is a
// transient infra failure (safe to retry) rather than a logical/terminal one. It
// is conservative: context cancellation/shutdown and LLM-quota exhaustion are
// explicitly NOT retriable (those have their own handling), and an unrecognized
// error defaults to not-retriable.
func isRetriableBlock(err error) bool {
	if err == nil {
		return false
	}
	// Never retry a deliberate cancellation/shutdown or LLM-quota exhaustion.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if isTaskLLMChainExhausted(err) {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, m := range transientMarkers {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// shouldRetryIntent combines the policy inputs into a single decision: retry only
// when the feature is enabled, the error is transient, and the intent has not yet
// used up its retry budget. attempts is how many retries have ALREADY happened.
func shouldRetryIntent(err error, attempts, max int) bool {
	if max <= 0 {
		return false
	}
	if attempts >= max {
		return false
	}
	return isRetriableBlock(err)
}
