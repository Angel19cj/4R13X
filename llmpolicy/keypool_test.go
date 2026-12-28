package llmpolicy

import (
	"errors"
	"testing"
)

func TestParseKeyPool(t *testing.T) {
	got := ParseKeyPool(" sk-a, sk-b\nsk-c\tsk-a  sk-b ")
	want := []string{"sk-a", "sk-b", "sk-c"} // trimmed, split on mixed seps, deduped, ordered
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if len(ParseKeyPool("   ")) != 0 {
		t.Error("blank pool should be empty")
	}
}

func TestKeyPoolRotation(t *testing.T) {
	p := NewKeyPool([]string{"k1", "k2", "k3"})
	if p.Current() != "k1" {
		t.Fatalf("start = %q", p.Current())
	}
	// A 429 is key-specific → rotate.
	if !p.RotateOn(errors.New("HTTP 429 Too Many Requests")) {
		t.Fatal("should rotate on 429")
	}
	if p.Current() != "k2" {
		t.Errorf("after rotate = %q", p.Current())
	}
	// A malformed 400 is not key-specific → no rotate.
	if p.RotateOn(errors.New("status 400 malformed json")) {
		t.Error("should not rotate on a malformed 400")
	}
	if p.Current() != "k2" {
		t.Errorf("cursor moved on a non-rotating error: %q", p.Current())
	}
	// Advance wraps around.
	p.Advance() // k3
	if got := p.Advance(); got != "k1" {
		t.Errorf("wrap = %q, want k1", got)
	}
}

func TestKeyPoolSingleKeyNeverRotates(t *testing.T) {
	p := NewKeyPool([]string{"only"})
	if p.RotateOn(errors.New("HTTP 429")) {
		t.Error("a single-key pool must never rotate")
	}
	if p.Current() != "only" {
		t.Errorf("current = %q", p.Current())
	}
}

func TestShouldRotateKey(t *testing.T) {
	rotate := []string{"HTTP 429", "status 402 insufficient_quota", "HTTP 401 invalid api key"}
	for _, m := range rotate {
		if !ShouldRotateKey(errors.New(m)) {
			t.Errorf("expected rotate on %q", m)
		}
	}
	noRotate := []string{"status 400 malformed", "HTTP 500 server error", "content_policy_violation"}
	for _, m := range noRotate {
		if ShouldRotateKey(errors.New(m)) {
			t.Errorf("expected no rotate on %q", m)
		}
	}
	if ShouldRotateKey(nil) {
		t.Error("nil never rotates")
	}
}
