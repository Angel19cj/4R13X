package report

import (
	"encoding/json"
	"strings"

	"github.com/Autumn-27/artex/db"
)

// Gap #2 vs Strix: emit findings as SARIF 2.1.0 so a GitHub Action (or any CI
// that speaks SARIF) can render them as inline PR annotations and gate the
// merge. SARIF is derived from the same confirmed-findings view as the Markdown
// report: a finding triaged as false positive / duplicate / ignored is not a
// vulnerability of the task and is not emitted.

const (
	sarifVersion = "2.1.0"
	sarifSchema  = "https://raw.githubusercontent.com/oasis-tcs/sarif-spec/master/Schemata/sarif-schema-2.1.0.json"
	sarifToolURL = "https://github.com/Angel19cj/ARTEX"
)

// sarifDoc and its nested types model just the slice of SARIF 2.1.0 ARTEX emits.
type sarifDoc struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}

type sarifRun struct {
	Tool    sarifTool     `json:"tool"`
	Results []sarifResult `json:"results"`
}

type sarifTool struct {
	Driver sarifDriver `json:"driver"`
}

type sarifDriver struct {
	Name           string      `json:"name"`
	InformationURI string      `json:"informationUri"`
	Rules          []sarifRule `json:"rules"`
}

type sarifRule struct {
	ID               string          `json:"id"`
	Name             string          `json:"name,omitempty"`
	ShortDescription sarifText       `json:"shortDescription"`
	Properties       *sarifRuleProps `json:"properties,omitempty"`
}

type sarifRuleProps struct {
	Tags []string `json:"tags,omitempty"`
}

type sarifResult struct {
	RuleID  string    `json:"ruleId"`
	Level   string    `json:"level"`
	Message sarifText `json:"message"`
}

type sarifText struct {
	Text string `json:"text"`
}

// sarifLevel maps an ARTEX severity to a SARIF level. Critical and High are
// errors (they fail a gate); Medium is a warning; everything else is a note.
func sarifLevel(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "critical", "high":
		return "error"
	case "medium":
		return "warning"
	default:
		return "note"
	}
}

// ruleID derives a stable, SARIF-safe rule id from a finding's vulnerability
// class (falling back to its name), so the same class collapses to one rule.
func ruleID(vulnClass, name string) string {
	base := strings.TrimSpace(vulnClass)
	if base == "" {
		base = strings.TrimSpace(name)
	}
	if base == "" {
		base = "finding"
	}
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_' || r == '/':
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "finding"
	}
	return "artex/" + id
}

// SARIF renders the confirmed findings of in as a SARIF 2.1.0 document. The same
// triage exclusion as Markdown applies. Rules are de-duplicated by rule id and
// carry the finding's compliance tags (OWASP/CWE) when mapped.
func SARIF(in Input) string {
	var results []sarifResult
	rulesByID := map[string]sarifRule{}
	var ruleOrder []string

	for _, n := range in.Findings {
		v := parseFinding(n)
		if row, ok := in.Quality[n.ID]; ok && strings.TrimSpace(row.Status) != "" {
			v.Status = row.Status
		}
		if db.FindingStatusInvalidatesGoal(v.Status) {
			continue
		}
		name := nz(v.Name, nz(v.VulnClass, "Uncategorized"))
		id := ruleID(v.VulnClass, v.Name)
		if _, seen := rulesByID[id]; !seen {
			rule := sarifRule{
				ID:               id,
				Name:             nz(v.VulnClass, name),
				ShortDescription: sarifText{Text: name},
			}
			if c, ok := LookupCompliance(v.VulnClass, v.Name); ok {
				var tags []string
				if c.OWASP != "" {
					tags = append(tags, c.OWASP)
				}
				if c.CWE != "" {
					tags = append(tags, c.CWE)
				}
				if len(tags) > 0 {
					rule.Properties = &sarifRuleProps{Tags: tags}
				}
			}
			rulesByID[id] = rule
			ruleOrder = append(ruleOrder, id)
		}
		msg := name
		if s := strings.TrimSpace(v.Summary); s != "" {
			msg = name + ": " + s
		}
		results = append(results, sarifResult{
			RuleID:  id,
			Level:   sarifLevel(v.Severity),
			Message: sarifText{Text: msg},
		})
	}

	rules := make([]sarifRule, 0, len(ruleOrder))
	for _, id := range ruleOrder {
		rules = append(rules, rulesByID[id])
	}
	if results == nil {
		results = []sarifResult{}
	}

	doc := sarifDoc{
		Schema:  sarifSchema,
		Version: sarifVersion,
		Runs: []sarifRun{{
			Tool: sarifTool{Driver: sarifDriver{
				Name:           "ARTEX",
				InformationURI: sarifToolURL,
				Rules:          rules,
			}},
			Results: results,
		}},
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		// The document is built from strings only; marshaling cannot realistically
		// fail. Return a minimal valid SARIF rather than panic in a CI path.
		return `{"$schema":"` + sarifSchema + `","version":"` + sarifVersion + `","runs":[]}`
	}
	return string(b)
}
