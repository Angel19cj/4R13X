package server

import (
	"testing"

	"github.com/Autumn-27/artex/db"
)

// TestClaimNextPipelineOrdersPhases drives the real claim path against live
// PostgreSQL to prove plan #7 end to end. The later-phase intents are given
// HIGHER priority than recon, so without the gate the frontier would hand them
// out first; the gate must still force recon → scan → exploit. An untagged intent
// is never gated. Each claim is settled 'done' so the phase can drain.
func TestClaimNextPipelineOrdersPhases(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv("ARTEX_PIPELINE_MODE", "1")
	t.Setenv(envHealthFails, "") // keep the health gate out of this test

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if m.pg == nil {
		db.SkipNoPG(t)
	}

	task, err := m.CreateTaskWithOptions("pipeline check", "Audit in phases", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })

	add := func(phase string, priority int) int64 {
		p := map[string]any{"summary": phase + " work"}
		if phase != "" {
			p["phase"] = phase
		}
		id, err := task.Store.AddIntent(p, priority, nil, "planner")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Priorities are inverted vs. phase order on purpose: exploit(9) > scan(8) >
	// recon(2). ReadyFrontier would offer exploit first; the gate must override.
	exploit := add("exploit", 9)
	scan := add("scan", 8)
	recon := add("recon", 2)

	e := NewEngine(m)
	if !e.pipeline {
		t.Fatal("ARTEX_PIPELINE_MODE=1 must enable pipeline mode")
	}
	claim := func() *db.Node {
		got, token, _ := e.claimNext(task, "w1")
		if got != nil {
			if err := task.Store.SettleIntentClaim(got.ID, token, "done"); err != nil {
				t.Fatal(err)
			}
		}
		return got
	}

	// recon is claimed first even though exploit/scan rank higher in the frontier.
	if got := claim(); got == nil || got.ID != recon {
		t.Fatalf("gate must force recon #%d first (not the higher-priority later phases), got %+v", recon, got)
	}
	// recon drained → scan opens; exploit still deferred despite higher priority.
	if got := claim(); got == nil || got.ID != scan {
		t.Fatalf("after recon drains, expected scan #%d, got %+v", scan, got)
	}
	// scan drained → exploit opens.
	if got := claim(); got == nil || got.ID != exploit {
		t.Fatalf("after scan drains, expected exploit #%d, got %+v", exploit, got)
	}
	if got := claim(); got != nil {
		t.Fatalf("frontier should be empty, got #%d", got.ID)
	}
}

// TestClaimNextPipelineUntaggedNotGated proves an intent with no phase tag is
// claimable regardless of which phase is active — it is never deferred by the
// gate, so an untagged plan never strands under pipeline mode.
func TestClaimNextPipelineUntaggedNotGated(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv("ARTEX_PIPELINE_MODE", "1")
	t.Setenv(envHealthFails, "")

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if m.pg == nil {
		db.SkipNoPG(t)
	}
	task, err := m.CreateTaskWithOptions("untagged check", "Audit", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })

	// A recon intent (an active known phase) is present, and an untagged intent
	// with HIGHER priority. The untagged intent must be claimed first — it is never
	// deferred by the gate — while recon remains open and active.
	recon, err := task.Store.AddIntent(map[string]any{"summary": "r", "phase": "recon"}, 1, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	untagged, err := task.Store.AddIntent(map[string]any{"summary": "u"}, 9, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(m)
	got, _, _ := e.claimNext(task, "w1")
	if got == nil || got.ID != untagged {
		t.Fatalf("untagged intent #%d must be claimable while recon is active, got %+v", untagged, got)
	}
	// recon is still open (untouched) — the untagged claim did not require draining it.
	if n, err := task.Store.CountReadyIntents(); err != nil || n != 1 {
		t.Fatalf("recon #%d must still be ready (n=%d err=%v)", recon, n, err)
	}
}

// TestClaimNextPipelineDisabledClaimsAnyPhase proves the default path is inert:
// with pipeline mode off, a later-phase intent is claimed even when an earlier
// phase is also ready (no ordering imposed).
func TestClaimNextPipelineDisabledClaimsAnyPhase(t *testing.T) {
	skipWithoutDSN(t)
	t.Setenv("ARTEX_PIPELINE_MODE", "")
	t.Setenv(envHealthFails, "")

	m, err := NewManager(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	if m.pg == nil {
		db.SkipNoPG(t)
	}
	task, err := m.CreateTaskWithOptions("no-pipeline", "Audit", db.TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = m.DeleteTask(task.ID, DeleteTaskOptions{}) })

	// Only an exploit intent is present; with the gate off it must be claimed
	// immediately (no earlier phase to wait for).
	exploit, err := task.Store.AddIntent(map[string]any{"summary": "e", "phase": "exploit"}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	e := NewEngine(m)
	if e.pipeline {
		t.Fatal("pipeline must be off")
	}
	if got := e.pipelineMinActivePhase(task); got != -1 {
		t.Fatalf("disabled gate min phase = %d, want -1", got)
	}
	got, _, _ := e.claimNext(task, "w1")
	if got == nil || got.ID != exploit {
		t.Fatalf("disabled gate: expected to claim exploit #%d, got %+v", exploit, got)
	}
}
