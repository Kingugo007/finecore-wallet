package wallet

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// pgUniqueViolation is the PostgreSQL SQLSTATE for a unique-constraint breach.
const pgUniqueViolation = "23505"

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation
}

type storedResponse struct {
	RequestHash string
	Status      int
	Body        json.RawMessage
}

// findIdempotent looks up a prior result for (operation, key). (nil, nil) when unseen.
func findIdempotent(ctx context.Context, q querier, op Operation, key string) (*storedResponse, error) {
	var sr storedResponse
	err := q.QueryRowContext(ctx,
		`SELECT request_hash, response_status, response_body
		   FROM idempotency_keys
		  WHERE operation = $1 AND idempotency_key = $2`,
		string(op), key,
	).Scan(&sr.RequestHash, &sr.Status, &sr.Body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &sr, nil
}

// findRecentDuplicate returns when a DIFFERENT idempotency key with the SAME
// payload fingerprint was recorded for this wallet+operation since `since`.
// This is the duplicate-suppression window — a heuristic, not a guarantee.
func findRecentDuplicate(ctx context.Context, q querier, op Operation, walletID, fingerprint, excludeKey string, since time.Time) (at time.Time, found bool, err error) {
	err = q.QueryRowContext(ctx,
		`SELECT created_at
		   FROM idempotency_keys
		  WHERE wallet_id = $1 AND operation = $2
		    AND payload_fingerprint = $3
		    AND idempotency_key <> $4
		    AND created_at > $5
		  ORDER BY created_at DESC
		  LIMIT 1`,
		walletID, string(op), fingerprint, excludeKey, since,
	).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return at, true, nil
}

// saveIdempotent persists the result keyed by (operation, key), recording the
// payload fingerprint so future duplicate-window checks can find it.
func saveIdempotent(ctx context.Context, q querier, op Operation, key, walletID, reqHash, fingerprint string, status int, body []byte) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO idempotency_keys
		    (operation, idempotency_key, wallet_id, request_hash, payload_fingerprint, response_status, response_body)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		string(op), key, walletID, reqHash, fingerprint, status, body,
	)
	return err
}