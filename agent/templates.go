package agent

import (
	"encoding/json"
	"sort"
	"strings"
)

// Plan #15: task templates (playbooks). A template is an ordered set of
// exploration-direction seeds for a common engagement shape (web app, API,
// network host, Active Directory, external recon). spawn_from_template turns
// one into a batch of intents in a single call, each pre-tagged with a phase
// and a per-run turn budget (plan #4) and a priority, so the planner does not
// have to hand-write the same opening moves every engagement.
//
// The registry and the template→intents transform are deliberately pure (no DB,
// no network): they are unit-tested directly. The tool wiring in tools.go reuses
// addOneIntent, so every spawned intent goes through the same scope/lease/dedup
// gates as a hand-written add_intent.

// templateIntent is one seed direction inside a template.
type templateIntent struct {
	Summary     string
	Phase       string
	Priority    int
	BudgetTurns int
}

// taskTemplate is a named playbook: an ordered list of seed directions.
type taskTemplate struct {
	Name        string
	Description string
	Intents     []templateIntent
}

// builtinTemplates holds the shipped playbooks, keyed by their canonical name.
// Keep summaries as clear one-sentence directions (what to do + why); the phase
// drives adaptive budgeting (recon/scan get a tighter per-run cap than exploit).
var builtinTemplates = map[string]taskTemplate{
	"web-app": {
		Name:        "web-app",
		Description: "Web application assessment: recon → fingerprint → auth/access control → injection → business logic.",
		Intents: []templateIntent{
			{Summary: "Map the web application's surface: crawl routes, parameters, and auth-gated vs public areas to build the test inventory.", Phase: "recon", Priority: 7, BudgetTurns: 10},
			{Summary: "Fingerprint the exact server/framework/library versions and record the stack (WAF, rate-limit, proxy) as facts for later CVE leads.", Phase: "scan", Priority: 6, BudgetTurns: 12},
			{Summary: "Test authentication and access control: session handling, privilege boundaries, IDOR/BOLA on object references, and horizontal/vertical escalation.", Phase: "exploit", Priority: 6},
			{Summary: "Probe injection sinks (SQLi, command, template, XSS) on reachable parameters, proving each with a concrete PoC rather than a version guess.", Phase: "exploit", Priority: 5},
			{Summary: "Examine business-logic flows (price/quantity tampering, workflow bypass, race conditions) that scanners miss.", Phase: "exploit", Priority: 4},
		},
	},
	"api": {
		Name:        "api",
		Description: "REST/GraphQL API assessment: endpoint discovery → auth → object-level authz → injection → abuse limits.",
		Intents: []templateIntent{
			{Summary: "Discover API endpoints and shapes from specs, JS bundles, and traffic; enumerate methods and expected parameters.", Phase: "recon", Priority: 7, BudgetTurns: 10},
			{Summary: "Test API authentication and token handling: missing auth, weak JWT verification, token reuse, and scope confusion.", Phase: "exploit", Priority: 6},
			{Summary: "Test object-level and function-level authorization (BOLA/IDOR, BFLA) by mutating identifiers across tenant/user boundaries.", Phase: "exploit", Priority: 6},
			{Summary: "Probe injection and mass-assignment on API parameters and JSON bodies, proving impact with a concrete request/response.", Phase: "exploit", Priority: 5},
			{Summary: "Check rate limiting, resource exhaustion, and excessive data exposure on high-value endpoints.", Phase: "scan", Priority: 4, BudgetTurns: 12},
		},
	},
	"network-host": {
		Name:        "network-host",
		Description: "Network host assessment: service enumeration → version→CVE leads → weak auth → verified exploitation.",
		Intents: []templateIntent{
			{Summary: "Enumerate open ports and identify each service with its exact version; record the service/version facts for CVE enrichment.", Phase: "scan", Priority: 7, BudgetTurns: 15},
			{Summary: "Turn exact service versions into CVE leads, then prove reachability — a version match is a lead, not a finding, until exploited or verified.", Phase: "exploit", Priority: 6},
			{Summary: "Test default and weak credentials on exposed auth services (SSH, RDP, databases, admin panels).", Phase: "exploit", Priority: 5},
			{Summary: "Attempt verified exploitation of the strongest lead and capture evidence of access or impact.", Phase: "exploit", Priority: 5},
		},
	},
	"ad": {
		Name:        "ad",
		Description: "Active Directory assessment: domain recon → Kerberos attacks → ACL/delegation → lateral/privesc leads.",
		Intents: []templateIntent{
			{Summary: "Enumerate the domain: users, groups, computers, trusts, and privileged group membership to map the attack surface.", Phase: "recon", Priority: 7, BudgetTurns: 12},
			{Summary: "Run Kerberos attacks (AS-REP roasting of pre-auth-disabled accounts, Kerberoasting of service accounts) and crack retrieved hashes offline.", Phase: "exploit", Priority: 6},
			{Summary: "Analyze ACLs and delegation (unconstrained/constrained/RBCD, dangerous ACEs) for privilege-escalation paths to high-value principals.", Phase: "exploit", Priority: 6},
			{Summary: "Chase lateral-movement and privesc leads from recovered credentials toward Domain Admin or a defined objective, capturing proof at each hop.", Phase: "exploit", Priority: 5},
		},
	},
	"external-recon": {
		Name:        "external-recon",
		Description: "External attack-surface recon: asset discovery → exposure triage → leaked-secret hunting.",
		Intents: []templateIntent{
			{Summary: "Discover the external attack surface: subdomains, hosts, and exposed services across the in-scope roots.", Phase: "recon", Priority: 7, BudgetTurns: 12},
			{Summary: "Triage exposed services and panels for risky defaults, stale deployments, and unauthenticated access worth deeper testing.", Phase: "scan", Priority: 6, BudgetTurns: 12},
			{Summary: "Hunt leaked secrets and credentials in public artifacts (repos, buckets, JS) tied to the in-scope assets.", Phase: "recon", Priority: 5, BudgetTurns: 10},
		},
	},
}

