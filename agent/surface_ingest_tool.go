package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Autumn-27/artex/ingest"

	acperm "github.com/Autumn-27/norma/permission"
	actool "github.com/Autumn-27/norma/tool"
)

// specMaxBytes caps how much of a spec file is read into memory. A larger file
// is refused rather than buffered whole.
const specMaxBytes = 16 << 20 // 16 MiB

// openSpecFile opens a spec file by path under the run's confinement. It reuses
// the same privilege-dropped, symlink- and hardlink-refusing open the bbot
// ingest tool uses (openBbotOutput): an absolute path, "..", a symlink or a
// hard-linked file outside the working directory is refused.
func openSpecFile(base, dir, p string) (*os.File, error) { return openBbotOutput(base, dir, p) }

// readCappedFile reads at most max bytes and reports a file larger than max as
// an error, so an oversized spec never fills memory.
func readCappedFile(f *os.File, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("spec file exceeds %d bytes", max)
	}
	return b, nil
}

// scanSurfaceDir walks a directory subtree for spec files under the run's
// confinement and merges them into one surface. The whole walk runs as the file
// tool identity (the privilege drop) over an os.Root filesystem, so it inherits
// exactly the symlink-escape and DAC confinement of the other file tools: it
// cannot read outside the working directory, follow a symlink out of it, or read
// a file the agent's shell user could not. path selects a subdirectory (default
// the whole working directory).
func (t *ToolSet) scanSurfaceDir(dir, path string) (ingest.Surface, error) {
	var (
		surface ingest.Surface
		scanErr error
	)
	idErr := RunAsFileToolIdentity(func() {
		w, err := openWorkRoot(t.workBase, dir)
		if err != nil {
			scanErr = err
			return
		}
		defer w.Close()

		var fsys fs.FS = w.FS()
		if base := strings.TrimSpace(path); base != "" && base != "." {
			rel, rerr := w.rel(base)
			if rerr != nil {
				scanErr = fmt.Errorf("%s: %w", base, rerr)
				return
			}
			sub, serr := fs.Sub(fsys, filepath.ToSlash(rel))
			if serr != nil {
				scanErr = serr
				return
			}
			fsys = sub
		}
		surface, scanErr = ingest.ScanFS(fsys)
	})
	if idErr != nil {
		return surface, idErr
	}
	return surface, scanErr
}

// surfaceAssetItems maps a parsed surface to insert_assets items via the
// shared, backend-neutral ingest.Surface.AssetSeeds mapping, then converts each
// seed to the agent's assetInputItem. A server base becomes an HTTP service; an
// endpoint becomes an endpoint asset carrying its method and parameter names.
func surfaceAssetItems(s ingest.Surface) (items []assetInputItem, unresolved int) {
	seeds, unresolved := s.AssetSeeds()
	for _, sd := range seeds {
		item := assetInputItem{Type: sd.Type, URL: sd.URL, Method: sd.Method}
		if len(sd.Params) > 0 {
			item.Params = make([]map[string]any, 0, len(sd.Params))
			for _, p := range sd.Params {
				item.Params = append(item.Params, map[string]any{"name": p.Name, "in": p.In})
			}
		}
		items = append(items, item)
	}
	return items, unresolved
}

