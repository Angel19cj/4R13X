package ingest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Scan bounds. A directory tree is attacker-shaped input, so the walk is capped
// in every dimension: how many files it opens, how big a file it reads, and how
// deep it descends. Exceeding a bound skips the item and is counted in
// Surface.Skipped; it never aborts the whole scan.
const (
	scanMaxFiles    = 2000    // candidate files opened at most
	scanMaxFileSize = 8 << 20 // 8 MiB per file read
	scanMaxDepth    = 24      // directory depth
)

// skipDirs are directory names never descended into: dependency and VCS trees
// that are large and not part of the target's own declared surface.
var skipDirs = map[string]bool{
	".git": true, "node_modules": true, "vendor": true,
	".svn": true, ".hg": true, "dist": true, "build": true,
	"__pycache__": true, ".venv": true, "venv": true,
}

// ScanFS walks an fs.FS looking for OpenAPI/Swagger and Postman documents,
// parses each, and merges them into one Surface (Kind == KindDir). The caller
// owns confinement: pass a filesystem rooted at, and unable to escape, the
// directory to scan (e.g. os.DirFS of a confined working directory). ScanFS
// reads only files whose name or content looks like a spec, within the bounds
// above.
func ScanFS(fsys fs.FS) (Surface, error) {
	out := Surface{Kind: KindDir}
	opened := 0

	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable entry: skip, keep walking
		}
		if d.IsDir() {
			if p != "." && skipDirs[d.Name()] {
				return fs.SkipDir
			}
			if depth(p) > scanMaxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if opened >= scanMaxFiles {
			return fs.SkipAll
		}
		if !candidateFile(d.Name()) {
			return nil
		}
		opened++

		data, rerr := readCapped(fsys, p, scanMaxFileSize)
		if rerr != nil {
			out.Skipped++
			return nil
		}
		kind, ok := Detect(data)
		if !ok {
			return nil // a .json/.yaml that is not a spec is not an error
		}
		sub, perr := ParseKind(kind, data)
		if perr != nil {
			out.Skipped++
			return nil
		}
		out.merge(sub, p)
		return nil
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

// ScanDir is a convenience wrapper that scans a real directory through
// os.DirFS. os.DirFS already refuses paths that escape root; callers that need
// the privilege-drop/symlink confinement of the agent file tools should build
// that fs.FS themselves and call ScanFS.
func ScanDir(root string) (Surface, error) {
	return ScanFS(os.DirFS(root))
}

// candidateFile reports whether a filename is worth opening: a JSON/YAML file,
// or a name that mentions openapi/swagger/postman.
func candidateFile(name string) bool {
	lower := strings.ToLower(name)
	switch filepath.Ext(lower) {
	case ".json", ".yaml", ".yml":
		return true
	}
	return strings.Contains(lower, "openapi") ||
		strings.Contains(lower, "swagger") ||
		strings.Contains(lower, "postman")
}

// readCapped reads at most max+1 bytes and rejects a file larger than max.
func readCapped(fsys fs.FS, p string, max int64) ([]byte, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, 0, 64<<10)
	tmp := make([]byte, 32<<10)
	for int64(len(buf)) <= max {
		n, rerr := f.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if rerr != nil {
			break
		}
	}
	if int64(len(buf)) > max {
		return nil, fs.ErrInvalid
	}
	return buf, nil
}

// depth counts path separators in a cleaned slash path.
func depth(p string) int {
	if p == "." || p == "" {
		return 0
	}
	return strings.Count(p, "/") + 1
}

// merge folds a parsed sub-surface into out, tagging each endpoint's and note's
// provenance with the file path it came from. Skipped counts accumulate.
func (out *Surface) merge(sub Surface, file string) {
	for _, sv := range sub.Servers {
		out.addServer(sv)
	}
	for _, ep := range sub.Endpoints {
		ep.Source = file + "#" + ep.Source
		out.Endpoints = append(out.Endpoints, ep)
	}
	out.Notes = append(out.Notes, sub.Notes...)
	out.Skipped += sub.Skipped
}
