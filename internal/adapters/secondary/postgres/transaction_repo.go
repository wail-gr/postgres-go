// Package postgres provides PostgreSQL repository implementations.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/paymora/backend/internal/core/domain"
	"github.com/paymora/backend/pkg/durability"
	"github.com/paymora/backend/pkg/uuidv7"
)

// ErrNotFound is returned when a requested entity is not found.
var ErrNotFound = errors.New("entity not found")

// ErrDuplicateKey is returned when a unique constraint is violated.
var ErrDuplicateKey = errors.New("duplicate key")

// TransactionRepository implements ports.TransactionRepository.
type TransactionRepository struct {
	pool *ConnectionPool
}

// NewTransactionRepository creates a new TransactionRepository.
func NewTransactionRepository(pool *ConnectionPool) *TransactionRepository {
	return &TransactionRepository{pool: pool}
}

// Create creates a new transaction with DURABLE commit.
// This is the ONLY repository method that uses synchronous commit
// because financial transactions cannot tolerate data loss.
func (r *TransactionRepository) Create(ctx context.Context, tx *domain.Transaction) (*domain.Transaction, error) {
	// Generate UUID v7 for time-ordered primary key
	tx.ID = uuidv7.New()
	tx.CreatedAt = time.Now().UTC()

	// Generate reference ID if not provided
	if tx.ReferenceID == "" {
		tx.ReferenceID = fmt.Sprintf("TXN-%s", tx.ID.String()[:8])
	}

	// Use DURABLE transaction for financial data
	err := durability.WithDurability(ctx, r.pool.Pool(), func(dbTx pgx.Tx) error {
		_, err := dbTx.Exec(ctx, `
			INSERT INTO transactions (
				id, reference_id, source_account_id, dest_account_id,
				transaction_type, amount, currency, fee, status,
				description, idempotency_key, metadata, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		`,
			tx.ID, tx.ReferenceID, tx.SourceAccountID, tx.DestAccountID,
			tx.TransactionType, tx.Amount, tx.Currency, tx.Fee, tx.Status,
			tx.Description, tx.IdempotencyKey, tx.Metadata, tx.CreatedAt,
		)
		return err
	})

	if err != nil {
		return nil, fmt.Errorf("failed to create transaction: %w", err)
	}

	return tx, nil
}

// GetByID retrieves a transaction by ID.
// Note: For optimal performance on partitioned table, include created_at hint.
func (r *TransactionRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Transaction, error) {
	tx := &domain.Transaction{}

	err := r.pool.QueryRow(ctx, `
		SELECT id, reference_id, source_account_id, dest_account_id,
			   transaction_type, amount, currency, fee, status,
			   description, idempotency_key, metadata, created_at, completed_at
		FROM transactions
		WHERE id = $1
	`, id).Scan(
		&tx.ID, &tx.ReferenceID, &tx.SourceAccountID, &tx.DestAccountID,
		&tx.TransactionType, &tx.Amount, &tx.Currency, &tx.Fee, &tx.Status,
		&tx.Description, &tx.IdempotencyKey, &tx.Metadata, &tx.CreatedAt, &tx.CompletedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get transaction: %w", err)
	}

	return tx, nil
}

// GetByReferenceID retrieves a transaction by reference ID.
func (r *TransactionRepository) GetByReferenceID(ctx context.Context, referenceID string) (*domain.Transaction, error) {
	tx := &domain.Transaction{}

	err := r.pool.QueryRow(ctx, `
		SELECT id, reference_id, source_account_id, dest_account_id,
			   transaction_type, amount, currency, fee, status,
			   description, idempotency_key, metadata, created_at, completed_at
		FROM transactions
		WHERE reference_id = $1
	`, referenceID).Scan(
		&tx.ID, &tx.ReferenceID, &tx.SourceAccountID, &tx.DestAccountID,
		&tx.TransactionType, &tx.Amount, &tx.Currency, &tx.Fee, &tx.Status,
		&tx.Description, &tx.IdempotencyKey, &tx.Metadata, &tx.CreatedAt, &tx.CompletedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get transaction by reference: %w", err)
	}

	return tx, nil
}

// GetByIdempotencyKey retrieves a transaction by idempotency key.
func (r *TransactionRepository) GetByIdempotencyKey(ctx context.Context, key string) (*domain.Transaction, error) {
	tx := &domain.Transaction{}

	err := r.pool.QueryRow(ctx, `
		SELECT id, reference_id, source_account_id, dest_account_id,
			   transaction_type, amount, currency, fee, status,
			   description, idempotency_key, metadata, created_at, completed_at
		FROM transactions
		WHERE idempotency_key = $1
	`, key).Scan(
		&tx.ID, &tx.ReferenceID, &tx.SourceAccountID, &tx.DestAccountID,
		&tx.TransactionType, &tx.Amount, &tx.Currency, &tx.Fee, &tx.Status,
		&tx.Description, &tx.IdempotencyKey, &tx.Metadata, &tx.CreatedAt, &tx.CompletedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get transaction by idempotency key: %w", err)
	}

	return tx, nil
}

// UpdateStatus updates the status of a transaction with DURABLE commit.
func (r *TransactionRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.TransactionStatus) error {
	err := durability.WithDurability(ctx, r.pool.Pool(), func(tx pgx.Tx) error {
		var completedAt *time.Time
		if status == domain.TransactionStatusCompleted {
			now := time.Now().UTC()
			completedAt = &now
		}

		result, err := tx.Exec(ctx, `
			UPDATE transactions
			SET status = $2, completed_at = $3
			WHERE id = $1
		`, id, status, completedAt)

		if err != nil {
			return err
		}

		if result.RowsAffected() == 0 {
			return ErrNotFound
		}

		return nil
	})

	return err
}

// ListByAccount retrieves transactions for an account with pagination.
func (r *TransactionRepository) ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Transaction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, reference_id, source_account_id, dest_account_id,
			   transaction_type, amount, currency, fee, status,
			   description, idempotency_key, metadata, created_at, completed_at
		FROM transactions
		WHERE source_account_id = $1 OR dest_account_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, accountID, limit, offset)

	if err != nil {
		return nil, fmt.Errorf("failed to list transactions: %w", err)
	}
	defer rows.Close()

	var transactions []*domain.Transaction
	for rows.Next() {
		tx := &domain.Transaction{}
		err := rows.Scan(
			&tx.ID, &tx.ReferenceID, &tx.SourceAccountID, &tx.DestAccountID,
			&tx.TransactionType, &tx.Amount, &tx.Currency, &tx.Fee, &tx.Status,
			&tx.Description, &tx.IdempotencyKey, &tx.Metadata, &tx.CreatedAt, &tx.CompletedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan transaction: %w", err)
		}
		transactions = append(transactions, tx)
	}

	return transactions, nil
}
