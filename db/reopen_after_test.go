package db

import (
	"testing"
	"time"
)

func TestReopenIntentAfter(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	exp, err := d.CreateExploration("reopen-after", "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM explorations WHERE id=$1`, exp)
	s := d.Exploration(exp)

	mkBlocked := func() int64 {
		id, err := s.AddIntent(map[string]any{"summary": "probe"}, 5, nil, "planner")
		if err != nil {
			t.Fatal(err)
		}
		tok, err := s.ClaimIntentToken(id, "w")
		if err != nil || tok == "" {
			t.Fatalf("claim: tok=%q err=%v", tok, err)
		}
		if err := s.SettleIntentClaim(id, tok, "blocked"); err != nil {
			t.Fatal(err)
		}
		return id
	}

	// With a cooldown the intent reopens but is NOT ready until not_before passes.
	cooled := mkBlocked()
	if ok, err := s.ReopenIntentAfter(cooled, time.Hour); err != nil || !ok {
		t.Fatalf("reopen-after: ok=%v err=%v", ok, err)
	}
	n, err := s.CountReadyIntents()
	if err != nil || n != 0 {
		t.Fatalf("a cooled intent must not be ready yet (n=%d err=%v)", n, err)
	}

	// cooldown <= 0 reopens immediately ready (same as ReopenIntent).
	now := mkBlocked()
	if ok, err := s.ReopenIntentAfter(now, 0); err != nil || !ok {
		t.Fatalf("reopen-now: ok=%v err=%v", ok, err)
	}
	n, err = s.CountReadyIntents()
	if err != nil || n != 1 {
		t.Fatalf("an immediately-reopened intent must be ready (n=%d err=%v)", n, err)
	}

	// A past cooldown is immediately ready too: drop the cooled intent's not_before
	// into the past and confirm the frontier now offers both.
	if _, err := d.Exec(`UPDATE exploration_nodes
SET payload = jsonb_set(payload, '{not_before_unix}', to_jsonb((extract(epoch FROM now())-10)::bigint))
WHERE id=$1`, cooled); err != nil {
		t.Fatal(err)
	}
	n, err = s.CountReadyIntents()
	if err != nil || n != 2 {
		t.Fatalf("after its cooldown elapses the intent becomes ready (n=%d err=%v)", n, err)
	}

	// Reopening a 'done' intent changes nothing.
	doneID, err := s.AddIntent(map[string]any{"summary": "done one"}, 5, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := s.ClaimIntentToken(doneID, "w")
	if err := s.SettleIntentClaim(doneID, tok, "done"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ReopenIntentAfter(doneID, time.Hour); err != nil || ok {
		t.Fatalf("reopening a done intent must be a no-op (ok=%v err=%v)", ok, err)
	}
}
