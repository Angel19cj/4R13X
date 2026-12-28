package agent

import (
	"context"
	"errors"
	"iter"
	"testing"

	"github.com/Autumn-27/artex/llmpolicy"
	"github.com/Autumn-27/norma/llm"
)

// fakeKeyProvider reports which key built it (via stop reason / event text) and
// optionally fails every call with a fixed error, to drive key rotation.
type fakeKeyProvider struct {
	key string
	err error
}

func (f *fakeKeyProvider) Complete(context.Context, llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	return llm.Message{}, f.key, llm.Usage{}, f.err
}

func (f *fakeKeyProvider) Stream(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(yield func(llm.StreamEvent, error) bool) {
		if f.err != nil {
			yield(llm.StreamEvent{}, f.err) // pre-content error, nothing emitted
			return
		}
		yield(llm.StreamEvent{Text: f.key}, nil)
	}
}

func poolAndBuild(t *testing.T, keys []string, behavior map[string]error) (*keyRotatingProvider, *[]string) {
	t.Helper()
	built := &[]string{}
	build := func(key string) (llm.Provider, error) {
		*built = append(*built, key)
		return &fakeKeyProvider{key: key, err: behavior[key]}, nil
	}
	kp := llmpolicy.NewKeyPool(keys)
	first, err := build(kp.Current())
	if err != nil {
		t.Fatal(err)
	}
	return newKeyRotatingProvider(first, kp, build), built
}

func TestKeyRotatingCompleteReachesWorkingKey(t *testing.T) {
	p, built := poolAndBuild(t, []string{"k1", "k2", "k3"}, map[string]error{
		"k1": errors.New("HTTP 401 invalid api key"),
		"k2": errors.New("HTTP 429 too many requests"),
		"k3": nil,
	})
	_, stop, _, err := p.Complete(context.Background(), llm.CompletionRequest{})
	if err != nil {
		t.Fatalf("rotation should reach the working key, got err=%v (built=%v)", err, *built)
	}
	if stop != "k3" {
		t.Fatalf("expected k3 to serve the request, got %q (built=%v)", stop, *built)
	}
}

func TestKeyRotatingCompleteDoesNotRotateOnNonKeyError(t *testing.T) {
	p, built := poolAndBuild(t, []string{"k1", "k2"}, map[string]error{
		"k1": errors.New("status 400 malformed json"), // not key-specific
		"k2": nil,
	})
	_, stop, _, err := p.Complete(context.Background(), llm.CompletionRequest{})
	if err == nil {
		t.Fatal("a 400 malformed request must not rotate keys")
	}
	if stop != "k1" || len(*built) != 1 {
		t.Fatalf("must stay on the first key, got stop=%q built=%v", stop, *built)
	}
}

func TestKeyRotatingCompleteExhaustsAllKeys(t *testing.T) {
	// Every key throttled: at most Len-1 rotations, then the last error surfaces.
	p, built := poolAndBuild(t, []string{"k1", "k2", "k3"}, map[string]error{
		"k1": errors.New("HTTP 429"), "k2": errors.New("HTTP 429"), "k3": errors.New("HTTP 429"),
	})
	if _, _, _, err := p.Complete(context.Background(), llm.CompletionRequest{}); err == nil {
		t.Fatal("all keys throttled must end in an error")
	}
	// first build (k1) + 2 rotations (k2, k3) = 3 builds total.
	if len(*built) != 3 {
		t.Fatalf("expected each of 3 keys tried once (3 builds), got %v", *built)
	}
}

func TestKeyRotatingStreamRotatesPreContent(t *testing.T) {
	p, _ := poolAndBuild(t, []string{"k1", "k2"}, map[string]error{
		"k1": errors.New("HTTP 401"), // fails before emitting
		"k2": nil,
	})
	var got string
	for ev, err := range p.Stream(context.Background(), llm.CompletionRequest{}) {
		if err != nil {
			t.Fatalf("stream should recover on k2, saw err=%v", err)
		}
		got = ev.Text
	}
	if got != "k2" {
		t.Fatalf("expected the second key to serve the stream, got %q", got)
	}
}
