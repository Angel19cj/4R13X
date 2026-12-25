// Package privacy implements a reversible tokenization gateway. Before target
// identifiers (registered secrets, in-scope hostnames and their subdomains, and
// IP addresses) are sent to an LLM provider, Mask replaces each with a stable,
// unique placeholder; Unmask restores the originals on the way back. Tokens are
// stable within a Gateway (the same value always maps to the same token), so a
// round trip through the model preserves meaning.
//
// This REDUCES exposure of a client's identifiers to the model provider; it
// does NOT guarantee it. Free-form prose can still describe a target, and only
// what is registered or looks like an IP is masked. It is a privacy aid, not a
// security boundary — the same honesty the comparable tools state about their
// own gateways.
package privacy

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
	"sync"
)

// minSecretLen guards against masking trivially short registered secrets (e.g.
// a one-character password) that would tokenize huge amounts of unrelated text.
const minSecretLen = 4

type kind string

const (
	kindSecret kind = "SECRET"
	kindHost   kind = "HOST"
	kindIP     kind = "IP"
)

var (
	ipv4Re = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	// Candidate IPv6 runs; every match is validated with net.ParseIP, so the
	// loose shape only needs to be a superset of real addresses.
	ipv6Re = regexp.MustCompile(`\b(?:[A-Fa-f0-9]{1,4}:){2,7}[A-Fa-f0-9]{1,4}\b|::1\b`)
)

// Gateway holds the reversible mapping for one scope (typically one task).
type Gateway struct {
	mu      sync.Mutex
	fwd     map[string]string // real value -> token
	rev     map[string]string // token -> real value
	counts  map[kind]int
	secrets []string // registered secrets, longest-first
	hosts   []string // registered in-scope hosts/domains, longest-first
}

// NewGateway returns an empty gateway.
func NewGateway() *Gateway {
	return &Gateway{fwd: map[string]string{}, rev: map[string]string{}, counts: map[kind]int{}}
}

// AddSecret registers a literal secret to always mask (credentials, tokens,
// keys). Values shorter than minSecretLen are ignored.
func (g *Gateway) AddSecret(s string) {
	s = strings.TrimSpace(s)
	if len(s) < minSecretLen {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.secrets = insertLongestFirst(g.secrets, s)
}

// AddScopeHost registers an in-scope hostname or domain; the host itself and
// any subdomain of it are masked. Case-insensitive.
func (g *Gateway) AddScopeHost(h string) {
	h = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(h), "."))
	if h == "" || !strings.Contains(h, ".") {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.hosts = insertLongestFirst(g.hosts, h)
}

func insertLongestFirst(list []string, v string) []string {
	for _, e := range list {
		if e == v {
			return list
		}
	}
	list = append(list, v)
	sort.SliceStable(list, func(i, j int) bool { return len(list[i]) > len(list[j]) })
	return list
}

// token returns the stable placeholder for a real value, minting one on first
// sight. Caller holds g.mu.
func (g *Gateway) token(k kind, value string) string {
	if t, ok := g.fwd[value]; ok {
		return t
	}
	g.counts[k]++
	t := fmt.Sprintf("[[ARTEX:%s:%d]]", k, g.counts[k])
	g.fwd[value] = t
	g.rev[t] = value
	return t
}

// Mask replaces registered secrets, in-scope hosts (and subdomains) and IP
// addresses in text with stable tokens. It is idempotent: already-masked text
// is unchanged, and a value seen before reuses its token.
func (g *Gateway) Mask(text string) string {
	g.mu.Lock()
	defer g.mu.Unlock()

	// 1) Secrets first (longest-first so a secret containing another wins).
	for _, s := range g.secrets {
		if strings.Contains(text, s) {
			text = strings.ReplaceAll(text, s, g.token(kindSecret, s))
		}
	}

	// 2) In-scope hosts and their subdomains, case-insensitive, preserving the
	// matched text so Unmask restores the original casing.
	for _, h := range g.hosts {
		re := regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)*` + regexp.QuoteMeta(h) + `\b`)
		text = re.ReplaceAllStringFunc(text, func(m string) string {
			if strings.HasPrefix(m, "[[ARTEX:") {
				return m
			}
			return g.token(kindHost, m)
		})
	}

	// 3) IP addresses (validated with net.ParseIP so loose regexes are safe).
	mask := func(m string) string {
		if net.ParseIP(m) == nil {
			return m
		}
		return g.token(kindIP, m)
	}
	text = ipv4Re.ReplaceAllStringFunc(text, mask)
	text = ipv6Re.ReplaceAllStringFunc(text, mask)
	return text
}

// Unmask restores every token in text to its original value. Tokens are
// replaced longest-first so no token is altered inside another.
func (g *Gateway) Unmask(text string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.rev) == 0 {
		return text
	}
	toks := make([]string, 0, len(g.rev))
	for t := range g.rev {
		toks = append(toks, t)
	}
	sort.SliceStable(toks, func(i, j int) bool { return len(toks[i]) > len(toks[j]) })
	for _, t := range toks {
		text = strings.ReplaceAll(text, t, g.rev[t])
	}
	return text
}

// Len reports how many distinct values the gateway currently masks.
func (g *Gateway) Len() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.rev)
}
