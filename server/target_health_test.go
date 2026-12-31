package server

import (
	"testing"
	"time"
)

// With ARTEX_TARGET_HEALTH_FAILS unset the tracker is disabled: newTargetHealth
// returns nil and every method is a safe no-op, so the engine behaves exactly as
// before (no host is ever gated, no observation changes anything).
func TestTargetHealthDisabledByDefault(t *testing.T) {
	t.Setenv(envHealthFails, "")
	if th := newTargetHealth(); th != nil {
		t.Fatalf("unset ARTEX_TARGET_HEALTH_FAILS must disable the gate, got %+v", th)
	}
	var th *targetHealth // nil receiver
	th.observe("example.com", false)
	if blocked, _ := th.blocked("example.com"); blocked {
		t.Fatal("a disabled (nil) tracker must never block a host")
	}
}

func TestTargetHealthInvalidConfigDisabled(t *testing.T) {
	for _, v := range []string{"0", "-3", "abc", " "} {
		t.Setenv(envHealthFails, v)
		if th := newTargetHealth(); th != nil {
			t.Fatalf("FAILS=%q must disable the gate", v)
		}
	}
}

func TestTargetHealthConfigClampAndDefaults(t *testing.T) {
	t.Setenv(envHealthFails, "999999")
	t.Setenv(envHealthWindow, "")
	t.Setenv(envHealthCooldown, "")
	th := newTargetHealth()
	if th == nil {
		t.Fatal("positive FAILS must enable the gate")
	}
	if th.fails != maxHealthFails {
		t.Fatalf("fails clamp: got %d want %d", th.fails, maxHealthFails)
	}
	if th.window != defHealthWindow || th.cooldown != defHealthCooldown {
		t.Fatalf("defaults: window=%s cooldown=%s", th.window, th.cooldown)
	}

	t.Setenv(envHealthFails, "3")
	t.Setenv(envHealthWindow, "30")
	t.Setenv(envHealthCooldown, "15")
	th = newTargetHealth()
	if th.fails != 3 || th.window != 30*time.Second || th.cooldown != 15*time.Second {
		t.Fatalf("config read: fails=%d window=%s cooldown=%s", th.fails, th.window, th.cooldown)
	}
}

// The core state machine: threshold failures inside the window open a time-boxed
// cooldown; the cooldown always expires (no permanent stranding); a success
// clears the streak and any cooldown; failures aged out of the window do not
// accumulate toward the threshold.
func TestTargetHealthCooldownAndRecovery(t *testing.T) {
	t.Setenv(envHealthFails, "3")
	t.Setenv(envHealthWindow, "30")
	t.Setenv(envHealthCooldown, "15")
	th := newTargetHealth()

	now := time.Unix(1_700_000_000, 0)
	th.clock = func() time.Time { return now }

	// Two failures: below the threshold, still eligible.
	th.observe("h", false)
	th.observe("h", false)
	if blocked, _ := th.blocked("h"); blocked {
		t.Fatal("2 failures (< threshold 3) must not block")
	}
	// Third failure within the window: cooldown opens.
	th.observe("h", false)
	blocked, rem := th.blocked("h")
	if !blocked || rem != 15*time.Second {
		t.Fatalf("3rd failure must open a 15s cooldown, got blocked=%v rem=%s", blocked, rem)
	}
	// Still blocked just before expiry, eligible again once it elapses.
	now = now.Add(14 * time.Second)
	if blocked, _ := th.blocked("h"); !blocked {
		t.Fatal("must still be blocked 1s before cooldown end")
	}
	now = now.Add(2 * time.Second)
	if blocked, _ := th.blocked("h"); blocked {
		t.Fatal("cooldown must expire — a host always returns to eligible")
	}

	// A productive response clears any streak and active cooldown immediately.
	th.observe("h", false)
	th.observe("h", false)
	th.observe("h", false)
	if blocked, _ := th.blocked("h"); !blocked {
		t.Fatal("re-tripped cooldown expected")
	}
	th.observe("h", true)
	if blocked, _ := th.blocked("h"); blocked {
		t.Fatal("a success must clear the cooldown")
	}
}

func TestTargetHealthWindowExpiry(t *testing.T) {
	t.Setenv(envHealthFails, "3")
	t.Setenv(envHealthWindow, "30")
	t.Setenv(envHealthCooldown, "15")
	th := newTargetHealth()
	now := time.Unix(1_700_000_000, 0)
	th.clock = func() time.Time { return now }

	th.observe("h", false) // t=0
	now = now.Add(20 * time.Second)
	th.observe("h", false) // t=20
	now = now.Add(20 * time.Second)
	th.observe("h", false) // t=40: the t=0 failure has aged out (>30s window), only 2 remain
	if blocked, _ := th.blocked("h"); blocked {
		t.Fatal("stale failures outside the window must not accumulate to the threshold")
	}
}

func TestTargetHealthPerHostIsolation(t *testing.T) {
	t.Setenv(envHealthFails, "2")
	t.Setenv(envHealthWindow, "30")
	t.Setenv(envHealthCooldown, "15")
	th := newTargetHealth()
	now := time.Unix(1_700_000_000, 0)
	th.clock = func() time.Time { return now }
	th.observe("a.com", false)
	th.observe("a.com", false)
	if blocked, _ := th.blocked("a.com"); !blocked {
		t.Fatal("a.com should be blocked")
	}
	if blocked, _ := th.blocked("b.com"); blocked {
		t.Fatal("b.com must be unaffected by a.com's failures")
	}
}

func TestHealthHostNormalization(t *testing.T) {
	cases := map[string]string{
		"https://App.Example.com:8443/path": "app.example.com",
		"http://10.0.0.5/":                  "10.0.0.5",
		"example.com:80":                    "example.com",
		"EXAMPLE.com.":                      "example.com",
		"  host.local  ":                    "host.local",
		"":                                  "",
		"   ":                               "",
	}
	for in, want := range cases {
		if got := healthHost(in); got != want {
			t.Errorf("healthHost(%q) = %q, want %q", in, got, want)
		}
	}
}
