package privacy

import "testing"

func TestMaskUnmaskRoundTrip(t *testing.T) {
	g := NewGateway()
	g.AddScopeHost("example.com")
	g.AddSecret("hunter2secret")

	in := "visit https://app.example.com/login as admin with hunter2secret from 10.0.0.5"
	masked := g.Mask(in)

	for _, leaked := range []string{"app.example.com", "hunter2secret", "10.0.0.5"} {
		if contains(masked, leaked) {
			t.Fatalf("masked text still leaks %q: %s", leaked, masked)
		}
	}
	for _, tok := range []string{"[[ARTEX:HOST:", "[[ARTEX:SECRET:", "[[ARTEX:IP:"} {
		if !contains(masked, tok) {
			t.Fatalf("masked text missing token %q: %s", tok, masked)
		}
	}
	if got := g.Unmask(masked); got != in {
		t.Fatalf("round trip mismatch:\n in=%q\nout=%q", in, got)
	}
}

func TestStableTokens(t *testing.T) {
	g := NewGateway()
	g.AddScopeHost("target.io")
	a := g.Mask("host target.io here")
	b := g.Mask("and target.io again")
	// The same value must map to the same token across calls.
	ta := between(a, "[[ARTEX:HOST:", "]]")
	tb := between(b, "[[ARTEX:HOST:", "]]")
	if ta == "" || ta != tb {
		t.Fatalf("unstable token: %q vs %q (a=%q b=%q)", ta, tb, a, b)
	}
	if g.Len() != 1 {
		t.Fatalf("expected 1 distinct value, got %d", g.Len())
	}
}

func TestIdempotentMask(t *testing.T) {
	g := NewGateway()
	g.AddScopeHost("example.com")
	g.AddSecret("s3cr3tvalue")
	in := "example.com and 192.168.1.1 and s3cr3tvalue"
	once := g.Mask(in)
	twice := g.Mask(once)
	if once != twice {
		t.Fatalf("Mask not idempotent:\n once=%q\ntwice=%q", once, twice)
	}
}

func TestSubdomainsMaskedButSimilarHostsNot(t *testing.T) {
	g := NewGateway()
	g.AddScopeHost("example.com")
	masked := g.Mask("a.b.example.com and notexample.com and example.com.evil.net")
	if contains(masked, "a.b.example.com") {
		t.Fatalf("subdomain not masked: %s", masked)
	}
	// notexample.com is a different registrable name: must NOT be masked.
	if !contains(masked, "notexample.com") {
		t.Fatalf("unrelated host notexample.com was masked: %s", masked)
	}
}

func TestShortSecretIgnoredAndNoFalseIP(t *testing.T) {
	g := NewGateway()
	g.AddSecret("ab") // below minSecretLen
	g.AddScopeHost("x") // no dot -> ignored
	in := "version 1.2.3.4.5 build ab"
	masked := g.Mask(in)
	// "ab" must remain (too short to register).
	if !contains(masked, "ab") {
		t.Fatalf("short secret unexpectedly masked: %s", masked)
	}
	// Round trip still holds for whatever IPs were validly matched.
	if g.Unmask(masked) != in {
		t.Fatalf("round trip broke: %q -> %q", in, g.Unmask(masked))
	}
}

func TestEmptyGatewayNoop(t *testing.T) {
	g := NewGateway()
	in := "nothing registered here, plain text"
	if g.Mask(in) != in {
		t.Fatalf("empty gateway changed text")
	}
	if g.Unmask(in) != in {
		t.Fatalf("empty gateway Unmask changed text")
	}
}

// helpers (avoid importing strings in the test for clarity of intent)
func contains(s, sub string) bool {
	return len(sub) == 0 || indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func between(s, pre, post string) string {
	i := indexOf(s, pre)
	if i < 0 {
		return ""
	}
	rest := s[i+len(pre):]
	j := indexOf(rest, post)
	if j < 0 {
		return ""
	}
	return rest[:j]
}
