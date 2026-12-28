package db

import (
	"os"
	"strings"
	"sync"
)

// Plan item #12: single-writer discipline for exploration-graph node creation.
//
// Every exploration-graph node (fact, finding, hint, goal) is created through
// ExplorationStore.AddNode, so that method is already the one chokepoint for
// graph writes. PostgreSQL transactions make each AddNode atomic, but multiple
// workers on the same task can still interleave their commits in any order. This
// gate adds Cairn's single-writer discipline on top: when enabled, concurrent
// node creations on the *same exploration* serialize through a per-exploration
// lock, so writes to one graph land in a deterministic order and never race for
// the same derived state. Different explorations still write concurrently.
//
// Opt-in: ARTEX_GRAPH_SINGLE_WRITER=1 (default off). Off, AddNode behaves exactly
// as before — the gate is a no-op — so the default path is unchanged.

// keyedMutex hands out one mutex per int64 key (here, per exploration id). It is
// the serialization primitive; its concurrency behaviour is unit-tested.
type keyedMutex struct {
	mu sync.Mutex
	m  map[int64]*sync.Mutex
}

func newKeyedMutex() *keyedMutex { return &keyedMutex{m: make(map[int64]*sync.Mutex)} }

// lock acquires the mutex for key and returns the unlock func. A key <= 0 (no
// exploration bound) is not serialized.
func (k *keyedMutex) lock(key int64) func() {
	if key <= 0 {
		return func() {}
	}
	k.mu.Lock()
	m, ok := k.m[key]
	if !ok {
		m = &sync.Mutex{}
		k.m[key] = m
	}
	k.mu.Unlock()
	m.Lock()
	return m.Unlock
}

var graphWriteGate = newKeyedMutex()

// graphSingleWriterEnabled reads ARTEX_GRAPH_SINGLE_WRITER each call (cheap), so
// it is testable and picks up the process environment without construction-time
// wiring. Off by default.
func graphSingleWriterEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("ARTEX_GRAPH_SINGLE_WRITER"))) {
	case "1", "on", "true", "yes":
		return true
	}
	return false
}

// serializeGraphWrite acquires the per-exploration write lock when single-writer
// mode is on, returning the release func. A no-op (immediate release) otherwise.
func serializeGraphWrite(expID int64) func() {
	if !graphSingleWriterEnabled() {
		return func() {}
	}
	return graphWriteGate.lock(expID)
}
