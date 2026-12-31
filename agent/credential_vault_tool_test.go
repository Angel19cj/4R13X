package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestVaultToolsRoundTripPG(t *testing.T) {
	d := testDB(t)
	t.Cleanup(func() { _ = d.Close() })
	// The vault seals secrets at rest. Use the suite's shared test key so sealed
	// rows stay mutually decryptable across the whole package run.
	t.Setenv("ARTEX_SECRET_KEY", base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatalf("InitSecrets: %v", err)
	}
	ts := &ToolSet{worker: "worker", taskID: 55}
	ts.SetAssetStore(d.Assets(), d.Companies())

	host := fmt.Sprintf("vaulttool-%d.example.com", time.Now().UnixNano())
	raw, _ := json.Marshal(map[string]any{
		"host": host, "username": "root", "secret": "toor", "kind": "password", "note": "default creds",
	})
	if _, err := ts.vaultStoreCredential().Call(context.Background(), raw, nil); err != nil {
		t.Fatalf("store call: %v", err)
	}

	rawL, _ := json.Marshal(map[string]any{"host": host})
	res, err := ts.vaultLookupCredentials().Call(context.Background(), rawL, nil)
	if err != nil {
		t.Fatalf("lookup call: %v", err)
	}
	var out struct {
		Count       int `json:"count"`
		Credentials []struct {
			Username, Secret, Kind string
			SourceTaskID           int64 `json:"source_task_id"`
		} `json:"credentials"`
	}
	if err := json.Unmarshal([]byte(res.Flatten()), &out); err != nil {
		t.Fatalf("lookup result not JSON: %v (%s)", err, res.Flatten())
	}
	if out.Count != 1 || out.Credentials[0].Secret != "toor" || out.Credentials[0].SourceTaskID != 55 {
		t.Fatalf("vault round-trip wrong: %+v", out)
	}
}
