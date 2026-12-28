package ingest

import (
	"testing"
)

func TestScanCodeFilesFS(t *testing.T) {
	fsys := mustZipFS(t, buildZip(t, map[string]string{
		"src/app.go":                "package main",
		"src/util.py":               "x=1",
		"web/index.tsx":             "export const A = 1",
		"web/app.min.js":            "generated",        // skipped: minified
		"node_modules/pkg/index.js": "dep",              // skipped: dep dir
		"README.md":                 "# docs",           // skipped: not code
		"vendor/lib/thing.go":       "package vendored", // skipped: vendor dir
		"Dockerfile":                "FROM scratch",
	}))

	files, err := ScanCodeFilesFS(fsys, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = f.Lang
	}
	want := map[string]string{
		"src/app.go": "go", "src/util.py": "python",
		"web/index.tsx": "typescript", "Dockerfile": "dockerfile",
	}
	if len(got) != len(want) {
		t.Fatalf("enumerated %v, want %v", got, want)
	}
	for p, lang := range want {
		if got[p] != lang {
			t.Errorf("%s = %q, want %q", p, got[p], lang)
		}
	}
	// Sorted order.
	if files[0].Path != "Dockerfile" {
		t.Errorf("not sorted: first = %s", files[0].Path)
	}
}

func TestScanCodeFilesExtraIgnore(t *testing.T) {
	fsys := mustZipFS(t, buildZip(t, map[string]string{
		"src/app.go":         "package main",
		"src/secret_test.go": "package main",
		"gen/big.go":         "package gen",
	}))
	files, err := ScanCodeFilesFS(fsys, []string{"gen/", "*_test.go"})
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(files) != 1 || files[0].Path != "src/app.go" {
		t.Errorf("ignore patterns not honored: %+v", files)
	}
}

func TestLangCounts(t *testing.T) {
	c := LangCounts([]CodeFile{{Lang: "go"}, {Lang: "go"}, {Lang: "python"}})
	if c["go"] != 2 || c["python"] != 1 {
		t.Errorf("counts = %v", c)
	}
}
