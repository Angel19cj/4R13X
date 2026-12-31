package db

import (
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"
)

// vaultTestSecrets initializes at-rest sealing with the shared test key so vault
// rows this test seals stay mutually decryptable with the rest of the suite.
func vaultTestSecrets(t *testing.T, d *DB) {
	t.Helper()
	t.Setenv(secretKeyEnv, base64.StdEncoding.EncodeToString(testSecretKey))
	if err := d.InitSecrets(t.TempDir()); err != nil {
		t.Fatalf("InitSecrets: %v", err)
	}
}

func TestCredentialVaultRoundTrip(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	vaultTestSecrets(t, d)
	host := fmt.Sprintf("vault-%d.example.com", time.Now().UnixNano())

	c, err := d.PutVaultCredential(" "+host+" ", "admin", "s3cr3t!", "password", 99, "found via default creds")
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if c.Host != host || c.Username != "admin" || c.Kind != "password" || c.SourceTaskID != 99 {
		t.Fatalf("put echoed wrong fields: %+v", c)
	}

	// A second kind for the same user is a distinct row.
	if _, err := d.PutVaultCredential(host, "admin", "aad3b...:hash", "hash", 0, ""); err != nil {
		t.Fatalf("put hash: %v", err)
	}

	list, err := d.VaultCredentials(host)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list len=%d want 2: %+v", len(list), list)
	}
	var gotPassword bool
	for _, e := range list {
		if e.Kind == "password" {
			gotPassword = true
			if e.Secret != "s3cr3t!" {
				t.Fatalf("secret did not round-trip: %q", e.Secret)
			}
		}
	}
	if !gotPassword {
		t.Fatal("password entry missing from list")
	}

	// Upsert overwrites the same (host,user,kind).
	if _, err := d.PutVaultCredential(host, "admin", "newpass", "password", 0, ""); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if l, _ := d.VaultCredentials(host); len(l) != 2 {
		t.Fatalf("upsert must not add a row: len=%d", len(l))
	}

	// Delete one.
	if err := d.DeleteVaultCredential(c.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := d.DeleteVaultCredential(c.ID); err == nil {
		t.Fatal("second delete should error (not found)")
	}
}

func TestCredentialVaultValidation(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	vaultTestSecrets(t, d)
	if _, err := d.PutVaultCredential("", "u", "s", "password", 0, ""); !errors.Is(err, ErrVaultInvalid) {
		t.Fatalf("empty host should be ErrVaultInvalid, got %v", err)
	}
	if _, err := d.PutVaultCredential("h", "u", "s", "bogus", 0, ""); !errors.Is(err, ErrVaultInvalid) {
		t.Fatalf("bad kind should be ErrVaultInvalid, got %v", err)
	}
	// Empty kind defaults to password.
	if c, err := d.PutVaultCredential(fmt.Sprintf("vk-%d.example.com", time.Now().UnixNano()), "u", "s", "", 0, ""); err != nil || c.Kind != "password" {
		t.Fatalf("empty kind should default to password: c=%+v err=%v", c, err)
	}
}
