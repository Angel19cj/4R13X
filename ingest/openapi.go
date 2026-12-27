package ingest

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseOpenAPI parses an OpenAPI 3.x or Swagger 2.0 document given as JSON or
// YAML (yaml.v3 reads both). It reads only typed structural fields: the server
// base URLs, and for each path+method the parameter names and locations.
// Summaries and descriptions are kept inert in Notes. It never resolves $ref,
// so a parameter reached only through a reference is not expanded (counted in
// Skipped is not attempted — unreferenced structure is simply not read).
func ParseOpenAPI(data []byte) (Surface, error) {
	if len(data) == 0 {
		return Surface{}, errors.New("empty OpenAPI document")
	}
	var doc oaDoc
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Surface{}, fmt.Errorf("parse OpenAPI: %w", err)
	}
	if doc.OpenAPI == "" && doc.Swagger == "" {
		return Surface{}, errors.New("not an OpenAPI/Swagger document: no openapi or swagger version field")
	}

	s := Surface{Kind: KindOpenAPI}
	s.addNote(doc.Info.Title)
	s.addNote(doc.Info.Description)

	// Server bases: OpenAPI 3.x servers[].url, else Swagger 2.0 schemes+host+basePath.
	if len(doc.Servers) > 0 {
		for _, sv := range doc.Servers {
			s.addServer(sv.URL)
		}
	} else if doc.Host != "" {
		base := doc.BasePath
		schemes := doc.Schemes
		if len(schemes) == 0 {
			schemes = []string{"https"}
		}
		for _, sc := range schemes {
			sc = strings.ToLower(strings.TrimSpace(sc))
			if sc == "" {
				continue
			}
			s.addServer(sc + "://" + strings.TrimSpace(doc.Host) + base)
		}
	}

	firstServer := ""
	if len(s.Servers) > 0 {
		firstServer = s.Servers[0]
	}

	// Paths: each key is a path; its value is a mapping whose method keys are
	// operations. Non-method keys (parameters, summary, $ref, servers) are left
	// as unread yaml.Node values and skipped here.
	for path, item := range doc.Paths {
		// Path-level parameters apply to every operation under the path.
		shared := decodeParams(item["parameters"])
		for methodKey, opNode := range item {
			if _, ok := normalizeMethod(methodKey); !ok {
				continue
			}
			var op oaOperation
			if err := opNode.Decode(&op); err != nil {
				s.Skipped++
				continue
			}
			s.addNote(op.Summary)
			s.addNote(op.Description)

			params := append([]Param(nil), shared...)
			params = append(params, decodeOperationParams(op)...)

			source := fmt.Sprintf("openapi:%s:%s", strings.ToUpper(methodKey), path)
			s.addEndpoint(methodKey, joinServerPath(firstServer, path), path, source, params)
		}
	}
	return s, nil
}

// oaDoc is the OpenAPI/Swagger document reduced to the fields read. The paths
// object is held as nested yaml.Node maps so that non-operation keys never
// cause a type error.
type oaDoc struct {
	OpenAPI  string                          `yaml:"openapi"`
	Swagger  string                          `yaml:"swagger"`
	Info     oaInfo                          `yaml:"info"`
	Servers  []oaServer                      `yaml:"servers"`
	Host     string                          `yaml:"host"`
	BasePath string                          `yaml:"basePath"`
	Schemes  []string                        `yaml:"schemes"`
	Paths    map[string]map[string]yaml.Node `yaml:"paths"`
}

type oaInfo struct {
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
}

type oaServer struct {
	URL string `yaml:"url"`
}

// oaOperation is one operation reduced to its parameters and request body
// marker plus inert free text. requestBody is only probed for presence.
type oaOperation struct {
	Summary     string         `yaml:"summary"`
	Description string         `yaml:"description"`
	Parameters  []yaml.Node    `yaml:"parameters"`
	RequestBody *oaRequestBody `yaml:"requestBody"`
}

type oaRequestBody struct {
	// Content presence alone marks a body; its schema is free-form and is not
	// expanded into named fields (that would require resolving $ref).
	Content map[string]yaml.Node `yaml:"content"`
}

// oaParam is one parameter object (OpenAPI 3.x and Swagger 2.0 share name/in).
type oaParam struct {
	Name string `yaml:"name"`
	In   string `yaml:"in"`
	Ref  string `yaml:"$ref"`
}

// decodeParams decodes a parameters array node into validated Params. A $ref
// parameter is not resolved and is skipped. A nil/absent node yields nothing.
func decodeParams(node yaml.Node) []Param {
	if node.Kind == 0 {
		return nil
	}
	var raw []oaParam
	if err := node.Decode(&raw); err != nil {
		return nil
	}
	var out []Param
	for _, p := range raw {
		if p.Ref != "" || strings.TrimSpace(p.Name) == "" {
			continue
		}
		out = append(out, Param{Name: p.Name, In: p.In})
	}
	return out
}

// decodeOperationParams collects an operation's explicit parameters and, when a
// request body is present, a single body marker. Swagger 2.0 body parameters
// arrive as an `in: body` parameter and are handled by the parameters path.
func decodeOperationParams(op oaOperation) []Param {
	var out []Param
	for _, n := range op.Parameters {
		var p oaParam
		if err := n.Decode(&p); err != nil {
			continue
		}
		if p.Ref != "" || strings.TrimSpace(p.Name) == "" {
			continue
		}
		out = append(out, Param{Name: p.Name, In: p.In})
	}
	if op.RequestBody != nil && len(op.RequestBody.Content) > 0 {
		out = append(out, Param{Name: "body", In: "body"})
	}
	return out
}
