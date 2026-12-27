package ingest

import (
	"bytes"
	"errors"
	"regexp"
)

// Detect guesses the format of a single document from its bytes. It is a cheap
// structural sniff, not a validator: Parse still fails on a malformed document.
// A directory is never detected here (it is not a single document).
func Detect(data []byte) (Kind, bool) {
	head := data
	if len(head) > 4096 {
		head = head[:4096]
	}
	switch {
	case reOpenAPIKey.Match(head):
		return KindOpenAPI, true
	case bytes.Contains(head, []byte("schema.getpostman.com")):
		return KindPostman, true
	case rePostmanShape.Match(head):
		return KindPostman, true
	}
	return "", false
}

var (
	// An "openapi" or "swagger" top-level key, as JSON ("openapi":) or YAML
	// (openapi:) writes it.
	reOpenAPIKey = regexp.MustCompile(`(?m)["']?(openapi|swagger)["']?\s*:`)
	// A Postman collection carries both an info object and an item array near
	// the top; the schema marker above is the strong signal, this is the weak
	// fallback for collections exported without it.
	rePostmanShape = regexp.MustCompile(`(?s)"info"\s*:.*"item"\s*:`)
)

// Parse auto-detects a single document's format and parses it. Use ParseOpenAPI
// or ParsePostman directly when the format is already known, or ScanFS for a
// directory tree.
func Parse(data []byte) (Surface, error) {
	kind, ok := Detect(data)
	if !ok {
		return Surface{}, errors.New("unrecognized document: not OpenAPI/Swagger or a Postman collection")
	}
	return ParseKind(kind, data)
}

// ParseKind parses a single document as the named format.
func ParseKind(kind Kind, data []byte) (Surface, error) {
	switch kind {
	case KindOpenAPI:
		return ParseOpenAPI(data)
	case KindPostman:
		return ParsePostman(data)
	default:
		return Surface{}, errors.New("ParseKind: not a single-document kind: " + string(kind))
	}
}
