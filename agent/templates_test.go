package agent

import (
	"encoding/json"
	"testing"
)

func TestLookupTemplateAliases(t *testing.T) {
	cases := map[string]string{
		"web-app":          "web-app",
		"Web App":          "web-app",
		"web_app":          "web-app",
		"webapp":           "web-app",
		"web application":  "web-app",
		"api":              "api",
		"REST":             "api",
		"graphql":          "api",
		"host":             "network-host",
		"network":          "network-host",
		"ad":               "ad",
		"active directory": "ad",
		"kerberos":         "ad",
		"recon":            "external-recon",
		"attack-surface":   "external-recon",
	}
	for in, want := range cases {
		tt, ok := lookupTemplate(in)
		if !ok {
			t.Errorf("lookupTemplate(%q): not found", in)
			continue
		}
		if tt.Name != want {
			t.Errorf("lookupTemplate(%q): got %q want %q", in, tt.Name, want)
		}
	}
}

func TestLookupTemplateUnknown(t *testing.T) {
	if _, ok := lookupTemplate("does-not-exist"); ok {
		t.Fatal("expected unknown template to miss")
	}
}

func TestTemplateNamesSorted(t *testing.T) {
	names := templateNames()
	if len(names) != len(builtinTemplates) {
		t.Fatalf("templateNames len=%d want %d", len(names), len(builtinTemplates))
	}
	for i := 1; i < len(names); i++ {
		if names[i-1] > names[i] {
			t.Fatalf("templateNames not sorted: %v", names)
		}
	}
}

func TestToIntentItemsCarriesPhaseAssetsPriority(t *testing.T) {
	tt, ok := lookupTemplate("web-app")
	if !ok {
		t.Fatal("web-app template missing")
	}
	assets := []json.RawMessage{json.RawMessage("7"), json.RawMessage("9")}
	items := tt.toIntentItems(assets, 0)
	if len(items) != len(tt.Intents) {
		t.Fatalf("items len=%d want %d", len(items), len(tt.Intents))
	}
	for i, it := range items {
		if it.Summary == "" {
			t.Errorf("item %d: empty summary", i)
		}
		if it.Phase == "" {
			t.Errorf("item %d: empty phase", i)
		}
		if len(it.AssetIDs) != len(assets) {
			t.Errorf("item %d: asset_ids not propagated (got %d)", i, len(it.AssetIDs))
		}
		if it.Priority != tt.Intents[i].Priority {
			t.Errorf("item %d: priority got %d want %d", i, it.Priority, tt.Intents[i].Priority)
		}
	}
}

func TestToIntentItemsPriorityBiasClamps(t *testing.T) {
	tt := builtinTemplates["network-host"]
	// +100 must clamp to 10, -100 must clamp to 0.
	for _, it := range tt.toIntentItems(nil, 100) {
		if it.Priority != 10 {
			t.Fatalf("positive bias did not clamp to 10: got %d", it.Priority)
		}
	}
	for _, it := range tt.toIntentItems(nil, -100) {
		if it.Priority != 0 {
			t.Fatalf("negative bias did not clamp to 0: got %d", it.Priority)
		}
	}
}

func TestBuiltinTemplatesWellFormed(t *testing.T) {
	validPhase := map[string]bool{"recon": true, "scan": true, "exploit": true, "postex": true, "report": true}
	for name, tt := range builtinTemplates {
		if tt.Name != name {
			t.Errorf("template key %q != Name %q", name, tt.Name)
		}
		if tt.Description == "" {
			t.Errorf("template %q: empty description", name)
		}
		if len(tt.Intents) == 0 {
			t.Errorf("template %q: no seed intents", name)
		}
		for i, seed := range tt.Intents {
			if seed.Summary == "" {
				t.Errorf("template %q seed %d: empty summary", name, i)
			}
			if !validPhase[seed.Phase] {
				t.Errorf("template %q seed %d: invalid phase %q", name, i, seed.Phase)
			}
			if seed.Priority < 0 || seed.Priority > 10 {
				t.Errorf("template %q seed %d: priority %d out of range", name, i, seed.Priority)
			}
		}
	}
}
