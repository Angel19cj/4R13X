package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const MCPBridge = "/usr/local/bin/artex-mcp-bridge"
const MCPMaxBytes = 900 << 10
const componentMCP = "mcp"
const labelMCPName = "artex.mcp"
const labelMCPConfig = "artex.mcp_config"

var mcpNameRE = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// MCPProfile is read only from the runner administrator's file. It is never
// accepted from the panel, a task, or a tool invocation.
type MCPProfile struct {
	Image     string            `json:"image"`
	Command   string            `json:"command"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	MemoryMiB int64             `json:"memory_mib"`
	// RiskLevel classifies the tools this MCP server exposes for the governance
	// gate: "allow" runs without asking, "ask" requires human approval on every
	// call, "deny" blocks it. Empty means "ask": an unclassified server is never
	// auto-allowed, so adding a tool catalog (roadmap item 6) cannot silently
	// grant it. ToolRiskLevels overrides this per named tool.
	RiskLevel      string            `json:"risk_level,omitempty"`
	ToolRiskLevels map[string]string `json:"tool_risk_levels,omitempty"`
}

// mcpRiskLevels are the governance actions a risk_level may name.
var mcpRiskLevels = map[string]bool{"allow": true, "ask": true, "deny": true}

// RiskFor returns the governance action for one tool of this server: the
// per-tool override when set, otherwise the server RiskLevel, otherwise "ask".
// The fallback is deliberately the safe one — an unclassified MCP tool always
// asks for human approval rather than running unchecked.
func (p MCPProfile) RiskFor(tool string) string {
	if lvl, ok := p.ToolRiskLevels[tool]; ok {
		return lvl
	}
	if p.RiskLevel != "" {
		return p.RiskLevel
	}
	return "ask"
}

// validateMCPRisk checks the risk classification of one profile.
func validateMCPRisk(p MCPProfile) error {
	if p.RiskLevel != "" && !mcpRiskLevels[p.RiskLevel] {
		return errors.New("risk_level must be allow, ask or deny")
	}
	if len(p.ToolRiskLevels) > 256 {
		return errors.New("at most 256 tool_risk_levels per server")
	}
	for tool, lvl := range p.ToolRiskLevels {
		if !mcpNameRE.MatchString(tool) {
			return fmt.Errorf("tool_risk_levels has an invalid tool name %q", tool)
		}
		if !mcpRiskLevels[lvl] {
			return fmt.Errorf("tool_risk_levels[%q] must be allow, ask or deny", tool)
		}
	}
	return nil
}

func LoadMCPProfiles(path string) (map[string]MCPProfile, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var profiles map[string]MCPProfile
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(&profiles); err != nil {
		return nil, fmt.Errorf("invalid MCP profiles file")
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("trailing MCP profiles data")
	}
	if len(profiles) > 16 {
		return nil, errors.New("at most 16 MCP profiles are supported")
	}
	for name, p := range profiles {
		if !mcpNameRE.MatchString(name) || p.Image == "" || !filepath.IsAbs(p.Command) || p.MemoryMiB < 128 || p.MemoryMiB > 32768 {
			return nil, fmt.Errorf("invalid MCP profile: require name, image, absolute command and memory_mib (128..32768)")
		}
		for _, value := range append([]string{p.Image, p.Command}, p.Args...) {
			if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) {
				return nil, errors.New("MCP profile contains control characters")
			}
		}
		if err := ValidateEnv(p.Env); err != nil {
			return nil, fmt.Errorf("MCP profile %s: %w", name, err)
		}
		if err := validateMCPRisk(p); err != nil {
			return nil, fmt.Errorf("MCP profile %s: %w", name, err)
		}
	}
	return profiles, nil
}

type MCPRequest struct {
	Server       string          `json:"server"`
	Method       string          `json:"method"`
	Name         string          `json:"name,omitempty"`
	Input        json.RawMessage `json:"input,omitempty"`
	TimeoutMS    int             `json:"timeout_ms"`
	ScopeDomains []string        `json:"scope_domains,omitempty"`
	ScopeCIDRs   []string        `json:"scope_cidrs,omitempty"`
	// DenyRules are the task's block rules, as an exec request carries them:
	// both build the same proxy policy, so neither may leave them out.
	DenyRules []DenyRule `json:"deny_rules,omitempty"`
}

type MCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema"`
}

type MCPResponse struct {
	Tools  []MCPTool       `json:"tools,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
	Reset  bool            `json:"reset,omitempty"`
}

type MCPRunner interface {
	MCP(context.Context, string, MCPRequest) (MCPResponse, error)
}

func (c *Client) MCP(ctx context.Context, taskID string, req MCPRequest) (MCPResponse, error) {
	var out MCPResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/tasks/"+url.PathEscape(taskID)+"/mcp", req, &out)
	return out, err
}

func (rs *RunnerServer) handleMCP(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("id")
	if err := ValidateTaskID(taskID); err != nil {
		writeRunnerErr(w, 400, err.Error())
		return
	}
	var req MCPRequest
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, MCPMaxBytes))
	d.DisallowUnknownFields() // In particular, image/command/env/mounts are not request fields.
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || !mcpNameRE.MatchString(req.Server) || (req.Method != "list" && req.Method != "call") || req.TimeoutMS < 1 || req.TimeoutMS > MaxTimeoutMS-10000 {
		writeRunnerErr(w, 400, "invalid MCP request")
		return
	}
	scope := ExecRequest{Argv: []string{"true"}, ScopeDomains: req.ScopeDomains, ScopeCIDRs: req.ScopeCIDRs, DenyRules: req.DenyRules}
	if err := ValidateExecRequest(&scope); err != nil {
		writeRunnerErr(w, 400, "invalid MCP scope")
		return
	}
	req.ScopeDomains, req.ScopeCIDRs, req.DenyRules = scope.ScopeDomains, scope.ScopeCIDRs, scope.DenyRules
	b, ok := rs.backend.(MCPRunner)
	if !ok {
		writeRunnerErr(w, 400, "task-scoped stdio MCP requires the Docker backend")
		return
	}
	out, err := b.MCP(r.Context(), taskID, req)
	// A request deadline is not a runner outage. Preserve any session reset,
	// but do not turn an ordinary timeout into the transport's unavailable error.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		out.Error = "MCP request canceled or timed out"
		writeRunnerJSON(w, 200, out)
		return
	}
	if err != nil {
		rs.writeBackendErr(w, err)
		return
	}
	writeRunnerJSON(w, 200, out)
}
