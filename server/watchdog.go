package server

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plan item #1: a watchdog that keeps a long unattended run alive. It sweeps the
// live tasks on an interval and acts on the ones that are "running" on paper but
// making no progress:
//
//   - loops dead under a running task (a crash) -> re-run it (same entry the
//     reload path uses), restarting the planner/worker goroutines.
//   - loops alive but no planner/worker activity and no in-flight LLM call for
//     longer than the stall window -> nudge a planning round (t.Notify()).
//
// It never touches a task that is paused, queued, settling, terminal, or has a
// provider call in flight. A consecutive-attempt cap (reset as soon as the task
// makes progress) stops it from thrashing a task that is wedged for a real
// reason; after the cap it leaves the task for a human. The sweep interval is
// the natural spacing between attempts.
//
// On by default; ARTEX_WATCHDOG=off disables it. The stall window, interval and
// attempt cap are tunable from the environment.

const (
	watchdogDefaultStall    = 15 * time.Minute
	watchdogDefaultInterval = 2 * time.Minute
	watchdogDefaultMaxTries = 3
)

type watchdogVerdict int

const (
	wdNone watchdogVerdict = iota
	wdNudge
	wdRestart
)

// watchdogTaskState is the snapshot decideWatchdog reasons over, so the decision
// is pure and unit-testable without the engine.
type watchdogTaskState struct {
	status       string
	paused       bool
	queued       bool
	settling     bool
	started      bool
	lastActivity int64
	activeLLM    int64
}

// decideWatchdog returns what to do with one task and a human-readable reason.
// It is deliberately conservative: anything not clearly a stalled or crashed
// running task yields wdNone.
func decideWatchdog(s watchdogTaskState, now int64, stallAfter time.Duration) (watchdogVerdict, string) {
	if isTerminalStatus(s.status) || s.status != "running" || s.paused || s.queued || s.settling {
		return wdNone, ""
	}
	if !s.started {
		return wdRestart, "running but its engine loops are not alive"
	}
	if s.activeLLM > 0 {
		return wdNone, "" // a provider call is in flight — working, just slow
	}
	if s.lastActivity == 0 {
		return wdNone, "" // not yet active; leave it to the normal start path
	}
	if idle := now - s.lastActivity; idle >= int64(stallAfter/time.Second) {
		return wdNudge, fmt.Sprintf("no planner/worker activity for %ds and no live LLM call", idle)
	}
	return wdNone, ""
}

// Watchdog supervises long-running tasks. See the package comment.
type Watchdog struct {
	s          *Server
	enabled    bool
	stallAfter time.Duration
	interval   time.Duration
	maxTries   int

	mu      sync.Mutex
	tries   map[string]int   // taskID -> consecutive resume attempts since last progress
	lastSaw map[string]int64 // taskID -> lastActivity seen last sweep (to reset tries on progress)
}

func newWatchdog(s *Server) *Watchdog {
	w := &Watchdog{
		s:          s,
		enabled:    true,
		stallAfter: watchdogDefaultStall,
		interval:   watchdogDefaultInterval,
		maxTries:   watchdogDefaultMaxTries,
		tries:      map[string]int{},
		lastSaw:    map[string]int64{},
	}
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_WATCHDOG"))) {
	case "off", "0", "false", "no":
		w.enabled = false
	}
	if d := envSeconds("ARTEX_WATCHDOG_STALL_SECONDS"); d > 0 {
		w.stallAfter = d
	}
	if d := envSeconds("ARTEX_WATCHDOG_INTERVAL_SECONDS"); d > 0 {
		w.interval = d
	}
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv("ARTEX_WATCHDOG_MAX_TRIES"))); err == nil && n > 0 {
		w.maxTries = n
	}
	return w
}

func envSeconds(key string) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}

// Run sweeps until ctx ends. A disabled watchdog returns at once.
func (w *Watchdog) Run(ctx context.Context) {
	if !w.enabled {
		log.Printf("[watchdog] disabled (ARTEX_WATCHDOG=off)")
		return
	}
	log.Printf("[watchdog] on: stall=%s interval=%s max_tries=%d", w.stallAfter, w.interval, w.maxTries)
	t := time.NewTicker(w.interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			w.sweep(time.Now().Unix())
		}
	}
}

// sweep inspects every live task once and acts on the stalled/crashed ones.
func (w *Watchdog) sweep(now int64) {
	for _, t := range w.s.m.List() {
		id := t.ID
		lc := t.lifecycleSnapshot()
		st := watchdogTaskState{
			status:       lc.Status,
			paused:       lc.Paused,
			queued:       lc.Queued,
			settling:     w.s.engine.isSettling(id),
			started:      w.s.engine.Started(id),
			lastActivity: w.s.engine.LastActivity(id),
			activeLLM:    w.s.engine.ActiveLLMCalls(id),
		}

		w.mu.Lock()
		if st.lastActivity > w.lastSaw[id] { // made progress since last sweep
			w.tries[id] = 0
		}
		w.lastSaw[id] = st.lastActivity
		tries := w.tries[id]
		w.mu.Unlock()

		verdict, reason := decideWatchdog(st, now, w.stallAfter)
		if verdict == wdNone {
			continue
		}
		if tries >= w.maxTries {
			continue // gave up — leave it for a human (stale in the UI)
		}
		w.mu.Lock()
		w.tries[id]++
		w.mu.Unlock()

		switch verdict {
		case wdNudge:
			log.Printf("[watchdog] task %s stalled (%s); nudging a planning round (attempt %d/%d)", id, reason, tries+1, w.maxTries)
			t.Notify()
		case wdRestart:
			log.Printf("[watchdog] task %s crashed (%s); restarting loops (attempt %d/%d)", id, reason, tries+1, w.maxTries)
			w.s.engine.Run(w.s.ctx, t)
		}
	}
}
