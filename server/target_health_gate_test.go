package server

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

// TestClaimNextHealthGateSkipsAndRecovers drives the real engine claim path
// (ReadyFrontier -> intentFrontierTargets -> asset lookup -> ClaimIntentToken)
// against live PostgreSQL to prove plan #6 end to end:
//   - a healthy target's intent is claimed normally,
//   - once the target's host is in a health cooldown the intent is SKIPPED,
//   - after the cooldown elapses the same intent becomes claimable again
//     (the gate is time-boxed and never permanently strands an intent).
func TestClaimNextHealthGateSkipsAndRecovers(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv(envHealthFails, "3")
	t.Setenv(envHealthWindow, "120")
	t.Setenv(envHealthCooldown, "60")

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if m.pg == nil {
		db.SkipNoPG(t)
	}

	task, err := m.CreateTaskWithOptions("health-gate check", "Audit app host", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	tid, _ := strconv.ParseInt(task.ID, 10, 64)

	root := fmt.Sprintf("healthgate-%d.test", tid)
	host := "app." + root
	url := "https://" + host + "/"
	t.Cleanup(func() { _, _ = m.assets.DeleteByHost(host) })
	if _, err := m.assets.AddOperatorScope(tid, "root_domain", root, "declared root"); err != nil {
		t.Fatal(err)
	}
	assetID, err := m.assets.UpsertHTTPService(db.UpsertHTTPServiceReq{URL: url, TaskID: tid})
	if err != nil {
		t.Fatal(err)
	}

	intentID, err := task.Store.AddIntent(
		map[string]any{"summary": "probe the app", "asset_ids": []int64{assetID}},
		5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}

	e := NewEngine(m)
	if e.health == nil {
		t.Fatal("ARTEX_TARGET_HEALTH_FAILS=3 must enable the gate")
	}
	base := time.Unix(1_700_000_000, 0)
	e.health.clock = func() time.Time { return base }

	// 1. Healthy target: the intent is claimed.
	got, token, _ := e.claimNext(task, "w1")
	if got == nil || got.ID != intentID {
		t.Fatalf("healthy target: expected to claim intent #%d, got %+v", intentID, got)
	}
	// Roll the claim back to open so it returns to the ready frontier.
	if err := task.Store.SettleIntentClaim(intentID, token, "open"); err != nil {
		t.Fatal(err)
	}

	// 2. Trip the host's cooldown (threshold failures within the window).
	for i := 0; i < 3; i++ {
		e.health.observe(url, false)
	}
	if blocked, _ := e.health.blocked(host); !blocked {
		t.Fatal("host should be in cooldown after 3 failures")
	}
	if got, _, _ := e.claimNext(task, "w1"); got != nil {
		t.Fatalf("blocked target: claimNext must skip the intent, got #%d", got.ID)
	}
	// The intent is still open and claimable in principle — only the gate deferred it.
	if n, err := task.Store.CountReadyIntents(); err != nil || n != 1 {
		t.Fatalf("intent must remain ready while gated (n=%d err=%v)", n, err)
	}

	// 3. Cooldown elapses: the same intent becomes claimable again.
	e.health.clock = func() time.Time { return base.Add(61 * time.Second) }
	if blocked, _ := e.health.blocked(host); blocked {
		t.Fatal("cooldown must have expired")
	}
	got, _, _ = e.claimNext(task, "w1")
	if got == nil || got.ID != intentID {
		t.Fatalf("after cooldown: expected to claim intent #%d again, got %+v", intentID, got)
	}
}

// TestClaimNextDisabledGateNeverSkips proves the default path is inert: with the
// gate disabled, claimNext claims the intent even after failures are "observed"
// (which are no-ops on a nil tracker).
func TestClaimNextDisabledGateNeverSkips(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv(envHealthFails, "") // disabled

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if m.pg == nil {
		db.SkipNoPG(t)
	}

	task, err := m.CreateTaskWithOptions("no-gate check", "Audit app host", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })
	tid, _ := strconv.ParseInt(task.ID, 10, 64)

	root := fmt.Sprintf("nogate-%d.test", tid)
	host := "app." + root
	t.Cleanup(func() { _, _ = m.assets.DeleteByHost(host) })
	if _, err := m.assets.AddOperatorScope(tid, "root_domain", root, "declared root"); err != nil {
		t.Fatal(err)
	}
	assetID, err := m.assets.UpsertHTTPService(db.UpsertHTTPServiceReq{URL: "https://" + host + "/", TaskID: tid})
	if err != nil {
		t.Fatal(err)
	}
	intentID, err := task.Store.AddIntent(
		map[string]any{"summary": "probe", "asset_ids": []int64{assetID}}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}

	e := NewEngine(m)
	if e.health != nil {
		t.Fatal("gate must be disabled with ARTEX_TARGET_HEALTH_FAILS unset")
	}
	// Observing failures on a disabled tracker is a no-op; the intent is still claimed.
	e.health.observe("https://"+host+"/", false)
	if e.intentHealthBlocked(&db.Node{ID: intentID}) {
		t.Fatal("disabled gate must never report an intent as blocked")
	}
	got, _, _ := e.claimNext(task, "w1")
	if got == nil || got.ID != intentID {
		t.Fatalf("disabled gate: expected to claim intent #%d, got %+v", intentID, got)
	}
}
