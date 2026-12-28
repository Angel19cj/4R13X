package agent

import (
	"context"
	"iter"
	"sync"

	"github.com/Autumn-27/artex/llmpolicy"
	"github.com/Autumn-27/norma/llm"
)

// Plan item #2: keyRotatingProvider wraps a single-key llm.Provider with a pool
// of API keys for the SAME provider. When a call fails with a per-key error
// (401/402/429/quota — llmpolicy.ShouldRotateKey), it rotates to the next key,
// rebuilds the inner provider through build, and retries. It never rotates on a
// malformed request, a content refusal, or a 5xx — the next key would hit those
// too. This complements cross-profile failover (llmpool.Pool): the key pool
// keeps the same provider alive on the next key first.
//
// A build error during rotation stops rotation and surfaces the last real error,
// never a rebuild detail. At most pool.Len()-1 rotations per call, so each other
// key is tried at most once.
type keyRotatingProvider struct {
	mu    sync.Mutex
	prov  llm.Provider
	pool  *llmpolicy.KeyPool
	build func(apiKey string) (llm.Provider, error)
}

func newKeyRotatingProvider(first llm.Provider, pool *llmpolicy.KeyPool, build func(string) (llm.Provider, error)) *keyRotatingProvider {
	return &keyRotatingProvider{prov: first, pool: pool, build: build}
}

func (p *keyRotatingProvider) current() llm.Provider {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.prov
}

// rotate rebuilds the inner provider for the key the pool cursor now points at
// (RotateOn already advanced it) and installs it. It returns the new provider,
// or an error if the rebuild failed (the caller then stops rotating).
func (p *keyRotatingProvider) rotate() (llm.Provider, error) {
	np, err := p.build(p.pool.Current())
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.prov = np
	p.mu.Unlock()
	return np, nil
}

func (p *keyRotatingProvider) Complete(ctx context.Context, req llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	msg, stop, usage, err := p.current().Complete(ctx, req)
	// RotateOn advances the cursor and reports true only for a rotatable error on
	// a multi-key pool; the short-circuit means it is not consulted once the error
	// is terminal or the retry budget is spent.
	for attempts := 0; err != nil && attempts < p.pool.Len()-1 && p.pool.RotateOn(err); attempts++ {
		np, berr := p.rotate()
		if berr != nil {
			break // keep the last provider error, not the rebuild failure
		}
		msg, stop, usage, err = np.Complete(ctx, req)
	}
	return msg, stop, usage, err
}

func (p *keyRotatingProvider) Stream(ctx context.Context, req llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		for attempts := 0; ; attempts++ {
			prov := p.current()
			emitted := false
			rotate := false
			for ev, err := range prov.Stream(ctx, req) {
				// Only a pre-content error on a fresh key is safe to retry: once any
				// event reached the consumer, rotating would replay a partial stream.
				if err != nil && !emitted && attempts < p.pool.Len()-1 && p.pool.RotateOn(err) {
					rotate = true
					break
				}
				emitted = true
				if !yield(ev, err) {
					return
				}
				if err != nil {
					return // terminal error already delivered
				}
			}
			if !rotate {
				return // stream finished, or the error was already yielded
			}
			if _, berr := p.rotate(); berr != nil {
				// Can't rebuild on the next key: nothing was emitted yet, so surface
				// a terminal error rather than ending the stream silently.
				yield(llm.StreamEvent{}, berr)
				return
			}
		}
	}
}
