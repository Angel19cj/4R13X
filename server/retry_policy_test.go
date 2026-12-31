package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestIntentRetryMaxParsing(t *testing.T) {
	cases := map[string]int{"": 0, "0": 0, "-3": 0, "2": 2, "10": 10, "99": 10, "abc": 0}
	for in, want := range cases {
		t.Setenv("ARTEX_INTENT_RETRY_MAX", in)
		if got := intentRetryMax(); got != want {
			t.Errorf("intentRetryMax(%q)=%d want %d", in, got, want)
		}
	}
	os.Unsetenv("ARTEX_INTENT_RETRY_MAX")
}

func TestIsRetriableBlock(t *testing.T) {
	retriable := []error{
		errors.New("dial tcp 10.0.0.1:443: connect: connection refused"),
		errors.New("read: connection reset by peer"),
		errors.New("Get \"https://x\": net/http: TLS handshake timeout"),
		errors.New("upstream returned 503 Service Unavailable"),
		errors.New("502 Bad Gateway"),
		fmt.Errorf("wrapped: %w", errors.New("i/o timeout")),
	}
	for _, err := range retriable {
		if !isRetriableBlock(err) {
			t.Errorf("expected retriable: %v", err)
		}
	}
	notRetriable := []error{
		nil,
		errors.New("target out of scope"),
		errors.New("no injectable parameter found"),
		context.Canceled,
		context.DeadlineExceeded,
		fmt.Errorf("wrapped cancel: %w", context.Canceled),
	}
	for _, err := range notRetriable {
		if isRetriableBlock(err) {
			t.Errorf("expected NOT retriable: %v", err)
		}
	}
}

func TestShouldRetryIntent(t *testing.T) {
	transient := errors.New("connection refused")
	logic := errors.New("out of scope")

	// disabled (max 0) never retries, even on a transient error.
	if shouldRetryIntent(transient, 0, 0) {
		t.Error("max=0 must disable retry")
	}
	// transient within budget retries.
	if !shouldRetryIntent(transient, 0, 3) {
		t.Error("transient within budget should retry")
	}
	if !shouldRetryIntent(transient, 2, 3) {
		t.Error("transient at attempt 2/3 should retry")
	}
	// budget exhausted stops.
	if shouldRetryIntent(transient, 3, 3) {
		t.Error("attempts==max must stop")
	}
	// logic error never retries regardless of budget.
	if shouldRetryIntent(logic, 0, 3) {
		t.Error("logic error must not retry")
	}
}
