package report

import (
	"fmt"
	"sort"
	"strings"
)

// Gap #5 vs Strix: map each finding to the compliance controls it bears on, so
// a report can be read against SOC 2, ISO 27001 and PCI DSS — the enterprise
// framing Strix Cloud sells. The mapping is a documented, versioned table keyed
// by a finding's vulnerability class (and, as a fallback, keywords in its name).
// It is advisory context in the report, never an input to scope or any action.

// ComplianceControls is the set of control references one finding maps to across
// frameworks. An empty field means "no specific control recorded for this
// framework"; it is rendered as an em dash.
type ComplianceControls struct {
	OWASP    string // OWASP Top 10:2021 category
	CWE      string // primary CWE
	SOC2     string // SOC 2 Trust Services Criteria
	ISO27001 string // ISO/IEC 27001:2022 Annex A control
	PCIDSS   string // PCI DSS v4.0 requirement
}

// complianceRule matches a finding when any of its tokens is a substring of the
// lower-cased "vulnclass name" text. Order matters: the first matching rule
// wins, so more specific rules precede general ones.
type complianceRule struct {
	tokens   []string
	controls ComplianceControls
}

// complianceTable maps common web/application vulnerability classes to controls.
// References use the stable identifiers of each framework; they are a starting
// point for an assessor, not a substitute for one.
var complianceTable = []complianceRule{
	{[]string{"sqli", "sql injection", "nosql"}, ComplianceControls{"A03:2021 Injection", "CWE-89", "CC6.1", "A.8.28 Secure coding", "6.2.4"}},
	{[]string{"command injection", "rce", "os command", "code injection", "ssti", "deserial"}, ComplianceControls{"A03:2021 Injection", "CWE-77/94", "CC6.1, CC6.6", "A.8.28 Secure coding", "6.2.4"}},
	{[]string{"xss", "cross-site scripting", "prototype pollution"}, ComplianceControls{"A03:2021 Injection", "CWE-79", "CC6.1", "A.8.28 Secure coding", "6.2.4"}},
	{[]string{"idor", "bola", "broken object", "privilege escal", "broken access", "authorization", "authz", "forced browsing"}, ComplianceControls{"A01:2021 Broken Access Control", "CWE-285/639", "CC6.1, CC6.3", "A.5.15 Access control", "7.2"}},
	{[]string{"auth", "session", "jwt", "credential", "login", "mfa", "session fixation"}, ComplianceControls{"A07:2021 Identification and Authentication Failures", "CWE-287", "CC6.1", "A.5.17 Authentication information", "8.3"}},
	{[]string{"ssrf"}, ComplianceControls{"A10:2021 SSRF", "CWE-918", "CC6.6", "A.8.22 Segregation of networks", "1.3"}},
	{[]string{"xxe"}, ComplianceControls{"A05:2021 Security Misconfiguration", "CWE-611", "CC6.1", "A.8.28 Secure coding", "6.2.4"}},
	{[]string{"csrf"}, ComplianceControls{"A01:2021 Broken Access Control", "CWE-352", "CC6.1", "A.8.28 Secure coding", "6.2.4"}},
	{[]string{"misconfig", "default credential", "exposed", "directory listing", "verbose error", "debug"}, ComplianceControls{"A05:2021 Security Misconfiguration", "CWE-16", "CC6.1, CC7.1", "A.8.9 Configuration management", "2.2"}},
	{[]string{"crypto", "tls", "ssl", "cipher", "cleartext", "sensitive data"}, ComplianceControls{"A02:2021 Cryptographic Failures", "CWE-311/327", "CC6.7", "A.8.24 Use of cryptography", "4.2"}},
	{[]string{"outdated", "vulnerable component", "dependency", "cve-", "known vuln"}, ComplianceControls{"A06:2021 Vulnerable and Outdated Components", "CWE-1104", "CC7.1", "A.8.8 Management of technical vulnerabilities", "6.3.3"}},
	{[]string{"logging", "monitoring", "audit"}, ComplianceControls{"A09:2021 Security Logging and Monitoring Failures", "CWE-778", "CC7.2", "A.8.15 Logging", "10.2"}},
	{[]string{"business logic", "race condition", "payment", "workflow"}, ComplianceControls{"A04:2021 Insecure Design", "CWE-840", "CC6.1", "A.8.27 Secure system architecture", "6.2.4"}},
	{[]string{"ssrf", "open redirect", "redirect"}, ComplianceControls{"A01:2021 Broken Access Control", "CWE-601", "CC6.1", "A.8.28 Secure coding", "6.2.4"}},
}

