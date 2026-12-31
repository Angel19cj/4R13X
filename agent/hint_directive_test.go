package agent

import "testing"

// hintDirective must classify bracketed/TYPE= control tags and leave untagged
// hints as plain advisories (plan #13).
func TestHintDirective(t *testing.T) {
	cases := []struct {
		text     string
		wantDir  string
		wantPrio string
	}{
		{"[DIRECTIVE] focus on the login endpoint", "directive", ""},
		{"[FORBID] do not touch the payment host", "forbid", ""},
		{"[FORBID=scope] never scan 10.0.0.0/8", "forbid", ""},
		{"[PRIORITY=high] the admin panel is the goal", "priority", "high"},
		{"[HINT TYPE=INSTRUCTION PRIORITY=high] escalate via sudo", "directive", "high"},
		{"[INFO] the WAF is Cloudflare", "info", ""},
		{"[NOTE] creds rotate nightly", "info", ""},
		{"just a plain operator note with no tag", "", ""},
		{"a sentence mentioning priority but no bracket", "", ""},
	}
	for _, c := range cases {
		gotDir, gotPrio := hintDirective(c.text)
		if gotDir != c.wantDir || gotPrio != c.wantPrio {
			t.Errorf("hintDirective(%q) = (%q,%q), want (%q,%q)", c.text, gotDir, gotPrio, c.wantDir, c.wantPrio)
		}
	}
}
