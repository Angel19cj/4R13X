package llmpool

import (
	"strings"
	"sync/atomic"

	"github.com/Autumn-27/artex/llmpolicy"
)

// Plan item #2: rotate across a pool of API keys for ONE provider profile, so a
// long unattended run survives a single key hitting its rate limit or quota
// instead of failing the whole profile. This complements the existing
// cross-profile failover (Pool): failover switches providers; the key pool
// keeps the same provider alive on the next key first.
//
// It reuses the project's error classification (llmpolicy) so a rotation happens
// on exactly the conditions that mean "this key is spent / throttled", never on
// a malformed request or a content refusal (which the next key would hit too).

// KeyPool holds an ordered set of API keys and a rotating cursor. It is safe for
// concurrent use. A pool with 0 or 1 keys never rotates.
type KeyPool struct {
	keys []string
	idx  atomic.Uint64
}

// NewKeyPool builds a pool from already-cleaned keys (use ParseKeyPool for raw
// input). An empty slice yields a usable, no-op pool (Len 0, Current "").
func NewKeyPool(keys []string) *KeyPool {
	return &KeyPool{keys: keys}
}

// ParseKeyPool splits a raw pool string (from ARTEX_LLM_KEY_POOL or a profile
// field) on commas, newlines and whitespace, trims, drops blanks, and
// de-duplicates while preserving order.
func ParseKeyPool(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		k := strings.TrimSpace(f)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// Len reports how many keys are in the pool.
func (p *KeyPool) Len() int {
	if p == nil {
		return 0
	}
	return len(p.keys)
}

// Current returns the key at the cursor, or "" when the pool is empty.
func (p *KeyPool) Current() string {
	if p == nil || len(p.keys) == 0 {
		return ""
	}
	return p.keys[int(p.idx.Load())%len(p.keys)]
}

// Advance moves to the next key unconditionally and returns it. Used by a caller
// that already decided to rotate (e.g. after ShouldRotateKey).
func (p *KeyPool) Advance() string {
	if p == nil || len(p.keys) == 0 {
		return ""
	}
	p.idx.Add(1)
	return p.Current()
}

// RotateOn advances to the next key when err means the current key is throttled
// or exhausted AND the pool has more than one key. It returns true when it
// rotated (the caller should retry with Current), false otherwise.
func (p *KeyPool) RotateOn(err error) bool {
	if p == nil || len(p.keys) < 2 || !ShouldRotateKey(err) {
		return false
	}
	p.idx.Add(1)
	return true
}

// ShouldRotateKey reports whether err is a per-key limit the next key might not
// share: rate limit (429), auth/credit/quota (401/402), or a gateway that
// reports exhausted quota as a 400 message. A malformed request, a content
// refusal, or a 5xx server error is NOT key-specific and does not rotate.
func ShouldRotateKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if llmpolicy.IsQuotaExhaustedMessage(msg) {
		return true
	}
	switch llmpolicy.HTTPStatus(msg) {
	case 401, 402, 429:
		return true
	}
	return false
}
