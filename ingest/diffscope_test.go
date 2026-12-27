package ingest

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"testing"
)

func mustZipFS(t *testing.T, data []byte) fs.FS {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip reader: %v", err)
	}
	return zr
}

func TestScanFSPaths(t *testing.T) {
	data := buildZip(t, map[string]string{
		"api/openapi.json":              openapi3JSON,
		"collections/demo.postman.json": postmanCollection,
		"README.md":                     "# prose",
		"node_modules/x/openapi.json":   openapi3JSON,
	})
	// Reuse the zip as a virtual fs.FS.
	fsys := mustZipFS(t, data)

	// A PR that only touched the OpenAPI spec and the readme.
	s, err := ScanFSPaths(fsys, []string{"./api/openapi.json", "README.md", "api/openapi.json"})
	if err != nil {
		t.Fatalf("scan paths: %v", err)
	}
	if !contains(s.Hosts(), "api.example.com") {
		t.Errorf("expected the OpenAPI host, got %v", s.Hosts())
	}
	// The postman collection was not in the diff, so its endpoints must be absent.
	for _, ep := range s.Endpoints {
		if ep.Source == "collections/demo.postman.json" {
			t.Error("a file outside the diff was scanned")
		}
	}
}

func TestScanFSPathsRejectsEscapesAndSkips(t *testing.T) {
	fsys := mustZipFS(t, buildZip(t, map[string]string{"api/openapi.json": openapi3JSON}))
	s, err := ScanFSPaths(fsys, []string{
		"../../etc/passwd",              // escapes root
		"node_modules/pkg/openapi.json", // skipped dir
		"notes.txt",                     // not a candidate file
	})
	if err != nil {
		t.Fatalf("scan paths: %v", err)
	}
	if len(s.Endpoints) != 0 || len(s.Servers) != 0 {
		t.Errorf("expected nothing scanned, got %+v", s)
	}
}

func TestCleanRel(t *testing.T) {
	cases := map[string]string{
		"./a/b.json":      "a/b.json",
		"/a/b.json":       "a/b.json",
		"a/../b.json":     "b.json",
		"../escape":       "",
		"..":              "",
		"  spaced.json  ": "spaced.json",
	}
	for in, want := range cases {
		if got := cleanRel(in); got != want {
			t.Errorf("cleanRel(%q) = %q, want %q", in, got, want)
		}
	}
}
