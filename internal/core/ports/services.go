// Package ports defines the interfaces (ports) for the application.
package ports

import (
	"context"

	"github.com/google/uuid"
	"github.com/paymora/backend/internal/core/domain"
)

// UserService defines the interface for user business logic.
type UserService interface {
	// Register creates a new user with initial verification status.
	Register(ctx context.Context, email, password string, firstName, lastName *string) (*domain.User, error)

	// Authenticate validates credentials and returns a session.
	Authenticate(ctx context.Context, email, password, ipAddress, userAgent string) (*domain.Session, error)

	// GetProfile retrieves a user's profile.
	GetProfile(ctx context.Context, userID uuid.UUID) (*domain.User, error)

	// UpdateProfile updates a user's profile information.
	UpdateProfile(ctx context.Context, userID uuid.UUID, updates map[string]any) error
}

// TransactionService defines the interface for transaction business logic.
type TransactionService interface {
	// Transfer executes a transfer between two accounts.
	// This uses durable commits for ACID compliance.
	Transfer(ctx context.Context, req domain.TransactionRequest) (*domain.Transaction, error)

	// Deposit adds funds to an account.
	Deposit(ctx context.Context, accountID uuid.UUID, amount int64, currency string) (*domain.Transaction, error)

	// Withdraw removes funds from an account.
	Withdraw(ctx context.Context, accountID uuid.UUID, amount int64, currency string) (*domain.Transaction, error)

	// GetTransaction retrieves a transaction by ID.
	GetTransaction(ctx context.Context, txID uuid.UUID) (*domain.Transaction, error)

	// ListTransactions retrieves transactions for an account.
	ListTransactions(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*domain.Transaction, error)
}

// AuditService defines the interface for audit logging.
type AuditService interface {
	// Log creates an audit log entry asynchronously.
	Log(ctx context.Context, actorID *uuid.UUID, actorType domain.ActorType, action, resourceType string, resourceID *uuid.UUID, oldValues, newValues map[string]any)

	// Query retrieves audit logs matching criteria.
	Query(ctx context.Context, filter AuditLogFilter) ([]*domain.AuditLog, error)
}

// SessionService defines the interface for session management.
type SessionService interface {
	// Create creates a new session for a user.
	Create(ctx context.Context, userID uuid.UUID, ipAddress, userAgent string) (*domain.Session, string, error)

	// Validate validates a session token and returns the session.
	Validate(ctx context.Context, token string) (*domain.Session, error)

	// Refresh refreshes a session using a refresh token.
	Refresh(ctx context.Context, refreshToken string) (*domain.Session, string, error)

	// Revoke revokes a session.
	Revoke(ctx context.Context, sessionID uuid.UUID) error

	// RevokeAll revokes all sessions for a user.
	RevokeAll(ctx context.Context, userID uuid.UUID) error
}
