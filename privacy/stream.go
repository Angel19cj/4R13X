package privacy

import (
	"io"
	"strings"
)

// UnmaskReader wraps r so that tokens in the stream are restored to their real
// values as bytes flow, without buffering the whole response. It is safe across
// read boundaries: a token split between two reads is held back until it is
// complete. Call it only after the matching request has been masked, so the
// gateway's reverse map is fully populated.
func (g *Gateway) UnmaskReader(r io.ReadCloser) io.ReadCloser {
	return &unmaskReader{src: r, gw: g}
}

type unmaskReader struct {
	src     io.ReadCloser
	gw      *Gateway
	pending []byte // raw bytes that may still contain a partial trailing token
	out     []byte // unmasked bytes ready to hand back
	eof     bool
}

func (u *unmaskReader) Read(p []byte) (int, error) {
	for len(u.out) == 0 && !u.eof {
		tmp := make([]byte, 32*1024)
		n, err := u.src.Read(tmp)
		if n > 0 {
			u.pending = append(u.pending, tmp[:n]...)
			safe, rest := splitForUnmask(u.pending)
			if len(safe) > 0 {
				u.out = append(u.out, []byte(u.gw.Unmask(string(safe)))...)
			}
			u.pending = append(u.pending[:0:0], rest...)
		}
		if err == io.EOF {
			u.eof = true
			if len(u.pending) > 0 {
				u.out = append(u.out, []byte(u.gw.Unmask(string(u.pending)))...)
				u.pending = nil
			}
		} else if err != nil {
			return 0, err
		}
	}
	if len(u.out) == 0 && u.eof {
		return 0, io.EOF
	}
	n := copy(p, u.out)
	u.out = u.out[n:]
	return n, nil
}

func (u *unmaskReader) Close() error { return u.src.Close() }

// splitForUnmask returns the prefix of b that is safe to unmask now (it cannot
// contain the start of a token that continues past b) and the remainder to hold
// back. Tokens always begin with "[[" and end with "]]".
func splitForUnmask(b []byte) (safe, rest []byte) {
	s := string(b)
	if i := strings.LastIndex(s, "[["); i >= 0 && !strings.Contains(s[i:], "]]") {
		return b[:i], b[i:]
	}
	// Hold a lone trailing '[' that could become "[[" on the next read.
	if len(b) > 0 && b[len(b)-1] == '[' {
		return b[:len(b)-1], b[len(b)-1:]
	}
	return b, nil
}
