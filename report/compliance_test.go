package report

import (
	"strings"
	"testing"
)

func TestLookupCompliance(t *testing.T) {
	cases := []struct {
		vulnClass, name string
		wantOWASP       string
		wantMatch       bool
	}{
		{"sqli", "Login SQL injection", "A03:2021 Injection", true},
		{"idor", "Access another user's invoice", "A01:2021 Broken Access Control", true},
		{"", "Reflected XSS in search", "A03:2021 Injection", true},
		{"ssrf", "", "A10:2021 SSRF", true},
		{"jwt", "alg=none bypass", "A07:2021 Identification and Authentication Failures", true},
		{"unknownthing", "totally novel issue", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		got, ok := LookupCompliance(c.vulnClass, c.name)
		if ok != c.wantMatch {
			t.Errorf("LookupCompliance(%q,%q) match=%v want %v", c.vulnClass, c.name, ok, c.wantMatch)
			continue
		}
		if ok && got.OWASP != c.wantOWASP {
			t.Errorf("LookupCompliance(%q,%q) OWASP=%q want %q", c.vulnClass, c.name, got.OWASP, c.wantOWASP)
		}
	}
}

func TestWriteComplianceSection(t *testing.T) {
	var b strings.Builder
	fs := []findingView{
		{VulnClass: "sqli", Name: "SQLi in /login"},
		{VulnClass: "mystery", Name: "weird thing"},
	}
	writeComplianceSection(&b, fs)
	out := b.String()
	if !strings.Contains(out, "## Compliance mapping") {
		t.Error("missing heading")
	}
	if !strings.Contains(out, "CWE-89") {
		t.Error("expected SQLi CWE in table")
	}
	if !strings.Contains(out, "Controls touched") {
		t.Error("expected roll-up")
	}
	if !strings.Contains(out, "no mapped control") {
		t.Error("expected unmapped note for the mystery finding")
	}
}

func TestComplianceOffByDefault(t *testing.T) {
	base := Markdown(Input{Title: "t"})
	if strings.Contains(base, "Compliance mapping") {
		t.Error("compliance section must be off by default")
	}
}