// canonTemplateName normalizes a requested name so "Web App", "web_app" and
// "webapp" all resolve to "web-app", and common aliases map to a shipped name.
func canonTemplateName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.NewReplacer(" ", "-", "_", "-").Replace(s)
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	switch s {
	case "webapp", "web", "webapplication", "web-application":
		return "web-app"
	case "rest", "graphql", "api-recon":
		return "api"
	case "host", "network", "network-service", "service":
		return "network-host"
	case "active-directory", "ad-enum", "domain", "kerberos":
		return "ad"
	case "recon", "external", "asm", "attack-surface":
		return "external-recon"
	}
	return s
}

// lookupTemplate resolves a (possibly aliased) template name to a shipped template.
func lookupTemplate(name string) (taskTemplate, bool) {
	tt, ok := builtinTemplates[canonTemplateName(name)]
	return tt, ok
}

// templateNames returns the canonical template names, sorted, for listing/errors.
func templateNames() []string {
	names := make([]string, 0, len(builtinTemplates))
	for n := range builtinTemplates {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// toIntentItems expands a template into intentItems ready for addOneIntent. The
// given assetIDs (which targets the playbook runs against) are applied to every
// seed; an empty slice yields top-level intents anchored to the origin fact. An
// optional priorityBias is added to each seed's priority (clamped to 0..10) so a
// caller can raise or lower the whole playbook at once.
func (tt taskTemplate) toIntentItems(assetIDs []json.RawMessage, priorityBias int) []intentItem {
	items := make([]intentItem, 0, len(tt.Intents))
	for _, seed := range tt.Intents {
		pr := seed.Priority + priorityBias
		if pr < 0 {
			pr = 0
		}
		if pr > 10 {
			pr = 10
		}
		items = append(items, intentItem{
			Summary:     seed.Summary,
			AssetIDs:    assetIDs,
			Priority:    pr,
			Phase:       seed.Phase,
			BudgetTurns: seed.BudgetTurns,
		})
	}
	return items
}
