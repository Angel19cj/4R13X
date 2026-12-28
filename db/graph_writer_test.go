package db

import (
	"sync"
	"testing"
	"time"
)

// Plan item #12: the per-exploration serialization primitive.

func TestKeyedMutexSerializesSameKey(t *testing.T) {
	k := newKeyedMutex()
	const goroutines, each = 50, 200
	counter := 0
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < each; j++ {
				unlock := k.lock(7)
				counter++ // protected by the per-key lock; -race would flag a miss
				unlock()
			}
		}()
	}
	wg.Wait()
	if want := goroutines * each; counter != want {
		t.Fatalf("counter = %d, want %d (lock did not serialize same-key writes)", counter, want)
	}
}

func TestKeyedMutexDifferentKeysDoNotBlock(t *testing.T) {
	k := newKeyedMutex()
	rel1 := k.lock(1) // hold key 1
	done := make(chan struct{})
	go func() {
		rel2 := k.lock(2) // a different key must not wait on key 1
		rel2()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("lock on a different key blocked on an unrelated held key")
	}
	rel1()
}

func TestKeyedMutexZeroKeyIsNoop(t *testing.T) {
	k := newKeyedMutex()
	k.lock(0)() // must not deadlock or panic
	k.lock(0)() // a second acquire of the no-op key must also return at once
}

func TestGraphSingleWriterEnabled(t *testing.T) {
	t.Setenv("ARTEX_GRAPH_SINGLE_WRITER", "")
	if graphSingleWriterEnabled() {
		t.Fatal("single-writer must be off by default")
	}
	for _, on := range []string{"1", "on", "true", "YES"} {
		t.Setenv("ARTEX_GRAPH_SINGLE_WRITER", on)
		if !graphSingleWriterEnabled() {
			t.Fatalf("value %q should enable single-writer", on)
		}
	}
	// serializeGraphWrite is a no-op release when disabled.
	t.Setenv("ARTEX_GRAPH_SINGLE_WRITER", "")
	serializeGraphWrite(5)() // must return immediately
}
