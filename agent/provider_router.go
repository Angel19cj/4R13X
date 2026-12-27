package agent

import (
	"os"
	"strings"

	"github.com/Autumn-27/norma/llm"
)

// Gap #4 vs Strix: provider breadth without a new wire protocol. ARTEX already
// talks to any OpenAI-compatible or Anthropic endpoint through a profile's
// Format + BaseURL; the friction is making the operator hand-enter each
// provider's base URL. providerAliases turns a short "alias/model" reference
// (LiteLLM-style) into a ready Config, so switching providers is a one-string
// change. The privacy gateway and egress governor still sit in front of every
// provider this resolves — nothing here widens what leaves the box.

// providerKind names which ConfigFrom provider token an alias maps onto. Every
// third-party alias here is OpenAI-wire-compatible; Anthropic is its own format.
type providerAlias struct {
	// configProvider is the token understood by ConfigFrom ("openai" or "" for
	// Anthropic). Aliases never introduce a new protocol — only a base URL.
	configProvider string
	baseURL        string // API base; "" means the format's public default
	apiKeyEnv      string // env var the key is read from when none is passed
	note           string // human description for docs / UI
}

// providerAliases is the versioned routing table. Add a provider by adding a
// row: as long as it speaks the OpenAI chat-completions wire format, no code
// changes are needed. Keys are lower-case and matched on the reference prefix.
var providerAliases = map[string]providerAlias{
	"anthropic":  {"", "", "ANTHROPIC_API_KEY", "Anthropic API (native)"},
	"openai":     {"openai", "", "OPENAI_API_KEY", "OpenAI API"},
	"openrouter": {"openai", "https://openrouter.ai/api/v1", "OPENROUTER_API_KEY", "OpenRouter aggregator"},
	"deepseek":   {"openai", "https://api.deepseek.com", "DEEPSEEK_API_KEY", "DeepSeek"},
	"groq":       {"openai", "https://api.groq.com/openai/v1", "GROQ_API_KEY", "Groq"},
	"together":   {"openai", "https://api.together.xyz/v1", "TOGETHER_API_KEY", "Together AI"},
	"fireworks":  {"openai", "https://api.fireworks.ai/inference/v1", "FIREWORKS_API_KEY", "Fireworks AI"},
	"xai":        {"openai", "https://api.x.ai/v1", "XAI_API_KEY", "xAI (Grok)"},
	"mistral":    {"openai", "https://api.mistral.ai/v1", "MISTRAL_API_KEY", "Mistral"},
	"perplexity": {"openai", "https://api.perplexity.ai", "PERPLEXITY_API_KEY", "Perplexity"},
	"moonshot":   {"openai", "https://api.moonshot.ai/v1", "MOONSHOT_API_KEY", "Moonshot (Kimi)"},
	"google":     {"openai", "https://generativelanguage.googleapis.com/v1beta/openai", "GEMINI_API_KEY", "Google Gemini (OpenAI-compatible)"},
	"ollama":     {"ollama", "", "", "Local Ollama"},
}

// KnownProviderAliases returns the alias keys and their human notes, for docs
// and the profile UI. The map is small and read-only.
func KnownProviderAliases() map[string]string {
	out := make(map[string]string, len(providerAliases))
	for k, a := range providerAliases {
		out[k] = a.note
	}
	return out
}

// SplitModelRef splits a "provider/model" reference. When the part before the
// first "/" is a known alias, it is the provider and the remainder (which may
// itself contain "/", as OpenRouter model ids do) is the model. Otherwise the
// whole string is the model and the provider is empty (caller picks a default).
func SplitModelRef(ref string) (provider, model string) {
	ref = strings.TrimSpace(ref)
	if i := strings.IndexByte(ref, '/'); i > 0 {
		head := strings.ToLower(ref[:i])
		if _, ok := providerAliases[head]; ok {
			return head, strings.TrimSpace(ref[i+1:])
		}
	}
	return "", ref
}

// ResolveModelRef turns a "provider/model" (or bare "model") reference into a
// Config. apiKey, when empty, is read from the alias's env var. It returns false
// when the provider needs a key and none is available, or when a bare reference
// matches no provider and no credential is present to pick a default.
func ResolveModelRef(ref, apiKey, proxy string) (Config, bool) {
	provider, model := SplitModelRef(ref)

	var alias providerAlias
	if provider != "" {
		alias = providerAliases[provider]
	} else {
		// Bare model: default to Anthropic if its key is set, else OpenAI.
		switch {
		case strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")) != "":
			provider, alias = "anthropic", providerAliases["anthropic"]
		case strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) != "":
			provider, alias = "openai", providerAliases["openai"]
		default:
			return Config{}, false
		}
	}

	key := strings.TrimSpace(apiKey)
	if key == "" && alias.apiKeyEnv != "" {
		key = strings.TrimSpace(os.Getenv(alias.apiKeyEnv))
	}

	c := ConfigFrom(alias.configProvider, model, alias.baseURL, key, proxy)
	if c.APIKey == "" && c.NeedsAPIKey() {
		return Config{}, false
	}
	return c, true
}

// resolveFormatFor is a tiny helper exported for tests: the llm.Format an alias
// resolves to. Keeps the alias→format contract pinned.
func resolveFormatFor(provider string) llm.Format {
	switch providerAliases[provider].configProvider {
	case "openai":
		return llm.FormatOpenAI
	case "ollama":
		return FormatOllama
	default:
		return llm.FormatAnthropic
	}
}
