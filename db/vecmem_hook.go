package db

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/vecmem"
)

// Vector memory (optional, roadmap item 2). These helpers connect ARTEX's
// exploration graph to the opt-in engagement_memory store (vecmem). Everything
// here is a no-op unless ARTEX_VECTOR_MEMORY is on and an embeddings endpoint is
// configured, so a default install is unaffected.

// vecmemConfig resolves the embeddings endpoint. Precedence:
//  1. the dedicated ARTEX_EMBED_* variables (cloud OR local Ollama), else
//  2. the active LLM profile's base URL and key, with the embedding model and
//     dimension still taken from ARTEX_EMBED_MODEL / ARTEX_EMBED_DIM — a chat
//     model is never used to embed.
func (d *DB) vecmemConfig() (vecmem.Config, bool) {
	if cfg, ok := vecmem.ConfigFromEnv(); ok {
		return cfg, true
	}
	model := strings.TrimSpace(os.Getenv("ARTEX_EMBED_MODEL"))
	if model == "" {
		return vecmem.Config{}, false
	}
	p, err := d.ActiveProfile()
	if err != nil || p == nil || strings.TrimSpace(p.BaseURL) == "" {
		return vecmem.Config{}, false
	}
	dim := 0 // 0 = autodetect from the model's first response (vecmem.noteObservedDim)
	if v, e := strconv.Atoi(strings.TrimSpace(os.Getenv("ARTEX_EMBED_DIM"))); e == nil && v > 0 {
		dim = v // explicit override keeps a strict length check
	}
	return vecmem.Config{BaseURL: p.BaseURL, APIKey: p.APIKey, Model: model, Dim: dim}, true
}

// vecmemTTL reads the retention window; 0 (default) keeps rows indefinitely.
func vecmemTTL() time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("ARTEX_VECTOR_MEMORY_TTL_DAYS"))); err == nil && v > 0 {
		return time.Duration(v) * 24 * time.Hour
	}
	return 0
}

// noteMemory embeds a fact/finding node and stores it in vector memory, off the
// caller's goroutine and best-effort. Called right after a node is committed.
func (d *DB) noteMemory(expID int64, kind string, payload []byte) {
	if !vecmem.Enabled() || (kind != "fact" && kind != "finding") {
		return
	}
	cfg, ok := d.vecmemConfig()
	if !ok {
		return
	}
	content := strings.TrimSpace(string(payload))
	if len(content) > 800 {
		content = content[:800]
	}
	tenant := strconv.FormatInt(expID, 10)
	vecmem.GoStore(cfg, d.DB, tenant, tenant, kind, "", content, "unknown", vecmemTTL())
}

// RecallForGoal returns a context block of the nearest prior-engagement memories
// to a goal, tenant-scoped to the exploration. "" when memory is off, the goal
// is empty, or nothing matches. Wire this into the planner's context assembly:
//
//	if blk := pg.RecallForGoal(ctx, expID, goal, 5); blk != "" { context += "\n" + blk }
func (d *DB) RecallForGoal(ctx context.Context, expID int64, goal string, k int) string {
	if !vecmem.Enabled() || strings.TrimSpace(goal) == "" {
		return ""
	}
	cfg, ok := d.vecmemConfig()
	if !ok {
		return ""
	}
	vec, err := vecmem.Embed(ctx, cfg, goal)
	if err != nil {
		return ""
	}
	mems, err := vecmem.Retrieve(ctx, d.DB, strconv.FormatInt(expID, 10), vec, k)
	if err != nil {
		return ""
	}
	return vecmem.RecallBlock(mems)
}
