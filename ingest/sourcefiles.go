package ingest

import (
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Plan item #6: the file-enumeration foundation for a NATIVE source (SAST) scan,
// so ARTEX can review a codebase without an external scanner. This is the pure,
// bounded, confined walk; the review passes themselves are an LLM-driven skill
// that consumes this list. It shares the walk's safety properties with ScanFS:
// it runs over an fs.FS (the agent builds a confined one via os.Root), skips
// dependency/VCS trees, and is bounded in file count, size and depth.

const codeScanMaxFiles = 20000 // a codebase has many more files than a spec tree

// codeExtLang maps a source-file extension to a language label. Only files with
// a listed extension are enumerated — data/asset files are left out so the scan
// focuses on code a reviewer would read.
var codeExtLang = map[string]string{
	".go": "go", ".py": "python", ".rb": "ruby", ".php": "php",
	".js": "javascript", ".jsx": "javascript", ".ts": "typescript", ".tsx": "typescript",
	".java": "java", ".kt": "kotlin", ".scala": "scala", ".groovy": "groovy",
	".c": "c", ".h": "c", ".cc": "cpp", ".cpp": "cpp", ".hpp": "cpp", ".cxx": "cpp",
	".cs": "csharp", ".rs": "rust", ".swift": "swift", ".m": "objc", ".mm": "objc",
	".sh": "shell", ".bash": "shell", ".ps1": "powershell",
	".sql": "sql", ".tf": "terraform", ".dockerfile": "dockerfile",
	".erb": "ruby", ".ejs": "javascript", ".vue": "vue", ".svelte": "svelte",
}

// skipCodeFileSubstr marks generated / minified / lock files that are noise for
// a source review even when their extension is a code one.
var skipCodeFileSubstr = []string{".min.js", ".min.css", ".bundle.js", ".lock", "-lock.json", ".pb.go", "_pb2.py", ".generated."}

// CodeFile is one source file found for a native source (SAST) scan.
type CodeFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Lang string `json:"lang"`
}

// langOf returns the language label for a filename, or "" when it is not a code
// file this scan enumerates.
func langOf(name string) string {
	lower := strings.ToLower(name)
	if lower == "dockerfile" || strings.HasPrefix(lower, "dockerfile.") {
		return "dockerfile"
	}
	if lower == "makefile" {
		return "make"
	}
	return codeExtLang[filepath.Ext(lower)]
}

// isSkippedCodeFile reports whether a filename is generated/minified/lock noise.
func isSkippedCodeFile(name string) bool {
	lower := strings.ToLower(name)
	for _, s := range skipCodeFileSubstr {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

// matchesIgnore reports whether a slash path matches any extra-ignore pattern:
// a path-prefix, a full path, or a path.Match glob on the full path or basename.
func matchesIgnore(p string, ignore []string) bool {
	base := path.Base(p)
	for _, pat := range ignore {
		pat = strings.TrimSpace(strings.TrimPrefix(pat, "./"))
		if pat == "" {
			continue
		}
		if p == pat || strings.HasPrefix(p, strings.TrimSuffix(pat, "/")+"/") {
			return true
		}
		if ok, _ := path.Match(pat, p); ok {
			return true
		}
		if ok, _ := path.Match(pat, base); ok {
			return true
		}
	}
	return false
}

// ScanCodeFilesFS enumerates candidate source files in fsys for a source scan.
// It skips the dependency/VCS dirs (skipDirs), generated/minified/lock files,
// and anything matching an extraIgnore pattern (e.g. lines from .artexignore).
// Results are sorted by path for a stable scan order and bounded by
// codeScanMaxFiles.
func ScanCodeFilesFS(fsys fs.FS, extraIgnore []string) ([]CodeFile, error) {
	var out []CodeFile
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != "." && (skipDirs[d.Name()] || matchesIgnore(p, extraIgnore)) {
				return fs.SkipDir
			}
			if depth(p) > scanMaxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if len(out) >= codeScanMaxFiles {
			return fs.SkipAll
		}
		name := d.Name()
		lang := langOf(name)
		if lang == "" || isSkippedCodeFile(name) || matchesIgnore(p, extraIgnore) {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		if info.Size() > scanMaxFileSize {
			return nil // a huge "source" file is almost always generated/vendored
		}
		out = append(out, CodeFile{Path: p, Size: info.Size(), Lang: lang})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// LangCounts summarizes an enumeration by language, for a scan plan / coverage
// readout.
func LangCounts(files []CodeFile) map[string]int {
	counts := map[string]int{}
	for _, f := range files {
		counts[f.Lang]++
	}
	return counts
}
