package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Plan #8: global target memory. A cross-task, per-host store of durable facts
// about a target (tech stack, WAF, open ports, observed rate limit, ...). It is
// global by design — keyed by host, not bound to a task — so later tasks and
// sibling workers can read what is already known instead of re-probing. Entries
// carry an optional TTL (expires_at); expired entries are filtered out of reads
// and reclaimed by PurgeExpiredTargetMemory.

// ErrTargetMemoryInvalid is returned for an empty host or key.
var ErrTargetMemoryInvalid = errors.New("target memory: host and key must be non-empty")

// TargetMemoryEntry is one remembered fact about a host.
type TargetMemoryEntry struct {
	ID           int64           `json:"id"`
	Host         string          `json:"host"`
	Key          string          `json:"key"`
	Value        json.RawMessage `json:"value"`
	SourceTaskID int64           `json:"source_task_id,omitempty"` // 0 when unknown
	Confidence   float64         `json:"confidence"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	ExpiresAt    *time.Time      `json:"expires_at,omitempty"` // nil = never expires
}

const targetMemoryCols = `id, host, mkey, value, source_task_id, confidence, created_at, updated_at, expires_at`

func scanTargetMemory(row interface{ Scan(...any) error }) (TargetMemoryEntry, error) {
	var e TargetMemoryEntry
	var srcTask sql.NullInt64
	var expires sql.NullTime
	if err := row.Scan(&e.ID, &e.Host, &e.Key, &e.Value, &srcTask, &e.Confidence, &e.CreatedAt, &e.UpdatedAt, &expires); err != nil {
		return TargetMemoryEntry{}, err
	}
	if srcTask.Valid {
		e.SourceTaskID = srcTask.Int64
	}
	if expires.Valid {
		t := expires.Time
		e.ExpiresAt = &t
	}
	return e, nil
}

// normalizeHost lowercases and trims a host so "Example.COM " and "example.com"
// share one memory row.
func normalizeHost(host string) string {
	return strings.ToLower(strings.TrimSpace(host))
}

// PutTargetMemory upserts one (host, key) fact. ttl > 0 sets expires_at to
// now()+ttl; ttl <= 0 stores it with no expiry. confidence is clamped to [0,1].
// sourceTaskID may be 0 when the caller is not a task. An existing (host, key)
// row is overwritten with the new value/confidence/expiry.
func (d *DB) PutTargetMemory(host, key string, value json.RawMessage, ttl time.Duration, sourceTaskID int64, confidence float64) (TargetMemoryEntry, error) {
	host = normalizeHost(host)
	key = strings.TrimSpace(key)
	if host == "" || key == "" {
		return TargetMemoryEntry{}, ErrTargetMemoryInvalid
	}
	if len(value) == 0 {
		value = json.RawMessage("null")
	}
	if confidence < 0 {
		confidence = 0
	} else if confidence > 1 {
		confidence = 1
	}
	var src sql.NullInt64
	if sourceTaskID > 0 {
		src = sql.NullInt64{Int64: sourceTaskID, Valid: true}
	}
	ttlSecs := 0.0
	if ttl > 0 {
		ttlSecs = ttl.Seconds()
	}
	row := d.QueryRow(`INSERT INTO target_memory (host, mkey, value, source_task_id, confidence, expires_at)
VALUES ($1, $2, $3, $4, $5, CASE WHEN $6 > 0 THEN NOW() + make_interval(secs => $6) ELSE NULL END)
ON CONFLICT (host, mkey) DO UPDATE SET
    value = EXCLUDED.value,
    source_task_id = EXCLUDED.source_task_id,
    confidence = EXCLUDED.confidence,
    expires_at = EXCLUDED.expires_at
RETURNING `+targetMemoryCols, host, key, value, src, confidence, ttlSecs)
	return scanTargetMemory(row)
}

// LookupTargetMemory returns the live (non-expired) fact for (host, key), or nil
// when there is none or it has expired.
func (d *DB) LookupTargetMemory(host, key string) (*TargetMemoryEntry, error) {
	host = normalizeHost(host)
	key = strings.TrimSpace(key)
	if host == "" || key == "" {
		return nil, ErrTargetMemoryInvalid
	}
	row := d.QueryRow(`SELECT `+targetMemoryCols+` FROM target_memory
WHERE host=$1 AND mkey=$2 AND (expires_at IS NULL OR expires_at > NOW())`, host, key)
	e, err := scanTargetMemory(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// ListTargetMemory returns all live (non-expired) facts for a host, ordered by key.
func (d *DB) ListTargetMemory(host string) ([]TargetMemoryEntry, error) {
	host = normalizeHost(host)
	if host == "" {
		return nil, ErrTargetMemoryInvalid
	}
	rows, err := d.Query(`SELECT `+targetMemoryCols+` FROM target_memory
WHERE host=$1 AND (expires_at IS NULL OR expires_at > NOW())
ORDER BY mkey`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TargetMemoryEntry
	for rows.Next() {
		e, err := scanTargetMemory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PurgeExpiredTargetMemory deletes every entry whose TTL has passed and returns
// how many rows it reclaimed. Safe to call periodically.
func (d *DB) PurgeExpiredTargetMemory() (int64, error) {
	res, err := d.Exec(`DELETE FROM target_memory WHERE expires_at IS NOT NULL AND expires_at <= NOW()`)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
