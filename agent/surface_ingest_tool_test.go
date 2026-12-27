package agent

import (
	"testing"

	"github.com/Autumn-27/artex/ingest"
)

// TestSurfaceAssetItems checks the pure mapping from a parsed surface to
// insert_assets items: host-resolvable servers become services, host-resolvable
// endpoints become endpoint assets with their params, and endpoints without a
// resolvable host are counted as unresolved rather than guessed.
func TestSurfaceAssetItems(t *testing.T) {
	s := ingest.Surface{
		Servers: []string{
			"https://api.example.com/v1",   // resolvable -> service
			"https://{tenant}.example.com", // variable host -> dropped
		},
		Endpoints: []ingest.Endpoint{
			{Method: "GET", RawURL: "https://api.example.com/v1/users", Path: "/users",
				Params: []ingest.Param{{Name: "page", In: "query"}}},
			{Method: "POST", RawURL: "", Path: "/local"},              // no host -> unresolved
			{Method: "GET", RawURL: "https://{tenant}.example.com/x"}, // variable -> unresolved
		},
	}
	items, unresolved := surfaceAssetItems(s)

	if unresolved != 2 {
		t.Errorf("unresolved = %d, want 2", unresolved)
	}

	var services, endpoints int
	for _, it := range items {
		switch it.Type {
		case "service":
			services++
			if it.URL != "https://api.example.com/v1" {
				t.Errorf("service URL = %q", it.URL)
			}
		case "endpoint":
			endpoints++
			if it.URL != "https://api.example.com/v1/users" || it.Method != "GET" {
				t.Errorf("endpoint = %+v", it)
			}
			if len(it.Params) != 1 || it.Params[0]["name"] != "page" || it.Params[0]["in"] != "query" {
				t.Errorf("endpoint params = %+v", it.Params)
			}
		default:
			t.Errorf("unexpected item type %q", it.Type)
		}
	}
	if services != 1 || endpoints != 1 {
		t.Errorf("services=%d endpoints=%d, want 1/1", services, endpoints)
	}
}