// ingestSurface declares the ingest_surface tool: it reads an OpenAPI/Swagger or
// Postman file by path and registers the hosts, services and endpoints it
// declares through insert_assets, which applies the scope/interception gate.
// Nothing is auto-scoped and no free text from the spec is acted on.
func (t *ToolSet) ingestSurface() actool.CoreTool {
	const name = "ingest_surface"
	return actool.Build(actool.Spec{
		Name: name,
		Description: "Ingest a declared attack surface from an OpenAPI/Swagger specification or a Postman collection.\n" +
			"Single file (default): path is the spec file, relative to your working directory; a path outside it, a symlink or a hard-linked file is refused. Read up to 16 MiB. format is openapi | postman | auto.\n" +
			"Directory scan (scan=true): path is a directory (default \".\", the whole working directory) walked for spec files; dependency/VCS trees (.git, node_modules, vendor, ...) are skipped and the walk is bounded. format is ignored (each file is auto-detected).\n" +
			"Only typed structural fields are read: server base URLs become HTTP service assets, and each path+method becomes an endpoint asset carrying its parameter names and locations — all through insert_assets, so the scope/interception gate still applies and nothing is auto-added to scope. " +
			"A host that is only a {variable} is never resolved and such endpoints are reported as unresolved. The spec's titles and descriptions are free text and are not read for scope or any action.\n" +
			"Returns: {format, servers, endpoints, unresolved_endpoints, skipped, inserted: <insert_assets result>}",
		Schema: obj(map[string]any{
			"path":   str("spec file path (default), or a directory to scan when scan=true; relative to your working directory. Defaults to \".\" when scanning."),
			"format": str("openapi | postman | auto (default auto); ignored when scan=true"),
			"scan":   map[string]any{"type": "boolean", "description": "walk path as a directory tree for spec files instead of reading a single file (default false)"},
		}),
		Permissions: func(context.Context, json.RawMessage, acperm.Context) acperm.Decision { return acperm.Allowed() },
		Run: func(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
			return t.needExploration(name, func(ctx context.Context, in json.RawMessage) (actool.Result, error) {
				return t.runIngestSurface(ctx, in, tc)
			})(ctx, in)
		},
	})
}

func (t *ToolSet) runIngestSurface(ctx context.Context, in json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	if t.as == nil {
		return actool.Errorf("ingest_surface is not enabled: AssetStore is not initialized"), nil
	}
	var a struct {
		Path   string `json:"path"`
		Format string `json:"format"`
		Scan   bool   `json:"scan"`
	}
	if err := json.Unmarshal(in, &a); err != nil {
		return actool.Errorf("invalid arguments"), nil
	}

	dir := ""
	if tc != nil {
		dir = tc.WorkingDir
	}

	var (
		surface ingest.Surface
		err     error
	)
	if a.Scan {
		surface, err = t.scanSurfaceDir(dir, a.Path)
		if err != nil {
			return actool.Errorf("scan: " + err.Error()), nil
		}
	} else {
		if strings.TrimSpace(a.Path) == "" {
			return actool.Errorf("path is required (or set scan=true to walk a directory)"), nil
		}
		f, oerr := openSpecFile(t.workBase, dir, a.Path)
		if oerr != nil {
			return actool.Errorf("open: " + oerr.Error()), nil
		}
		data, rerr := readCappedFile(f, specMaxBytes)
		f.Close()
		if rerr != nil {
			return actool.Errorf("read: " + rerr.Error()), nil
		}
		switch strings.ToLower(strings.TrimSpace(a.Format)) {
		case "", "auto":
			surface, err = ingest.Parse(data)
		case "openapi":
			surface, err = ingest.ParseKind(ingest.KindOpenAPI, data)
		case "postman":
			surface, err = ingest.ParseKind(ingest.KindPostman, data)
		default:
			return actool.Errorf("format must be openapi, postman, or auto"), nil
		}
		if err != nil {
			return actool.Errorf("parse: " + err.Error()), nil
		}
	}

	items, unresolved := surfaceAssetItems(surface)
	out := map[string]any{
		"format":               string(surface.Kind),
		"servers":              len(surface.Servers),
		"endpoints":            len(surface.Endpoints),
		"unresolved_endpoints": unresolved,
		"skipped":              surface.Skipped,
	}
	if len(items) > 0 {
		raw, _ := json.Marshal(map[string]any{"assets": items})
		r, err := t.insertAssets().Call(ctx, raw, nil)
		if err != nil || r.IsError {
			return r, err
		}
		out["inserted"] = json.RawMessage(r.Flatten())
	}
	return jsonResult(out)
}
