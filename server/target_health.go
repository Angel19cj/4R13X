package server

import (
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plan #6: target health gate (opt-in, default OFF). Workers observe each
// completed intent's outcome against its target host(s): a productive run marks
// the host healthy, a transient infra failure marks it failing. When a host
// crosses a failure threshold within a sliding window, new intents whose entire
// target set is backing off are SKIPPED at claim time for a bounded cooldown, so
// the worker pool stops hammering a target that is down or rate-limiting and
// spends its slots on other work instead.
//
// Safety: the cooldown is time-boxed. A host always returns to eligible once the
// cooldown elapses, even with no further signal, so the gate can never
// permanently strand an intent (no deadlock / no stranded task). With the
// feature disabled (the default) newTargetHealth returns nil and every call is a
// no-op, so claimNext does zero extra work and behavior is exactly as before.
//
// The policy here is pure and unit-tested (injectable clock). The engine wires
// it into claimNext (the gate) and runIntent's terminal routing (observation),
// reusing the existing transient-error classifier isRetriableBlock (retry_policy.go).

const (
	envHealthFails    = "ARTEX_TARGET_HEALTH_FAILS"    // failures within the window before cooldown; <=0 disables (default)
	envHealthWindow   = "ARTEX_TARGET_HEALTH_WINDOW"   // seconds: sliding window for counting failures (default 120)
	envHealthCooldown = "ARTEX_TARGET_HEALTH_COOLDOWN" // seconds: how long a host stays blocked (default 60)

	defHealthWindow   = 120 * time.Second
	defHealthCooldown = 60 * time.Second
	maxHealthFails    = 1000 // clamp so a typo cannot require an unreachable count
)

type hostHealth struct {
	failAt        []time.Time // failure timestamps still inside the window
	cooldownUntil time.Time   // zero = not in cooldown
}

type targetHealth struct {
	fails    int
	window   time.Duration
	cooldown time.Duration

	mu    sync.Mutex
	hosts map[string]*hostHealth
	clock func() time.Time // injectable for tests; defaults to time.Now
}

// newTargetHealth reads config from the environment once. It returns nil
// (disabled) unless ARTEX_TARGET_HEALTH_FAILS is a positive integer. A nil
// *targetHealth is safe to use: observe is a no-op and blocked always reports
// false.
func newTargetHealth() *targetHealth {
	fails, err := strconv.Atoi(strings.TrimSpace(os.Getenv(envHealthFails)))
	if err != nil || fails <= 0 {
		return nil
	}
	if fails > maxHealthFails {
		fails = maxHealthFails
	}
	th := &targetHealth{
		fails:    fails,
		window:   defHealthWindow,
		cooldown: defHealthCooldown,
		hosts:    map[string]*hostHealth{},
		clock:    time.Now,
	}
	if w := envSeconds(envHealthWindow); w > 0 {
		th.window = w
	}
	if c := envSeconds(envHealthCooldown); c > 0 {
		th.cooldown = c
	}
	return th
}

// observe records one completed intent's outcome against a host. ok=true means
// the target responded productively (clears the failure streak and any active
// cooldown); ok=false records a transient failure and, once the threshold is
// reached within the window, opens a cooldown. nil-safe.
func (th *targetHealth) observe(host string, ok bool) {
	if th == nil {
		return
	}
	host = healthHost(host)
	if host == "" {
		return
	}
	now := th.clock()
	th.mu.Lock()
	defer th.mu.Unlock()
	h := th.hosts[host]
	if h == nil {
		h = &hostHealth{}
		th.hosts[host] = h
	}
	if ok {
		h.failAt = h.failAt[:0]
		h.cooldownUntil = time.Time{}
		return
	}
	// Drop failures that have aged out of the window, then record this one.
	cutoff := now.Add(-th.window)
	kept := h.failAt[:0]
	for _, ts := range h.failAt {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	h.failAt = append(kept, now)
	if len(h.failAt) >= th.fails && !now.Before(h.cooldownUntil) {
		h.cooldownUntil = now.Add(th.cooldown)
		h.failAt = h.failAt[:0] // window reset; the cooldown now governs
	}
}

// blocked reports whether the host is currently in a health cooldown, and if so
// how long remains. nil-safe: a disabled tracker never blocks.
func (th *targetHealth) blocked(host string) (bool, time.Duration) {
	if th == nil {
		return false, 0
	}
	host = healthHost(host)
	if host == "" {
		return false, 0
	}
	now := th.clock()
	th.mu.Lock()
	defer th.mu.Unlock()
	h := th.hosts[host]
	if h == nil {
		return false, 0
	}
	if now.Before(h.cooldownUntil) {
		return true, h.cooldownUntil.Sub(now)
	}
	return false, 0
}

// healthHost normalizes a full URL, a host:port, or a bare host down to a
// lowercase hostname with no scheme, port, brackets, or trailing dot. An
// unparseable value yields "" (never gated / never observed).
func healthHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			raw = u.Host
		}
	}
	if h, _, err := net.SplitHostPort(raw); err == nil && h != "" {
		raw = h
	}
	return strings.ToLower(strings.Trim(raw, "[]."))
}
