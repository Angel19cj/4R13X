# LLM providers

ARTEX runs on any **OpenAI-compatible** or **Anthropic** endpoint. A profile is
`{format, base URL, model, key}`; the format selects the wire protocol and the
base URL points at the provider. Local models work the same way through Ollama.

Gap #4 removes the friction of hand-entering each provider's base URL: a short
`provider/model` reference resolves to a full config.

## Provider-aliased model references

Set the model as `provider/model` and ARTEX fills in the base URL and reads the
key from the provider's env var:

```
openrouter/openai/gpt-4o
deepseek/deepseek-chat
groq/llama-3.1-70b-versatile
anthropic/claude-opus-4-8
ollama/llama3.2
```

A bare model with no known prefix (e.g. `gpt-4o`) defaults to Anthropic when
`ANTHROPIC_API_KEY` is set, otherwise OpenAI. An unknown prefix is treated as
part of the model name, so OpenRouter ids like `openai/gpt-4o` keep their slash.

### Built-in aliases

| Alias | Wire format | Base URL | API key env |
|---|---|---|---|
| `anthropic` | Anthropic | (default) | `ANTHROPIC_API_KEY` |
| `openai` | OpenAI | (default) | `OPENAI_API_KEY` |
| `openrouter` | OpenAI | `openrouter.ai/api/v1` | `OPENROUTER_API_KEY` |
| `deepseek` | OpenAI | `api.deepseek.com` | `DEEPSEEK_API_KEY` |
| `groq` | OpenAI | `api.groq.com/openai/v1` | `GROQ_API_KEY` |
| `together` | OpenAI | `api.together.xyz/v1` | `TOGETHER_API_KEY` |
| `fireworks` | OpenAI | `api.fireworks.ai/inference/v1` | `FIREWORKS_API_KEY` |
| `xai` | OpenAI | `api.x.ai/v1` | `XAI_API_KEY` |
| `mistral` | OpenAI | `api.mistral.ai/v1` | `MISTRAL_API_KEY` |
| `perplexity` | OpenAI | `api.perplexity.ai` | `PERPLEXITY_API_KEY` |
| `moonshot` | OpenAI | `api.moonshot.ai/v1` | `MOONSHOT_API_KEY` |
| `google` | OpenAI | Gemini OpenAI-compat `/v1beta/openai` | `GEMINI_API_KEY` |
| `ollama` | Ollama (local) | `127.0.0.1:11434/v1` | — |

Adding a provider that speaks the OpenAI chat-completions format is one row in
`providerAliases` (`agent/provider_router.go`) — no new code.

## Governance

- The **privacy gateway** and **egress governor** sit in front of every provider
  this resolves. For a third-party aggregator, keeping the gateway on is
  recommended so target IPs are masked from the provider.
- Keys live only in `.env` / saved profiles / the provider env vars — never in
  logs or commits. A provider that needs a key and has none **fails closed**;
  ARTEX never ships a keyless request to a public endpoint.
- Bedrock gateways (SigV4) keep their dedicated `bedrock-gateway` format and are
  configured explicitly (URL + token), not via an alias.

## Subscription login (design, not yet implemented)

A device-flow "log in with your ChatGPT/Claude subscription" (no API key) is on
the roadmap. It is deliberately **not** shipped yet: it would store a
provider OAuth token, which must be encrypted at rest under the same key policy
as the rest of ARTEX's secrets and must still pass through the egress governor.
Until then, use an API key via the aliases above. The intended shape:

- `subscription/<model>` resolves a device-flow token from `keys/`, refreshed
  out of band; the token is encrypted with the server secret, never logged.
- The gateway/governor path is unchanged — subscription auth changes only how the
  bearer is obtained, not what leaves the box.
