package server

import (
	"testing"
	"time"
)

// Plan item #1: the watchdog's decision must be conservative — it acts only on a
// running task that is genuinely stalled (loops alive, no activity, no live LLM
// call past the window) or crashed (loops dead), and never on a paused, queued,
// settling, terminal or actively-working task.

func TestDecideWatchdog(t *testing.T) {
	const now = 10_000
	stall := 15 * time.Minute // 900s
	active := int64(now - 100)
	stalled := int64(now - 1000) // 1000s idle > 900s

	cases := []struct {
		name string
		st   watchdogTaskState
		want watchdogVerdict
	}{
		{"terminal", watchdogTaskState{status: "completed", started: true, lastActivity: stalled}, wdNone},
		{"not-running", watchdogTaskState{status: "created", started: true, lastActivity: stalled}, wdNone},
		{"paused", watchdogTaskState{status: "running", paused: true, started: true, lastActivity: stalled}, wdNone},
		{"queued", watchdogTaskState{status: "running", queued: true, started: true, lastActivity: stalled}, wdNone},
		{"settling", watchdogTaskState{status: "running", settling: true, started: true, lastActivity: stalled}, wdNone},
		{"crashed-loops-dead", watchdogTaskState{status: "running", started: false, lastActivity: stalled}, wdRestart},
		{"working-llm-in-flight", watchdogTaskState{status: "running", started: true, activeLLM: 1, lastActivity: stalled}, wdNone},
		{"never-active", watchdogTaskState{status: "running", started: true, lastActivity: 0}, wdNone},
		{"fresh-activity", watchdogTaskState{status: "running", started: true, lastActivity: active}, wdNone},
		{"stalled", watchdogTaskState{status: "running", started: true, lastActivity: stalled}, wdNudge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, reason := decideWatchdog(c.st, now, stall)
			if got != c.want {
				t.Fatalf("verdict = %v, want %v (reason %q)", got, c.want, reason)
			}
			if got != wdNone && reason == "" {
				t.Fatal("an action verdict must carry a reason")
			}
		})
	}
}

func TestWatchdogConfigFromEnv(t *testing.T) {
	t.Setenv("ARTEX_WATCHDOG", "off")
	if newWatchdog(&Server{}).enabled {
		t.Fatal("ARTEX_WATCHDOG=off must disable the watchdog")
	}
	t.Setenv("ARTEX_WATCHDOG", "")
	t.Setenv("ARTEX_WATCHDOG_STALL_SECONDS", "300")
	t.Setenv("ARTEX_WATCHDOG_INTERVAL_SECONDS", "30")
	t.Setenv("ARTEX_WATCHDOG_MAX_TRIES", "5")
	w := newWatchdog(&Server{})
	if !w.enabled || w.stallAfter != 300*time.Second || w.interval != 30*time.Second || w.maxTries != 5 {
		t.Fatalf("env tuning not applied: enabled=%v stall=%s interval=%s tries=%d", w.enabled, w.stallAfter, w.interval, w.maxTries)
	}
}
