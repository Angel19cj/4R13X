package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ParsePostman parses a Postman Collection v2.x document (JSON). It walks the
// nested item tree and reads, per request, the typed fields only: method, URL,
// query-parameter names, and header names. A collection variable whose value is
// a URL is recorded as a server base, and {{variable}} references in a request
// URL are substituted from the collection variables so a host can be resolved.
// Request/folder names and descriptions are kept inert in Notes.
func ParsePostman(data []byte) (Surface, error) {
	if len(data) == 0 {
		return Surface{}, errors.New("empty Postman collection")
	}
	var c pmCollection
	if err := json.Unmarshal(data, &c); err != nil {
		return Surface{}, fmt.Errorf("parse Postman: %w", err)
	}
	if c.Info.Name == "" && len(c.Item) == 0 && len(c.Variable) == 0 {
		return Surface{}, errors.New("not a Postman collection: no info, item, or variable")
	}

	s := Surface{Kind: KindPostman}
	s.addNote(c.Info.Name)
	s.addNote(c.Info.Description)

	// Collection variables: map for {{var}} substitution, and any URL-valued
	// variable becomes a server base candidate.
	vars := map[string]string{}
	for _, v := range c.Variable {
		if v.Key == "" {
			continue
		}
		vars[v.Key] = v.Value
		if strings.Contains(v.Value, "://") {
			s.addServer(v.Value)
		}
	}

	var walk func(items []pmItem, path string)
	walk = func(items []pmItem, path string) {
		for i, it := range items {
			name := strings.TrimSpace(it.Name)
			s.addNote(name)
			here := fmt.Sprintf("%s/%d", path, i)
			if len(it.Item) > 0 { // folder
				walk(it.Item, here)
				continue
			}
			if it.Request == nil {
				continue
			}
			s.ingestPostmanRequest(*it.Request, vars, here)
		}
	}
	walk(c.Item, "postman:item")
	return s, nil
}

// ingestPostmanRequest reads one request's typed fields into the surface.
func (s *Surface) ingestPostmanRequest(req pmRequest, vars map[string]string, source string) {
	s.addNote(req.Description)

	u, err := req.url()
	if err != nil {
		s.Skipped++
		return
	}
	raw := substituteVars(u.raw(), vars)

	var params []Param
	for _, q := range u.Query {
		if name := strings.TrimSpace(q.Key); name != "" {
			params = append(params, Param{Name: name, In: "query"})
		}
	}
	for _, h := range req.Header {
		if name := strings.TrimSpace(h.Key); name != "" {
			params = append(params, Param{Name: name, In: "header"})
		}
	}
	if req.Body != nil && len(*req.Body) > 0 && string(*req.Body) != "null" {
		params = append(params, Param{Name: "body", In: "body"})
	}

	// RawURL is kept only when it resolves to a real host; otherwise the path
	// template stands on its own.
	rawURL := ""
	if _, ok := hostFromURL(raw); ok {
		rawURL = raw
	} else {
		s.addServer(raw) // may still be a {{base}}-relative or host-only base
	}
	s.addEndpoint(req.Method, rawURL, u.path(), source, params)
}

// substituteVars replaces {{key}} occurrences with the collection variable
// value in a single pass. Unknown references are left as-is. The result is used
// only to resolve a host and is still validated by hostFromURL.
func substituteVars(s string, vars map[string]string) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{{"+k+"}}", v)
	}
	return s
}

// ---- Postman v2.x shapes (only the read fields) ----

type pmCollection struct {
	Info     pmInfo   `json:"info"`
	Item     []pmItem `json:"item"`
	Variable []pmVar  `json:"variable"`
}

type pmInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type pmVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type pmItem struct {
	Name    string     `json:"name"`
	Item    []pmItem   `json:"item"`    // nested folder
	Request *pmRequest `json:"request"` // leaf request
}

type pmRequest struct {
	Method      string           `json:"method"`
	Header      []pmHeader       `json:"header"`
	URL         json.RawMessage  `json:"url"`  // string or object
	Body        *json.RawMessage `json:"body"` // presence only
	Description string           `json:"description"`
}

type pmHeader struct {
	Key string `json:"key"`
}

// pmURL is the object form of a Postman URL. host/path may be arrays or strings.
type pmURL struct {
	Raw      string     `json:"raw"`
	Protocol string     `json:"protocol"`
	Host     pmStrOrArr `json:"host"`
	Path     pmStrOrArr `json:"path"`
	Query    []pmQuery  `json:"query"`
}

type pmQuery struct {
	Key string `json:"key"`
}

// url decodes the request URL, which may be a bare string or an object.
func (r pmRequest) url() (pmURL, error) {
	if len(r.URL) == 0 || string(r.URL) == "null" {
		return pmURL{}, errors.New("request has no url")
	}
	// String form.
	var str string
	if err := json.Unmarshal(r.URL, &str); err == nil {
		return pmURL{Raw: str}, nil
	}
	var obj pmURL
	if err := json.Unmarshal(r.URL, &obj); err != nil {
		return pmURL{}, err
	}
	return obj, nil
}

// raw returns the best raw URL string for the object: the explicit raw field,
// else a reconstruction from protocol, host and path.
func (u pmURL) raw() string {
	if r := strings.TrimSpace(u.Raw); r != "" {
		return r
	}
	host := u.Host.join(".")
	if host == "" {
		return u.path()
	}
	scheme := strings.TrimSpace(u.Protocol)
	if scheme == "" {
		scheme = "https"
	}
	out := scheme + "://" + host
	if p := u.path(); p != "" {
		out += "/" + strings.TrimLeft(p, "/")
	}
	return out
}

// path returns the path portion as a slash-joined template.
func (u pmURL) path() string {
	return u.Path.join("/")
}

// pmStrOrArr accepts a JSON value that is either a string or an array of
// strings, as Postman writes host and path both ways.
type pmStrOrArr []string

func (p *pmStrOrArr) UnmarshalJSON(b []byte) error {
	b = []byte(strings.TrimSpace(string(b)))
	if len(b) == 0 || string(b) == "null" {
		*p = nil
		return nil
	}
	if b[0] == '[' {
		var arr []string
		if err := json.Unmarshal(b, &arr); err != nil {
			return err
		}
		*p = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	if s == "" {
		*p = nil
		return nil
	}
	*p = []string{s}
	return nil
}

func (p pmStrOrArr) join(sep string) string {
	parts := make([]string, 0, len(p))
	for _, s := range p {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, sep)
}
