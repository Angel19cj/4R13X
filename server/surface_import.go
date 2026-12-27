package server

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/ingest"
)

// importSurface registers the attack surface declared by an OpenAPI/Swagger
// specification or a Postman collection. The operator supplies the document
// text (they own it); ARTEX reads only the typed structural fields — server
// base URLs become HTTP services and each path+method becomes an endpoint,
// scoped to the given task. The spec's free text is never read for scope or any
// action, and an endpoint whose host is only a {variable} is reported as
// unresolved rather than guessed. This is an authenticated operator action, the
// same trust level as POST /api/assets; the agent's egress still passes through
// the scope/interception gate when it later acts on these assets.
func (s *Server) importSurface(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TaskID        int64    `json:"task_id"`
		Format        string   `json:"format"`         // openapi | postman | auto (default auto)
		Filename      string   `json:"filename"`       // optional, recorded as the asset source note
		Content       string   `json:"content"`        // a single spec document (JSON/YAML)
		ArchiveBase64 string   `json:"archive_base64"` // or a base64 zip of a codebase to scan for specs
		OnlyPaths     []string `json:"only_paths"`     // diff-scope: with an archive, scan just these changed files
	}
	if err := decode(w, r, &req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeErr(w, http.StatusRequestEntityTooLarge, "Request body too large")
			return
		}
		writeErr(w, 400, "invalid JSON: "+err.Error())
		return
	}
	hasContent := strings.TrimSpace(req.Content) != ""
	hasArchive := strings.TrimSpace(req.ArchiveBase64) != ""
	if hasContent == hasArchive {
		writeErr(w, 400, "provide exactly one of content (a single spec) or archive_base64 (a zip to scan)")
		return
	}
	as := s.assetStore()
	if as == nil {
		writeErr(w, 503, "database unavailable")
		return
	}

	var (
		surface ingest.Surface
		err     error
	)
	switch {
	case hasArchive:
		var raw []byte
		raw, err = base64.StdEncoding.DecodeString(strings.TrimSpace(req.ArchiveBase64))
		if err != nil {
			writeErr(w, 400, "invalid archive_base64: "+err.Error())
			return
		}
		if len(req.OnlyPaths) > 0 {
			surface, err = ingest.ScanZipPaths(raw, req.OnlyPaths)
		} else {
			surface, err = ingest.ScanZip(raw)
		}
	default:
		data := []byte(req.Content)
		switch strings.ToLower(strings.TrimSpace(req.Format)) {
		case "", "auto":
			surface, err = ingest.Parse(data)
		case "openapi":
			surface, err = ingest.ParseKind(ingest.KindOpenAPI, data)
		case "postman":
			surface, err = ingest.ParseKind(ingest.KindPostman, data)
		default:
			writeErr(w, 400, "format must be openapi, postman, or auto")
			return
		}
	}
	if err != nil {
		writeErr(w, 400, "parse: "+err.Error())
		return
	}

	seeds, unresolved := surface.AssetSeeds()

	source := strings.TrimSpace(req.Filename)
	if source == "" {
		source = string(surface.Kind) + " spec"
	}
	note := "imported from " + source

	type result struct {
		Index int    `json:"index"`
		ID    int64  `json:"id"`
		Type  string `json:"type"`
	}
	type errEntry struct {
		Index int    `json:"index"`
		Error string `json:"error"`
	}
	var results []result
	var errs []errEntry

	for i, sd := range seeds {
		var id int64
		var e error
		switch sd.Type {
		case "service":
			id, e = as.UpsertHTTPService(db.UpsertHTTPServiceReq{URL: sd.URL, TaskID: req.TaskID})
		case "endpoint":
			id, e = as.UpsertEndpoint(db.UpsertEndpointReq{
				URL:    sd.URL,
				Method: sd.Method,
				Params: seedParams(sd.Params),
				TaskID: req.TaskID,
			})
		default:
			errs = append(errs, errEntry{Index: i, Error: "unknown seed type: " + sd.Type})
			continue
		}
		if e != nil {
			errs = append(errs, errEntry{Index: i, Error: e.Error()})
			continue
		}
		if req.TaskID > 0 {
			_ = as.SetTaskAssetSource(req.TaskID, id, "surface-import", note, nil)
		}
		results = append(results, result{Index: i, ID: id, Type: sd.Type})
	}

	writeJSON(w, 200, map[string]any{
		"format":               string(surface.Kind),
		"servers":              len(surface.Servers),
		"endpoints":            len(surface.Endpoints),
		"unresolved_endpoints": unresolved,
		"skipped":              surface.Skipped,
		"results":              results,
		"errors":               errs,
	})
}

// seedParams converts the ingest parameter list to the endpoint asset's
// []map[string]any form (name + location only).
func seedParams(ps []ingest.Param) []map[string]any {
	if len(ps) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"name": p.Name, "in": p.In})
	}
	return out
}
