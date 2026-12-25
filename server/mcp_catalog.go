package server

import (
	_ "embed"
	"encoding/json"
	"net/http"
)

// mcpCatalogRaw is a curated list of recommended MCP servers an operator can
// add quickly. It is only metadata to prefill the add form — nothing here runs
// until the operator saves and enables a server. Every entry's suggested risk
// level is "ask" or "deny", never "allow", so adding from the catalog can never
// silently widen what the agent may do (the governance stance of this edition).
//
//go:embed mcp_catalog.json
var mcpCatalogRaw []byte

type mcpCatalogEntry struct {
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	Transport          string            `json:"transport"` // stdio | http
	Command            string            `json:"command,omitempty"`
	Args               []string          `json:"args,omitempty"`
	URL                string            `json:"url,omitempty"`
	Env                map[string]string `json:"env,omitempty"`
	SuggestedRiskLevel string            `json:"suggested_risk_level"` // ask | deny (never allow)
	Homepage           string            `json:"homepage,omitempty"`
	Notes              string            `json:"notes,omitempty"`
}

func mcpCatalog() ([]mcpCatalogEntry, error) {
	var c []mcpCatalogEntry
	if err := json.Unmarshal(mcpCatalogRaw, &c); err != nil {
		return nil, err
	}
	return c, nil
}

// pgMCPCatalog returns the recommended MCP server catalog (read-only metadata).
func (s *Server) pgMCPCatalog(w http.ResponseWriter, r *http.Request) {
	c, err := mcpCatalog()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}
