package db

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestTargetMemoryPutLookupList(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	// Unique host per run so parallel test packages / reruns don't collide.
	host := fmt.Sprintf("tm-%d.example.com", time.Now().UnixNano())

	// Put two facts, one with mixed case + whitespace host (must normalize).
	if _, err := d.PutTargetMemory(" "+host+" ", "tech_stack", json.RawMessage(`{"server":"nginx/1.18"}`), 0, 42, 0.9); err != nil {
		t.Fatalf("put tech_stack: %v", err)
	}
	if _, err := d.PutTargetMemory(host, "waf", json.RawMessage(`"cloudflare"`), time.Hour, 0, 1.0); err != nil {
		t.Fatalf("put waf: %v", err)
	}

	// Lookup the normalized host.
	e, err := d.LookupTargetMemory(host, "tech_stack")
	if err != nil || e == nil {
		t.Fatalf("lookup tech_stack: entry=%v err=%v", e, err)
	}
	if e.SourceTaskID != 42 || e.Confidence < 0.89 || e.Confidence > 0.91 {
		t.Fatalf("tech_stack fields wrong: %+v", e)
	}
	if e.ExpiresAt != nil {
		t.Fatalf("ttl=0 must store no expiry, got %v", e.ExpiresAt)
	}

	waf, err := d.LookupTargetMemory(host, "waf")
	if err != nil || waf == nil || waf.ExpiresAt == nil {
		t.Fatalf("waf should have an expiry: %+v err=%v", waf, err)
	}

	list, err := d.ListTargetMemory(host)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list len=%d want 2: %+v", len(list), list)
	}

	// Upsert overwrites the same (host,key).
	if _, err := d.PutTargetMemory(host, "tech_stack", json.RawMessage(`{"server":"nginx/1.25"}`), 0, 7, 0.5); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	e2, _ := d.LookupTargetMemory(host, "tech_stack")
	if e2 == nil || string(e2.Value) != `{"server": "nginx/1.25"}` && string(e2.Value) != `{"server":"nginx/1.25"}` {
		t.Fatalf("upsert value not updated: %+v", e2)
	}
	if e2.SourceTaskID != 7 {
		t.Fatalf("upsert source_task_id not updated: %+v", e2)
	}
	l2, _ := d.ListTargetMemory(host)
	if len(l2) != 2 {
		t.Fatalf("upsert must not add a row: list len=%d", len(l2))
	}
}

func TestTargetMemoryTTLExpiryAndPurge(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	host := fmt.Sprintf("tmttl-%d.example.com", time.Now().UnixNano())

	// A live entry that never expires, and a future-TTL entry: both must be returned.
	if _, err := d.PutTargetMemory(host, "live", json.RawMessage(`1`), 0, 0, 1.0); err != nil {
		t.Fatalf("put live: %v", err)
	}
	if _, err := d.PutTargetMemory(host, "future", json.RawMessage(`2`), time.Hour, 0, 1.0); err != nil {
		t.Fatalf("put future: %v", err)
	}
	// An already-expired entry, inserted directly so the test does not depend on
	// timing or interval resolution. This exercises the expiry filter and purge.
	if _, err := d.Exec(`INSERT INTO target_memory (host, mkey, value, expires_at)
VALUES ($1, 'stale', '3'::jsonb, NOW() - INTERVAL '1 hour')`, host); err != nil {
		t.Fatalf("insert stale: %v", err)
	}

	if e, err := d.LookupTargetMemory(host, "stale"); err != nil || e != nil {
		t.Fatalf("expired entry must not be returned: entry=%v err=%v", e, err)
	}
	list, err := d.ListTargetMemory(host)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list should return only the 2 live entries, got %d: %+v", len(list), list)
	}

	purged, err := d.PurgeExpiredTargetMemory()
	if err != nil {
		t.Fatalf("purge: %v", err)
	}
	if purged < 1 {
		t.Fatalf("purge should reclaim at least the stale row, got %d", purged)
	}
	// Live + future entries survive the purge.
	if list, _ := d.ListTargetMemory(host); len(list) != 2 {
		t.Fatalf("purge must keep live entries: got %d", len(list))
	}
}

func TestTargetMemoryInvalidInput(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.PutTargetMemory("  ", "k", json.RawMessage(`1`), 0, 0, 1.0); err == nil {
		t.Fatal("empty host must error")
	}
	if _, err := d.PutTargetMemory("h", "  ", json.RawMessage(`1`), 0, 0, 1.0); err == nil {
		t.Fatal("empty key must error")
	}
}