// LookupCompliance returns the control references for a finding's class and
// name, and whether a rule matched. The match is case-insensitive and looks at
// both the vulnerability class and the finding name.
func LookupCompliance(vulnClass, name string) (ComplianceControls, bool) {
	hay := strings.ToLower(strings.TrimSpace(vulnClass) + " " + strings.TrimSpace(name))
	if strings.TrimSpace(hay) == "" {
		return ComplianceControls{}, false
	}
	for _, r := range complianceTable {
		for _, tok := range r.tokens {
			if strings.Contains(hay, tok) {
				return r.controls, true
			}
		}
	}
	return ComplianceControls{}, false
}

// writeComplianceSection renders a "Compliance mapping" section: a per-finding
// control table and a de-duplicated roll-up of every framework control touched.
// Findings with no mapped control are listed so the gap is explicit.
func writeComplianceSection(b *strings.Builder, fs []findingView) {
	if len(fs) == 0 {
		return
	}
	b.WriteString("## Compliance mapping\n\n")
	b.WriteString("Advisory mapping of findings to framework controls (OWASP Top 10:2021, CWE, SOC 2, ISO/IEC 27001:2022, PCI DSS v4.0). ")
	b.WriteString("Context for an assessor, not a certification.\n\n")
	b.WriteString("| Finding | OWASP | CWE | SOC 2 | ISO 27001 | PCI DSS |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")

	type setKey struct{ framework, value string }
	touched := map[setKey]bool{}
	var unmapped []string

	for _, f := range fs {
		name := nz(f.Name, "(unnamed)")
		c, ok := LookupCompliance(f.VulnClass, f.Name)
		if !ok {
			unmapped = append(unmapped, name)
			fmt.Fprintf(b, "| %s | — | — | — | — | — |\n", mdCell(name))
			continue
		}
		fmt.Fprintf(b, "| %s | %s | %s | %s | %s | %s |\n",
			mdCell(name), mdCell(nz(c.OWASP, "—")), mdCell(nz(c.CWE, "—")),
			mdCell(nz(c.SOC2, "—")), mdCell(nz(c.ISO27001, "—")), mdCell(nz(c.PCIDSS, "—")))
		for fw, v := range map[string]string{"OWASP": c.OWASP, "CWE": c.CWE, "SOC 2": c.SOC2, "ISO 27001": c.ISO27001, "PCI DSS": c.PCIDSS} {
			if strings.TrimSpace(v) != "" {
				touched[setKey{fw, v}] = true
			}
		}
	}

	// Roll-up of controls touched, grouped by framework.
	byFramework := map[string][]string{}
	for k := range touched {
		byFramework[k.framework] = append(byFramework[k.framework], k.value)
	}
	if len(byFramework) > 0 {
		b.WriteString("\n**Controls touched**\n\n")
		for _, fw := range []string{"OWASP", "CWE", "SOC 2", "ISO 27001", "PCI DSS"} {
			vals := byFramework[fw]
			if len(vals) == 0 {
				continue
			}
			sort.Strings(vals)
			fmt.Fprintf(b, "- **%s:** %s\n", fw, strings.Join(vals, "; "))
		}
	}
	if len(unmapped) > 0 {
		fmt.Fprintf(b, "\n%d finding(s) have no mapped control and need manual classification.\n", len(unmapped))
	}
	b.WriteString("\n")
}

// mdCell escapes a pipe so a value cannot break the table layout.
func mdCell(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}
