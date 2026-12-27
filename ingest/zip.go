package ingest

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
)

// zipMaxEntries caps how many central-directory entries a zip may declare before
// it is refused, so a pathological archive cannot make the walk do unbounded
// bookkeeping. The per-file-size and file-count bounds of ScanFS still apply to
// what is actually opened.
const zipMaxEntries = 200000

// ScanZip reads an operator-supplied zip archive of a codebase and scans it for
// OpenAPI/Swagger and Postman documents, merging them into one Surface.
//
// It is governance-safe by construction: the archive is operator-provided data
// (no network fetch, so no SSRF), and it is read through archive/zip's virtual
// fs.FS — paths resolve inside the archive only, so a "../" or absolute entry
// name cannot escape to the real filesystem (no zip-slip). Decompression is
// bounded: only candidate spec files are opened, each capped by ScanFS's
// per-file limit, with at most ScanFS's file-count limit opened, and the archive
// is refused outright if it declares more than zipMaxEntries entries.
func ScanZip(data []byte) (Surface, error) {
	if len(data) == 0 {
		return Surface{}, errors.New("empty archive")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Surface{}, fmt.Errorf("read zip: %w", err)
	}
	if len(zr.File) > zipMaxEntries {
		return Surface{}, fmt.Errorf("archive has too many entries (%d > %d)", len(zr.File), zipMaxEntries)
	}
	// zip.Reader is an fs.FS whose paths resolve inside the archive only.
	return ScanFS(zr)
}

// ScanZipPaths is ScanZip limited to a set of changed paths (gap #2 --diff-scope):
// in CI, scan only the files a pull request touched. The same no-network /
// no-zip-slip / bounded guarantees hold; paths that escape the archive or name a
// skipped directory are ignored. With an empty paths slice it scans nothing.
func ScanZipPaths(data []byte, paths []string) (Surface, error) {
	if len(data) == 0 {
		return Surface{}, errors.New("empty archive")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return Surface{}, fmt.Errorf("read zip: %w", err)
	}
	if len(zr.File) > zipMaxEntries {
		return Surface{}, fmt.Errorf("archive has too many entries (%d > %d)", len(zr.File), zipMaxEntries)
	}
	return ScanFSPaths(zr, paths)
}
