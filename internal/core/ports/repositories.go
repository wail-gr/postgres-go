// Package ports defines the interfaces (ports) for the application.
// These are the contracts that adapters must implement.
package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/paymora/backend/internal/core/domain"
)

// UserRepository defines the interface for user persistence operations.
type UserRepository interface {
	// Create creates a new user and returns the created user with ID.
	Create(ctx context.Context, user *domain.User) (*domain.User, error)

	// GetByID retrieves a user by their UUID v7 ID.
	GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error)

	// GetByEmail retrieves a user by their email address.
	GetByEmail(ctx context.Context, email string) (*domain.User, error)

	// Update updates an existing user.
	Update(ctx context.Context, user *domain.User) error

	// UpdateStatus updates only the user's status.
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error
}

// AccountRepository defines the interface for account persistence operations.
type AccountRepository interface {
	// Create creates a new account.
	Create(ctx context.Context, account *domain.UserAccount) (*domain.UserAccount, error)

	// GetByID retrieves an account by ID.
	GetByID(ctx context.Context, id uuid.UUID) (*domain.UserAccount, error)

	// GetByUserID retrieves all accounts for a user.
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.UserAccount, error)

	// GetDefaultForUser retrieves the default account for a user.
	GetDefaultForUser(ctx context.Context, userID uuid.UUID) (*domain.UserAccount, error)

	// UpdateBalance atomically updates an account's balance.
	// This should be called within a durable transaction.
	UpdateBalance(ctx context.Context, id uuid.UUID, balance, available, pending int64) error
}

// TransactionRepository defines the interface for transaction persistence.
type TransactionRepository interface {
	// Create creates a new transaction with DURABLE commit (synchronous_commit=on).
	// This is critical for financial data integrity.
	Create(ctx context.Context, tx *domain.Transaction) (*domain.Transaction, error)

	// GetByID retrieves a transaction by ID.
	// Note: For partitioned table, created_at may be required for efficient lookup.
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Transaction, error)

	// GetByReferenceID retrieves a transaction by reference ID.
	GetByReferenceID(ctx context.Context, referenceID string) (*domain.Transaction, error)

	// GetByIdempotencyKey retrieves a transaction by idempotency key.
	GetByIdempotencyKey(ctx context.Context, key string) (*domain.Transaction, error)

	// UpdateStatus updates the status of a transaction.
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.TransactionStatus) error

	// ListByAccount retrieves transactions for an account with pagination.
	ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Transaction, error)
}

// AuditLogRepository defines the interface for audit log persistence.
type AuditLogRepository interface {
	// Create creates an audit log entry.
	// Uses async commit (default) for high throughput.
	Create(ctx context.Context, log *domain.AuditLog) error

	// CreateBatch creates multiple audit log entries in a single operation.
	CreateBatch(ctx context.Context, logs []*domain.AuditLog) error

	// Query retrieves audit logs matching the given criteria.
	Query(ctx context.Context, filter AuditLogFilter) ([]*domain.AuditLog, error)
}

// AuditLogFilter defines criteria for querying audit logs.
type AuditLogFilter struct {
	ActorID      *uuid.UUID
	ResourceType *string
	ResourceID   *uuid.UUID
	Action       *string
	FromTime     *string // ISO8601 format
	ToTime       *string // ISO8601 format
	Limit        int
	Offset       int
}

// SessionRepository defines the interface for session persistence.
type SessionRepository interface {
	// Create creates a new session.
	Create(ctx context.Context, session *domain.Session) (*domain.Session, error)

	// GetByTokenHash retrieves a session by token hash.
	GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error)

	// UpdateLastActive updates the last active timestamp.
	UpdateLastActive(ctx context.Context, id uuid.UUID) error

	// Revoke marks a session as revoked.
	Revoke(ctx context.Context, id uuid.UUID) error

	// RevokeAllForUser revokes all sessions for a user.
	RevokeAllForUser(ctx context.Context, userID uuid.UUID) error

	// CleanupExpired removes expired sessions.
	CleanupExpired(ctx context.Context) (int64, error)
}

// KYCRepository defines the interface for KYC verification persistence.
type KYCRepository interface {
	// Create creates a new KYC verification record.
	Create(ctx context.Context, kyc *domain.KYCVerification) (*domain.KYCVerification, error)

	// GetByID retrieves a KYC verification by ID.
	GetByID(ctx context.Context, id uuid.UUID) (*domain.KYCVerification, error)

	// GetByUserID retrieves all KYC verifications for a user.
	GetByUserID(ctx context.Context, userID uuid.UUID) ([]*domain.KYCVerification, error)

	// GetLatestForUser retrieves the most recent KYC verification for a user.
	GetLatestForUser(ctx context.Context, userID uuid.UUID) (*domain.KYCVerification, error)

	// UpdateStatus updates the status of a KYC verification.
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.KYCStatus, reason *string) error
}
