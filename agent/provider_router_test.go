package agent

import (
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestSplitModelRef(t *testing.T) {
	cases := []struct{ ref, prov, model string }{
		{"openrouter/openai/gpt-4o", "openrouter", "openai/gpt-4o"}, // model keeps its slash
		{"deepseek/deepseek-chat", "deepseek", "deepseek-chat"},
		{"anthropic/claude-opus-4-8", "anthropic", "claude-opus-4-8"},
		{"gpt-4o", "", "gpt-4o"},                   // bare model, no known prefix
		{"unknownvendor/x", "", "unknownvendor/x"}, // unknown prefix → whole is model
	}
	for _, c := range cases {
		p, m := SplitModelRef(c.ref)
		if p != c.prov || m != c.model {
			t.Errorf("SplitModelRef(%q) = (%q,%q), want (%q,%q)", c.ref, p, m, c.prov, c.model)
		}
	}
}

func TestResolveModelRef(t *testing.T) {
	c, ok := ResolveModelRef("openrouter/meta-llama/llama-3.1-70b", "sk-test", "")
	if !ok {
		t.Fatal("expected openrouter to resolve with an explicit key")
	}
	if c.Format != llm.FormatOpenAI {
		t.Errorf("openrouter format = %q, want openai", c.Format)
	}
	if c.BaseURL != "https://openrouter.ai/api/v1" {
		t.Errorf("openrouter base = %q", c.BaseURL)
	}
	if c.Model != "meta-llama/llama-3.1-70b" {
		t.Errorf("model = %q", c.Model)
	}
	if c.APIKey != "sk-test" {
		t.Errorf("key not carried through: %q", c.APIKey)
	}
}

func TestResolveModelRefNeedsKey(t *testing.T) {
	// deepseek needs a key; with none passed and (in a clean test env) no env var,
	// it must fail closed rather than ship a keyless request.
	t.Setenv("DEEPSEEK_API_KEY", "")
	if _, ok := ResolveModelRef("deepseek/deepseek-chat", "", ""); ok {
		t.Error("expected deepseek to fail closed without a key")
	}
}

func TestResolveModelRefEnvKey(t *testing.T) {
	t.Setenv("GROQ_API_KEY", "gsk-env")
	c, ok := ResolveModelRef("groq/llama-3.1-8b-instant", "", "")
	if !ok {
		t.Fatal("expected groq to resolve from its env key")
	}
	if c.APIKey != "gsk-env" {
		t.Errorf("env key not read: %q", c.APIKey)
	}
}

func TestResolveFormatForPinsContract(t *testing.T) {
	if resolveFormatFor("anthropic") != llm.FormatAnthropic {
		t.Error("anthropic must map to the Anthropic format")
	}
	if resolveFormatFor("openrouter") != llm.FormatOpenAI {
		t.Error("openrouter must map to the OpenAI wire format")
	}
	if resolveFormatFor("ollama") != FormatOllama {
		t.Error("ollama must map to the Ollama sentinel")
	}
}
