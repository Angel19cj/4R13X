package db

import (
	"errors"
	"fmt"
	"strings"
)

// Plan #10: global credential vault. A cross-task store of credentials usable
// against a host, so a secret recovered in one task is reusable in a later task
// against the same host. The secret is sealed at rest (colVaultSecret). This
// complements task_credentials (the per-task user-declared account list); the
// vault is global and keyed by host.

// ErrVaultInvalid is returned for an empty host or an unknown kind.
var ErrVaultInvalid = errors.New("credential vault: host is required and kind must be one of password/hash/token/key")

// vaultKinds is the closed set of credential kinds.
var vaultKinds = map[string]bool{"password": true, "hash": true, "token": true, "key": true}

// VaultCredential is one stored credential. Secret is in clear on the struct
// (sealed only at rest), so a handler must never echo it to an untrusted sink.
type VaultCredential struct {
	ID           int64  `json:"id"`
	Host         string `json:"host"`
	Username     string `json:"username"`
	Secret       string `json:"secret"`
	Kind         string `json:"kind"`
	SourceTaskID int64  `json:"source_task_id,omitempty"`
	Note         string `json:"note,omitempty"`
}

// PutVaultCredential upserts a credential for (host, username, kind). The secret
// is sealed before storage. kind defaults to "password". An existing row for the
// same (host, username, kind) is overwritten.
func (d *DB) PutVaultCredential(host, username, secret, kind string, sourceTaskID int64, note string) (VaultCredential, error) {
	host = normalizeHost(host)
	username = strings.TrimSpace(username)
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "password"
	}
	if host == "" || !vaultKinds[kind] {
		return VaultCredential{}, ErrVaultInvalid
	}
	sealed, err := sealSecret(colVaultSecret, secret)
	if err != nil {
		return VaultCredential{}, err
	}
	var src any
	if sourceTaskID > 0 {
		src = sourceTaskID
	}
	var c VaultCredential
	var srcOut *int64
	err = d.QueryRow(`INSERT INTO credential_vault (host, username, secret, kind, source_task_id, note)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (host, username, kind) DO UPDATE SET
    secret = EXCLUDED.secret,
    source_task_id = EXCLUDED.source_task_id,
    note = CASE WHEN EXCLUDED.note = '' THEN credential_vault.note ELSE EXCLUDED.note END,
    updated_at = now()
RETURNING id, host, username, kind, source_task_id, note`,
		host, username, sealed, kind, src, strings.TrimSpace(note)).
		Scan(&c.ID, &c.Host, &c.Username, &c.Kind, &srcOut, &c.Note)
	if err != nil {
		return VaultCredential{}, err
	}
	if srcOut != nil {
		c.SourceTaskID = *srcOut
	}
	c.Secret = secret // return the cleartext the caller passed in
	return c, nil
}

// VaultCredentials lists all credentials stored for a host (secrets decrypted),
// oldest first.
func (d *DB) VaultCredentials(host string) ([]VaultCredential, error) {
	host = normalizeHost(host)
	if host == "" {
		return nil, ErrVaultInvalid
	}
	rows, err := d.Query(`SELECT id, host, username, secret, kind, source_task_id, note
FROM credential_vault WHERE host=$1 ORDER BY id`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VaultCredential
	for rows.Next() {
		var c VaultCredential
		var srcOut *int64
		if err := rows.Scan(&c.ID, &c.Host, &c.Username, &c.Secret, &c.Kind, &srcOut, &c.Note); err != nil {
			return nil, err
		}
		if c.Secret, err = openSecret(colVaultSecret, c.Secret); err != nil {
			return nil, fmt.Errorf("credential vault: open secret for id %d: %w", c.ID, err)
		}
		if srcOut != nil {
			c.SourceTaskID = *srcOut
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteVaultCredential removes one vault entry by id.
func (d *DB) DeleteVaultCredential(id int64) error {
	tag, err := d.Exec(`DELETE FROM credential_vault WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := tag.RowsAffected(); n == 0 {
		return errors.New("credential vault: entry not found")
	}
	return nil
}
