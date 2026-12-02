package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"uuid"

	"github.com/mahendraizza/go-service-starter/internal/platform/db"
)

type Record struct {
	Fingerprint string
	State       string
	Status      int
	Headers     map[string]string
	Body        []byte
	ExpiresAt   time.Time
}

type Store struct {
	pool *pgxpool.Pool
	ttl  time.Duration
}

func NewStore(pool *pgxpool.Pool, ttl time.Duration) *Store {
	return &Store{pool: pool, ttl: ttl}
}

// Claim mencoba mengklaim key. Jika tidak diklaim, Record berisi state
// sebelumnya (in_flight atau completed).
func (s *Store) Claim(ctx context.Context, tenantID uuid.UUID, key, fingerprint string) (bool, *Record, error) {
	q := db.Querier(ctx, s.pool)
	tenant := pgtype.UUID{Bytes: [16]byte(tenantID), Valid: true}

	for attempt := 0; attempt < 2; attempt++ {
		var one int
		err := q.QueryRow(ctx, `
			INSERT INTO platform.idempotency_keys
				(tenant_id, idempotency_key, request_fingerprint, state, expires_at)
			VALUES ($1, $2, $3, 'in_flight', $4)
			ON CONFLICT (tenant_id, idempotency_key) DO NOTHING
			RETURNING 1
		`, tenant, key, fingerprint, time.Now().Add(s.ttl)).Scan(&one)
		if err == nil {
			return true, nil, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return false, nil, fmt.Errorf("claim idempotency key: %w", err)
		}

		var (
			rec     Record
			headers []byte
			status  pgtype.Int4
			expires time.Time
		)
		err = q.QueryRow(ctx, `
			SELECT request_fingerprint, state, response_status, response_headers, response_body, expires_at
			FROM platform.idempotency_keys
			WHERE tenant_id = $1 AND idempotency_key = $2
			FOR UPDATE
		`, tenant, key).Scan(&rec.Fingerprint, &rec.State, &status, &headers, &rec.Body, &expires)
		if err != nil {
			return false, nil, fmt.Errorf("load idempotency key: %w", err)
		}

		if expires.Before(time.Now()) {
			if _, err := q.Exec(ctx, `
				DELETE FROM platform.idempotency_keys
				WHERE tenant_id = $1 AND idempotency_key = $2 AND expires_at < now()
			`, tenant, key); err != nil {
				return false, nil, fmt.Errorf("delete expired idempotency key: %w", err)
			}
			continue
		}

		rec.Status = int(status.Int32)
		rec.ExpiresAt = expires
		if len(headers) > 0 {
			if err := jsonv2.Unmarshal(headers, &rec.Headers); err != nil {
				return false, nil, fmt.Errorf("decode idempotency headers: %w", err)
			}
		}
		return false, &rec, nil
	}
	return false, nil, fmt.Errorf("idempotency claim retry exhausted")
}

func (s *Store) Complete(ctx context.Context, tenantID uuid.UUID, key string, status int, headers map[string]string, body []byte) error {
	headerJSON, err := jsonv2.Marshal(headers)
	if err != nil {
		return fmt.Errorf("encode idempotency headers: %w", err)
	}
	q := db.Querier(ctx, s.pool)
	_, err = q.Exec(ctx, `
		UPDATE platform.idempotency_keys
		SET state = 'completed',
		    response_status = $3,
		    response_headers = $4::jsonb,
		    response_body = $5,
		    updated_at = now()
		WHERE tenant_id = $1 AND idempotency_key = $2
	`, pgtype.UUID{Bytes: [16]byte(tenantID), Valid: true}, key, status, headerJSON, body)
	if err != nil {
		return fmt.Errorf("complete idempotency key: %w", err)
	}
	return nil
}

// Fingerprint menghitung hash dari method, path, dan body yang dikanonikalisasi.
func Fingerprint(method, path string, body []byte) string {
	canonical := body
	if len(body) > 0 {
		val := jsontext.Value(bytes.Clone(body))
		if val.Canonicalize(jsontext.CanonicalizeRawInts(false)) == nil {
			canonical = []byte(val)
		}
	}
	sum := sha256.Sum256([]byte(method + "\n" + path + "\n" + string(canonical)))
	return hex.EncodeToString(sum[:])
}
