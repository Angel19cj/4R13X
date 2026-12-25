package server

import (
	"bytes"
	"io"
	"net/http"

	"github.com/Autumn-27/artex/privacy"
)

// privacyModelTransport layers a reversible privacy gateway over the model
// transport: before a request leaves for the provider, target IP addresses in
// its body are masked with stable tokens; the response body is unmasked as it
// streams back, so the agent still sees the real values. A fresh gateway per
// request keeps the mapping scoped to that exchange (no cross-request state).
//
// It is a privacy aid, not a security boundary: only IP addresses are masked in
// this layer, and the gateway leaves the body untouched when it finds none.
type privacyModelTransport struct {
	inner http.RoundTripper
}

func (t *privacyModelTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	gw := privacy.NewGateway()
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		masked := []byte(gw.Mask(string(raw)))
		req.Body = io.NopCloser(bytes.NewReader(masked))
		req.ContentLength = int64(len(masked))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(masked)), nil }
	}
	resp, err := t.inner.RoundTrip(req)
	if err != nil || resp == nil {
		return resp, err
	}
	// Only wrap the response when the request actually masked something, so an
	// exchange with no target IPs pays no cost and is byte-for-byte unchanged.
	if gw.Len() > 0 && resp.Body != nil {
		resp.Body = gw.UnmaskReader(resp.Body)
		// The unmasked body no longer matches the advertised length.
		resp.ContentLength = -1
		resp.Header.Del("Content-Length")
	}
	return resp, nil
}
