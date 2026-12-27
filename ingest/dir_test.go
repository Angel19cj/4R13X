package ingest

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestScanFS(t *testing.T) {
	fsys := fstest.MapFS{
		"api/openapi.json":              {Data: []byte(openapi3JSON)},
		"collections/demo.postman.json": {Data: []byte(postmanCollection)},
		"README.md":                     {Data: []byte("# not a spec")},
		"config.yaml":                   {Data: []byte("name: just config\nport: 8080\n")},
		"node_modules/pkg/openapi.json": {Data: []byte(openapi3JSON)}, // must be skipped
		".git/HEAD":                     {Data: []byte("ref: refs/heads/main")},
	}
	s, err := ScanFS(fsys)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if s.Kind != KindDir {
		t.Errorf("kind = %q", s.Kind)
	}
	// Both real specs parsed; node_modules copy excluded.
	hosts := s.Hosts()
	if !contains(hosts, "api.example.com") {
		t.Errorf("hosts = %v", hosts)
	}
	if len(s.Endpoints) == 0 {
		t.Fatal("no endpoints merged")
	}
	// Endpoints carry file provenance.
	foundProv := false
	for _, ep := range s.Endpoints {
		if strings.HasPrefix(ep.Source, "api/openapi.json#") ||
			strings.HasPrefix(ep.Source, "collections/demo.postman.json#") {
			foundProv = true
		}
		if strings.HasPrefix(ep.Source, "node_modules/") {
			t.Errorf("node_modules spec was scanned: %q", ep.Source)
		}
	}
	if !foundProv {
		t.Errorf("endpoint provenance not tagged with file: %+v", s.Endpoints)
	}
}

func TestScanFSEmpty(t *testing.T) {
	s, err := ScanFS(fstest.MapFS{"x.txt": {Data: []byte("hi")}})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(s.Endpoints) != 0 || len(s.Servers) != 0 {
		t.Errorf("expected empty surface, got %+v", s)
	}
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
