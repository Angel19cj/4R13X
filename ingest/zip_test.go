package ingest

import (
	"archive/zip"
	"bytes"
	"testing"
)

func buildZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func TestScanZip(t *testing.T) {
	data := buildZip(t, map[string]string{
		"repo/api/openapi.json":              openapi3JSON,
		"repo/collections/demo.postman.json": postmanCollection,
		"repo/README.md":                     "# not a spec",
		"repo/node_modules/x/openapi.json":   openapi3JSON, // must be skipped
	})
	s, err := ScanZip(data)
	if err != nil {
		t.Fatalf("scan zip: %v", err)
	}
	if s.Kind != KindDir {
		t.Errorf("kind = %q", s.Kind)
	}
	if !contains(s.Hosts(), "api.example.com") {
		t.Errorf("hosts = %v", s.Hosts())
	}
	if len(s.Endpoints) == 0 {
		t.Fatal("no endpoints from zip")
	}
	for _, ep := range s.Endpoints {
		if bytes.Contains([]byte(ep.Source), []byte("node_modules/")) {
			t.Errorf("node_modules entry was scanned: %q", ep.Source)
		}
	}
}

func TestScanZipEmptyAndJunk(t *testing.T) {
	if _, err := ScanZip(nil); err == nil {
		t.Error("expected error for empty archive")
	}
	if _, err := ScanZip([]byte("not a zip")); err == nil {
		t.Error("expected error for non-zip bytes")
	}
}
