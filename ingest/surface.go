// Package ingest turns a declared attack-surface description — an OpenAPI /
// Swagger specification, a Postman collection, or a directory/repository that
// contains such files — into a normalized, validated Surface that ARTEX can
// seed into the asset graph.
//
// Security model (mirrors agent/bbot_ingest.go, audit F10b): a specification is
// shaped by its author and by third parties, and its free text (titles,
// descriptions, examples) can carry instructions addressed to an AI. This
// package therefore reads only the typed, validated structural fields — HTTP
// method, path, server URL, parameter name and location — and keeps every piece
// of free text as an inert, Go-quoted string in Notes. Free text is never
// parsed, and never used for scope, routing, or an action. Nothing here is
// auto-scoped: Surface.Hosts are scope *candidates* the caller still puts
// through the normal scope/approval gate.
//
// Every parser in this package is pure: it reads its input bytes and nothing
// else (no network, no filesystem — except ScanDir, which only reads the tree
// it is pointed at through the caller's confinement).
package ingest

import (
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Kind identifies a source format.
type Kind string

const (
	KindOpenAPI Kind = "openapi" // OpenAPI 3.x or Swagger 2.0, JSON or YAML
	KindPostman Kind = "postman" // Postman Collection v2.x
	KindDir     Kind = "dir"     // a directory/repository tree of spec files
)

// Surface is the normalized result of ingesting one source.
type Surface struct {
	Kind      Kind       // the format that produced this surface
	Servers   []string   // declared base URLs, as written (may contain {variables})
	Endpoints []Endpoint // concrete request endpoints
	Notes     []string   // inert, Go-quoted free text — never used for scope/action
	Skipped   int        // structural items dropped for failing validation
}

// Endpoint is one request the specification declares, reduced to typed fields.
type Endpoint struct {
	Method string  // validated, upper-case HTTP method
	RawURL string  // absolute URL when a server base resolves it, else ""
	Path   string  // path template as written (e.g. /users/{id})
	Params []Param // typed parameters; free-text schemas are not expanded
	Source string  // provenance anchor (e.g. openapi:/paths/users/get)
}

// Param is one request parameter: its name and where it is carried. No default,
// example, or description is kept — those are free text.
type Param struct {
	Name string
	In   string // query | path | header | cookie | body
}

// httpMethods is the set of methods an endpoint may declare. A key outside this
// set in a paths/item object is not read as an operation.
var httpMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true,
	"DELETE": true, "HEAD": true, "OPTIONS": true, "TRACE": true,
}

// paramLocations is the set of valid parameter locations.
var paramLocations = map[string]bool{
	"query": true, "path": true, "header": true, "cookie": true, "body": true,
}

// hostRe validates a host label set the way agent ingestion does: lower-case
// letters, digits, dot and hyphen, up to the DNS name limit. An IP literal also
// matches (it is only dots and digits, or hex and colons handled by url.Parse).
var hostRe = regexp.MustCompile(`^[a-z0-9_.\-:%\[\]]{1,253}$`)

// normalizeMethod upper-cases a method token and returns it only if it is a
// known HTTP method.
func normalizeMethod(m string) (string, bool) {
	m = strings.ToUpper(strings.TrimSpace(m))
	if httpMethods[m] {
		return m, true
	}
	return "", false
}

// normalizeLocation lower-cases a parameter location and returns it only if it
// is one paramLocations knows. An unknown location drops the parameter.
func normalizeLocation(in string) (string, bool) {
	in = strings.ToLower(strings.TrimSpace(in))
	if paramLocations[in] {
		return in, true
	}
	return "", false
}

// inert wraps free text as a Go-quoted string so it can be stored and shown
// without ever being parsed or acted on. Empty text yields "".
func inert(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	return strconv.Quote(s)
}

// addNote appends non-empty inert free text to the surface.
func (s *Surface) addNote(text string) {
	if q := inert(text); q != "" {
		s.Notes = append(s.Notes, q)
	}
}

