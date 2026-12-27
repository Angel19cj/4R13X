package ingest

import "testing"

const postmanCollection = `{
  "info": {"name": "Demo", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
  "variable": [{"key": "base_url", "value": "https://api.example.com"}],
  "item": [
    {
      "name": "folder",
      "item": [
        {
          "name": "get user",
          "request": {
            "method": "get",
            "header": [{"key": "Authorization", "value": "Bearer x"}],
            "url": {
              "raw": "{{base_url}}/users/1?expand=roles",
              "host": ["{{base_url}}"],
              "path": ["users", "1"],
              "query": [{"key": "expand", "value": "roles"}]
            }
          }
        }
      ]
    },
    {
      "name": "create",
      "request": {
        "method": "POST",
        "url": "https://api.example.com/users",
        "body": {"mode": "raw", "raw": "{}"}
      }
    },
    {
      "name": "bad",
      "request": {"method": "GET"}
    }
  ]
}`

func TestParsePostman(t *testing.T) {
	s, err := ParsePostman([]byte(postmanCollection))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s.Kind != KindPostman {
		t.Errorf("kind = %q", s.Kind)
	}
	if got := s.Hosts(); len(got) != 1 || got[0] != "api.example.com" {
		t.Errorf("hosts = %v", got)
	}

	get := findEP(t, s, "GET", "users/1")
	if !hasParam(get, "expand", "query") {
		t.Errorf("query param missing: %+v", get.Params)
	}
	if !hasParam(get, "Authorization", "header") {
		t.Errorf("header param missing: %+v", get.Params)
	}
	if get.RawURL != "https://api.example.com/users/1?expand=roles" {
		t.Errorf("RawURL = %q", get.RawURL)
	}

	post := findEP(t, s, "POST", "")
	if !hasParam(post, "body", "body") {
		t.Errorf("POST body marker missing: %+v", post.Params)
	}

	// The request with no url is skipped, not an endpoint.
	if s.Skipped == 0 {
		t.Errorf("expected the url-less request to be skipped")
	}
}

func TestParsePostmanStringURLObjectVariants(t *testing.T) {
	// host as a string, path as a string.
	col := `{"info":{"name":"x"},"item":[{"name":"r","request":{"method":"GET",
	  "url":{"protocol":"https","host":"h.example.net","path":"a/b"}}}]}`
	s, err := ParsePostman([]byte(col))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ep := findEP(t, s, "GET", "a/b")
	if ep.RawURL != "https://h.example.net/a/b" {
		t.Errorf("reconstructed url = %q", ep.RawURL)
	}
}

func TestParsePostmanNotACollection(t *testing.T) {
	if _, err := ParsePostman([]byte(`123`)); err == nil {
		t.Fatal("expected error for non-collection JSON")
	}
	if _, err := ParsePostman(nil); err == nil {
		t.Fatal("expected error for empty input")
	}
}
