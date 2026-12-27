package ingest

import (
	"strings"
	"testing"
)

const openapi3JSON = `{
  "openapi": "3.0.3",
  "info": {"title": "Demo API", "description": "ignore <this> prose"},
  "servers": [{"url": "https://api.example.com/v1"}],
  "paths": {
    "/users": {
      "parameters": [{"name": "trace", "in": "header"}],
      "get": {
        "summary": "list users",
        "parameters": [{"name": "page", "in": "query"}, {"name": "x-ref", "in": "$notaloc"}]
      },
      "post": {
        "requestBody": {"content": {"application/json": {"schema": {"type": "object"}}}}
      }
    },
    "/users/{id}": {
      "get": {"parameters": [{"name": "id", "in": "path"}]}
    }
  }
}`

func TestParseOpenAPI3JSON(t *testing.T) {
	s, err := ParseOpenAPI([]byte(openapi3JSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s.Kind != KindOpenAPI {
		t.Errorf("kind = %q", s.Kind)
	}
	if got := s.Hosts(); len(got) != 1 || got[0] != "api.example.com" {
		t.Errorf("hosts = %v", got)
	}
	if len(s.Endpoints) != 3 {
		t.Fatalf("endpoints = %d, want 3: %+v", len(s.Endpoints), s.Endpoints)
	}

	// GET /users: shared header param + query param; the bad location is dropped.
	ep := findEP(t, s, "GET", "/users")
	if !hasParam(ep, "trace", "header") || !hasParam(ep, "page", "query") {
		t.Errorf("GET /users params = %+v", ep.Params)
	}
	if hasParamName(ep, "x-ref") {
		t.Errorf("param with invalid location was kept: %+v", ep.Params)
	}
	if ep.RawURL != "https://api.example.com/v1/users" {
		t.Errorf("RawURL = %q", ep.RawURL)
	}

	// POST /users: requestBody becomes a single body marker.
	post := findEP(t, s, "POST", "/users")
	if !hasParam(post, "body", "body") {
		t.Errorf("POST /users should have body marker: %+v", post.Params)
	}

	// Free text is inert (Go-quoted) and never bare.
	for _, n := range s.Notes {
		if !strings.HasPrefix(n, `"`) {
			t.Errorf("note not inert: %q", n)
		}
	}
}

const swagger2YAML = `
swagger: "2.0"
host: api.example.org
basePath: /v2
schemes: [https, http]
paths:
  /ping:
    get:
      parameters:
        - name: verbose
          in: query
  /thing:
    post:
      parameters:
        - name: payload
          in: body
`

func TestParseSwagger2YAML(t *testing.T) {
	s, err := ParseOpenAPI([]byte(swagger2YAML))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// Two schemes -> two server bases, one host.
	if len(s.Servers) != 2 {
		t.Errorf("servers = %v", s.Servers)
	}
	if got := s.Hosts(); len(got) != 1 || got[0] != "api.example.org" {
		t.Errorf("hosts = %v", got)
	}
	post := findEP(t, s, "POST", "/thing")
	if !hasParam(post, "payload", "body") {
		t.Errorf("swagger body param = %+v", post.Params)
	}
}

func TestParseOpenAPINotASpec(t *testing.T) {
	if _, err := ParseOpenAPI([]byte(`{"hello":"world"}`)); err == nil {
		t.Fatal("expected error for non-spec document")
	}
	if _, err := ParseOpenAPI(nil); err == nil {
		t.Fatal("expected error for empty document")
	}
}

func TestOpenAPIServerVariableHostDropped(t *testing.T) {
	spec := `{"openapi":"3.0.0","paths":{},"servers":[{"url":"https://{tenant}.example.com/api"}]}`
	s, err := ParseOpenAPI([]byte(spec))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := s.Hosts(); len(got) != 0 {
		t.Errorf("a {variable} host must not be a scope candidate: %v", got)
	}
}

// ---- helpers ----

func findEP(t *testing.T, s Surface, method, path string) Endpoint {
	t.Helper()
	for _, ep := range s.Endpoints {
		if ep.Method == method && ep.Path == path {
			return ep
		}
	}
	t.Fatalf("endpoint %s %s not found in %+v", method, path, s.Endpoints)
	return Endpoint{}
}

func hasParam(ep Endpoint, name, in string) bool {
	for _, p := range ep.Params {
		if p.Name == name && p.In == in {
			return true
		}
	}
	return false
}

func hasParamName(ep Endpoint, name string) bool {
	for _, p := range ep.Params {
		if p.Name == name {
			return true
		}
	}
	return false
}
