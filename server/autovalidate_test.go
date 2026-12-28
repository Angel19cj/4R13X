package server

import "testing"

// Plan item #5: the auto-validation severity gate and env config.

func TestAutoValidateQualifies(t *testing.T) {
	cases := []struct {
		sev, min string
		want     bool
	}{
		{"critical", "high", true},
		{"high", "high", true},
		{"medium", "high", false},
		{"low", "high", false},
		{"", "high", false},
		{"medium", "medium", true},
		{"low", "medium", false},
		{"critical", "critical", true},
		{"high", "critical", false},
		{"low", "low", true},
		{"info", "low", false},
	}
	for _, c := range cases {
		if got := autoValidateQualifies(c.sev, c.min); got != c.want {
			t.Errorf("autoValidateQualifies(%q, %q) = %v, want %v", c.sev, c.min, got, c.want)
		}
	}
}

func TestAutoValidateConfigFromEnv(t *testing.T) {
	// default: off, min severity high
	t.Setenv("ARTEX_AUTO_VALIDATE", "")
	t.Setenv("ARTEX_AUTO_VALIDATE_MIN_SEVERITY", "")
	if autoValidateEnabled() {
		t.Fatal("auto-validate must be off by default")
	}
	if autoValidateMinSeverity() != "high" {
		t.Fatalf("default min severity = %q, want high", autoValidateMinSeverity())
	}
	for _, on := range []string{"on", "1", "true", "YES"} {
		t.Setenv("ARTEX_AUTO_VALIDATE", on)
		if !autoValidateEnabled() {
			t.Fatalf("value %q should enable auto-validate", on)
		}
	}
	t.Setenv("ARTEX_AUTO_VALIDATE_MIN_SEVERITY", "Critical")
	if autoValidateMinSeverity() != "critical" {
		t.Fatalf("min severity = %q, want critical (lower-cased)", autoValidateMinSeverity())
	}
}
