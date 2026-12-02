package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func HashPayload(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type IdempotencyResult struct {
	Found          bool
	ResponseStatus int
	ResponseBody   json.RawMessage
}

// AcquireIdempotencyTx serializes concurrent operations sharing an idempotency key and returns cached results if already executed.
func AcquireIdempotencyTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, opType, key, reqHash string) (IdempotencyResult, error) {
	if key == "" {
		return IdempotencyResult{}, nil
	}
	lockKey := orgID.String() + ":" + opType + ":" + key
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, lockKey); err != nil {
		return IdempotencyResult{}, err
	}

	var storedHash string
	var status int
	var body json.RawMessage
	err := tx.QueryRow(ctx, `
		SELECT request_hash, response_status, response_body
		FROM idempotency_records
		WHERE organization_id = $1 AND operation_type = $2 AND idempotency_key = $3
	`, orgID, opType, key).Scan(&storedHash, &status, &body)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IdempotencyResult{Found: false}, nil
		}
		return IdempotencyResult{}, err
	}

	if storedHash != reqHash {
		return IdempotencyResult{}, domain.NewConflictError(domain.CodeIdempotencyConflict, "idempotency key already used with a different request payload")
	}

	return IdempotencyResult{
		Found:          true,
		ResponseStatus: status,
		ResponseBody:   body,
	}, nil
}

func SaveIdempotencyTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, opType, key, reqHash string, status int, payload any) error {
	if key == "" {
		return nil
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO idempotency_records (organization_id, operation_type, idempotency_key, request_hash, response_status, response_body)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (organization_id, operation_type, idempotency_key) DO NOTHING
	`, orgID, opType, key, reqHash, status, body)
	return err
}
