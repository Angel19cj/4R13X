package ingest

import (
	"io/fs"
	"path"
	"strings"
)

// Gap #2 (--diff-scope): in CI, scan only the files a pull request touched
// rather than the whole tree. The caller supplies the changed paths (e.g. from
// `git diff --name-only base..head`); ScanFSPaths opens just those that are
// candidate spec files, applying the same caps and provenance tagging as a full
// walk. It never reaches outside fsys: a path that escapes root, names a
// skipped directory, or is not a candidate file is ignored.
func ScanFSPaths(fsys fs.FS, paths []string) (Surface, error) {
	out := Surface{Kind: KindDir}
	opened := 0
	seen := map[string]bool{}

	for _, raw := range paths {
		if opened >= scanMaxFiles {
			break
		}
		p := cleanRel(raw)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if underSkippedDir(p) || depth(p) > scanMaxDepth {
			continue
		}
		if !candidateFile(path.Base(p)) {
			continue
		}
		if !fs.ValidPath(p) {
			continue
		}
		opened++
		data, rerr := readCapped(fsys, p, scanMaxFileSize)
		if rerr != nil {
			out.Skipped++
			continue
		}
		kind, ok := Detect(data)
		if !ok {
			continue
		}
		sub, perr := ParseKind(kind, data)
		if perr != nil {
			out.Skipped++
			continue
		}
		out.merge(sub, p)
	}
	return out, nil
}

// cleanRel normalizes a changed-file path to a slash-relative form usable with
// an fs.FS: it strips a leading "./" and "/", rejects anything that climbs out
// of root with "..", and returns "" for a path it will not use.
func cleanRel(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	s = path.Clean(s)
	if s == "." || s == ".." || strings.HasPrefix(s, "../") {
		return ""
	}
	return s
}

// underSkippedDir reports whether any path segment is a dependency/VCS dir that
// a full walk would never descend into.
func underSkippedDir(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if skipDirs[seg] {
			return true
		}
	}
	return false
}
