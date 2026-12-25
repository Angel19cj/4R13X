package privacy

import (
	"io"
	"strings"
	"testing"
)

// chunkReader hands out the data in fixed-size pieces to exercise token splits
// across read boundaries.
type chunkReader struct {
	data []byte
	size int
	pos  int
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if c.pos >= len(c.data) {
		return 0, io.EOF
	}
	end := c.pos + c.size
	if end > len(c.data) {
		end = len(c.data)
	}
	n := copy(p, c.data[c.pos:end])
	c.pos += n
	return n, nil
}
func (c *chunkReader) Close() error { return nil }

func TestUnmaskReaderAcrossChunkSizes(t *testing.T) {
	g := NewGateway()
	// Populate the reverse map the way a masked request would.
	masked := g.Mask("hosts 10.0.0.1 and 192.168.100.200 and fe80::1 all here")
	full := "stream prefix " + masked + " suffix " + masked + " end"
	want := g.Unmask(full)

	// want must contain the real IPs and no tokens.
	if !strings.Contains(want, "10.0.0.1") || strings.Contains(want, "[[ARTEX:") {
		t.Fatalf("baseline Unmask wrong: %q", want)
	}

	for _, size := range []int{1, 2, 3, 5, 7, 13, 64, 4096} {
		rc := g.UnmaskReader(&chunkReader{data: []byte(full), size: size})
		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("size %d: read: %v", size, err)
		}
		_ = rc.Close()
		if string(got) != want {
			t.Fatalf("size %d mismatch:\n got=%q\nwant=%q", size, got, want)
		}
	}
}

func TestUnmaskReaderNoTokens(t *testing.T) {
	g := NewGateway()
	_ = g.Mask("1.2.3.4") // populate something unrelated
	in := "plain stream with a stray [ bracket and [[ too, but no real token"
	rc := g.UnmaskReader(&chunkReader{data: []byte(in), size: 3})
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != in {
		t.Fatalf("stray-bracket passthrough changed text:\n got=%q\nwant=%q", got, in)
	}
}
