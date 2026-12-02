package db

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPool(ctx context.Context, databaseURL string, maxConns, minConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MinConns = minConns
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 10 * time.Minute
	cfg.HealthCheckPeriod = 30 * time.Second

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// WithTx executes fn inside a PostgreSQL transaction with automatic rollback on panic or error.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return WithTxRetry(ctx, pool, 3, fn)
}

// WithTxRetry executes fn inside a transaction and retries on serialization failures (40001) or deadlocks (40P01).
func WithTxRetry(ctx context.Context, pool *pgxpool.Pool, maxAttempts int, fn func(pgx.Tx) error) error {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err := runOnce(ctx, pool, fn)
		if err == nil {
			return nil
		}
		lastErr = err
		if !isRetryablePGError(err) || attempt == maxAttempts {
			return err
		}
		backoff := time.Duration(15*attempt+rand.Intn(25)) * time.Millisecond
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
	}
	return lastErr
}

func runOnce(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: pgx.ReadCommitted,
	})
	if err != nil {
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	return tx.Commit(ctx)
}

func isRetryablePGError(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

// NextDocumentNumber atomically allocates the next sequential document number within the active transaction.
func NextDocumentNumber(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, prefix string, width int) (string, error) {
	year := time.Now().UTC().Year()
	seqKey := fmt.Sprintf("%s-%d", prefix, year)
	var nextVal int64
	err := tx.QueryRow(ctx, `
		INSERT INTO document_sequences (organization_id, prefix, last_value)
		VALUES ($1, $2, 1)
		ON CONFLICT (organization_id, prefix)
		DO UPDATE SET last_value = document_sequences.last_value + 1
		RETURNING last_value
	`, orgID, seqKey).Scan(&nextVal)
	if err != nil {
		return "", fmt.Errorf("allocate document sequence %s: %w", seqKey, err)
	}
	return fmt.Sprintf("%s-%d-%0*d", prefix, year, width, nextVal), nil
}
