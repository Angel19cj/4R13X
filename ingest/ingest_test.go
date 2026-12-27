package ingest

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		data string
		want Kind
		ok   bool
	}{
		{"openapi3 json", `{"openapi":"3.0.0","paths":{}}`, KindOpenAPI, true},
		{"swagger2 yaml", "swagger: \"2.0\"\npaths: {}\n", KindOpenAPI, true},
		{"postman schema marker", `{"info":{"schema":"https://schema.getpostman.com/x"}}`, KindPostman, true},
		{"postman shape", `{"info":{"name":"x"},"item":[]}`, KindPostman, true},
		{"junk", `{"hello":"world"}`, "", false},
		{"empty", ``, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := Detect([]byte(c.data))
			if ok != c.ok || (ok && got != c.want) {
				t.Errorf("Detect = (%q, %v), want (%q, %v)", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestParseAutoDetect(t *testing.T) {
	s, err := Parse([]byte(openapi3JSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if s.Kind != KindOpenAPI {
		t.Errorf("kind = %q", s.Kind)
	}
	if _, err := Parse([]byte(`not a spec at all`)); err == nil {
		t.Error("expected error for unrecognized input")
	}
}
