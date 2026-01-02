// Package durability provides helpers for managing transaction durability.
// In high-throughput systems, we use async commits by default for speed,
// but critical financial transactions require synchronous commits for ACID.
package durability

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TxFunc is a function that executes within a transaction.
type TxFunc func(tx pgx.Tx) error

// ExecuteInTx executes a function within a transaction with default durability.
// Uses async commit (synchronous_commit=off) which is the PostgreSQL default
// configured in postgresql.conf. This is faster but may lose up to 3 WAL
// segments (~48MB) of data on crash.
//
// Use this for:
// - Audit logs
// - Session updates
// - Non-critical metadata updates
func ExecuteInTx(ctx context.Context, pool *pgxpool.Pool, fn TxFunc) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Ensure rollback on panic or error
	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	tx = nil // Prevent rollback in defer
	return nil
}

// WithDurability executes a function within a DURABLE transaction.
// This sets synchronous_commit=on for this specific transaction only,
// ensuring that committed data survives a crash.
//
// Use this ONLY for:
// - Financial transactions (transfers, deposits, withdrawals)
// - Balance updates
// - Any operation where data loss is unacceptable
//
// Performance impact: ~2-5ms additional latency per commit
func WithDurability(ctx context.Context, pool *pgxpool.Pool, fn TxFunc) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("failed to begin durable transaction: %w", err)
	}

	// Ensure rollback on panic or error
	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	// Enable synchronous commit for this transaction ONLY
	// This overrides the global postgresql.conf setting (synchronous_commit=off)
	// SET LOCAL only affects the current transaction
	if _, err := tx.Exec(ctx, "SET LOCAL synchronous_commit = on"); err != nil {
		return fmt.Errorf("failed to enable synchronous commit: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit durable transaction: %w", err)
	}

	tx = nil // Prevent rollback in defer
	return nil
}

// WithDurabilityAndIsolation executes a durable transaction with custom isolation.
// Use for operations requiring both durability and specific isolation levels.
func WithDurabilityAndIsolation(ctx context.Context, pool *pgxpool.Pool, isoLevel pgx.TxIsoLevel, fn TxFunc) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel: isoLevel,
	})
	if err != nil {
		return fmt.Errorf("failed to begin durable transaction: %w", err)
	}

	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	// Enable synchronous commit
	if _, err := tx.Exec(ctx, "SET LOCAL synchronous_commit = on"); err != nil {
		return fmt.Errorf("failed to enable synchronous commit: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit durable transaction: %w", err)
	}

	tx = nil
	return nil
}

// ReadOnly executes a function within a read-only transaction.
// Optimized for reads with no durability concerns.
func ReadOnly(ctx context.Context, pool *pgxpool.Pool, fn TxFunc) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return fmt.Errorf("failed to begin read-only transaction: %w", err)
	}

	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := fn(tx); err != nil {
		return err
	}

	// Read-only transactions don't really need commit, but it's cleaner
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit read-only transaction: %w", err)
	}

	tx = nil
	return nil
}