// addEndpoint validates and appends an endpoint. A bad method drops it and bumps
// Skipped; invalid params are dropped individually.
func (s *Surface) addEndpoint(method, rawURL, path, source string, params []Param) {
	m, ok := normalizeMethod(method)
	if !ok {
		s.Skipped++
		return
	}
	clean := make([]Param, 0, len(params))
	for _, p := range params {
		name := strings.TrimSpace(p.Name)
		loc, ok := normalizeLocation(p.In)
		if name == "" || !ok {
			continue
		}
		clean = append(clean, Param{Name: name, In: loc})
	}
	s.Endpoints = append(s.Endpoints, Endpoint{
		Method: m,
		RawURL: strings.TrimSpace(rawURL),
		Path:   strings.TrimSpace(path),
		Params: clean,
		Source: source,
	})
}

// addServer records a declared base URL as written. Blank entries are dropped.
func (s *Surface) addServer(raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	for _, e := range s.Servers {
		if e == raw {
			return
		}
	}
	s.Servers = append(s.Servers, raw)
}

// Hosts returns the validated, de-duplicated, sorted hosts named by the
// surface's server URLs and absolute endpoint URLs. These are scope
// *candidates*: the caller still passes them through the scope/approval gate.
// A server URL containing an unresolved {variable} in its authority is skipped,
// because the host it would reach is not known.
func (s *Surface) Hosts() []string {
	seen := map[string]bool{}
	for _, raw := range s.Servers {
		if h, ok := hostFromURL(raw); ok {
			seen[h] = true
		}
	}
	for _, ep := range s.Endpoints {
		if ep.RawURL == "" {
			continue
		}
		if h, ok := hostFromURL(ep.RawURL); ok {
			seen[h] = true
		}
	}
	out := make([]string, 0, len(seen))
	for h := range seen {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// AssetSeed is a backend-neutral asset to register from a surface: an HTTP
// service (a server base) or an endpoint (a path+method with its parameters).
// It carries only host-resolvable URLs; the caller maps it to its own asset
// type. It is the single mapping both the agent tool and the server import
// endpoint use, so they stay in step.
type AssetSeed struct {
	Type   string  // "service" | "endpoint"
	URL    string  // absolute, host-resolvable URL
	Method string  // endpoint only
	Params []Param // endpoint only
}

// AssetSeeds maps the surface to seeds using only typed, host-resolvable fields:
// each server base with a known host becomes a service, each endpoint whose URL
// resolves to a host becomes an endpoint seed with its parameters. An endpoint
// without a resolvable host (path-only, or a {variable} base) is not a seed and
// is counted in unresolved — never guessed into a host. Free text is not read.
func (s Surface) AssetSeeds() (seeds []AssetSeed, unresolved int) {
	for _, sv := range s.Servers {
		if _, ok := hostFromURL(sv); ok {
			seeds = append(seeds, AssetSeed{Type: "service", URL: sv})
		}
	}
	for _, ep := range s.Endpoints {
		if ep.RawURL == "" {
			unresolved++
			continue
		}
		if _, ok := hostFromURL(ep.RawURL); !ok {
			unresolved++
			continue
		}
		seeds = append(seeds, AssetSeed{
			Type:   "endpoint",
			URL:    ep.RawURL,
			Method: ep.Method,
			Params: append([]Param(nil), ep.Params...),
		})
	}
	return seeds, unresolved
}

// URLHost returns the validated lower-case host of an absolute URL and whether
// one is present. It is the same check Hosts() applies, exported for callers
// that map a surface into assets and need to know, per URL, whether a real host
// resolves (a {variable} authority yields false).
func URLHost(raw string) (string, bool) { return hostFromURL(raw) }

// hostFromURL parses a base/endpoint URL and returns its lower-case host when it
// is present and well-formed. A URL whose authority still holds a {variable} is
// rejected: substituting it could reach any host, so it is not a known target.
func hostFromURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	// A scheme-relative or path-only value has no host to scope.
	if !strings.Contains(raw, "://") {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", false
	}
	if strings.ContainsAny(host, "{}") {
		return "", false
	}
	if !hostRe.MatchString(host) {
		return "", false
	}
	return host, true
}

// joinServerPath resolves an endpoint's absolute URL from a server base and a
// path template. It returns "" when no usable absolute URL can be formed (no
// server, or the server base is relative). The path's {placeholders} are kept
// verbatim; the result is a template, not a URL to dial.
func joinServerPath(server, path string) string {
	server = strings.TrimSpace(server)
	path = strings.TrimSpace(path)
	if server == "" || !strings.Contains(server, "://") {
		return ""
	}
	if path == "" {
		return server
	}
	return strings.TrimRight(server, "/") + "/" + strings.TrimLeft(path, "/")
}
