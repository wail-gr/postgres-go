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

// UserRepository implements ports.UserRepository.
type UserRepository struct {
	pool *ConnectionPool
}

// NewUserRepository creates a new UserRepository.
func NewUserRepository(pool *ConnectionPool) *UserRepository {
	return &UserRepository{pool: pool}
}

// Create creates a new user.
// Uses default async commit for speed - user creation is idempotent.
func (r *UserRepository) Create(ctx context.Context, user *domain.User) (*domain.User, error) {
	user.ID = uuidv7.New()
	user.CreatedAt = time.Now().UTC()
	user.UpdatedAt = user.CreatedAt

	err := durability.ExecuteInTx(ctx, r.pool.Pool(), func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO users (
				id, email, phone, password_hash, first_name, last_name,
				status, role, metadata, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`,
			user.ID, user.Email, user.Phone, user.PasswordHash,
			user.FirstName, user.LastName, user.Status, user.Role,
			user.Metadata, user.CreatedAt, user.UpdatedAt,
		)
		return err
	})

	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return user, nil
}

// GetByID retrieves a user by ID.
func (r *UserRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	user := &domain.User{}

	err := r.pool.QueryRow(ctx, `
		SELECT id, email, phone, password_hash, first_name, last_name,
			   status, role, metadata, created_at, updated_at
		FROM users
		WHERE id = $1
	`, id).Scan(
		&user.ID, &user.Email, &user.Phone, &user.PasswordHash,
		&user.FirstName, &user.LastName, &user.Status, &user.Role,
		&user.Metadata, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	return user, nil
}

// GetByEmail retrieves a user by email.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	user := &domain.User{}

	err := r.pool.QueryRow(ctx, `
		SELECT id, email, phone, password_hash, first_name, last_name,
			   status, role, metadata, created_at, updated_at
		FROM users
		WHERE email = $1
	`, email).Scan(
		&user.ID, &user.Email, &user.Phone, &user.PasswordHash,
		&user.FirstName, &user.LastName, &user.Status, &user.Role,
		&user.Metadata, &user.CreatedAt, &user.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("failed to get user by email: %w", err)
	}

	return user, nil
}

// Update updates an existing user.
func (r *UserRepository) Update(ctx context.Context, user *domain.User) error {
	user.UpdatedAt = time.Now().UTC()

	result, err := r.pool.pool.Exec(ctx, `
		UPDATE users
		SET email = $2, phone = $3, first_name = $4, last_name = $5,
			status = $6, role = $7, metadata = $8, updated_at = $9
		WHERE id = $1
	`,
		user.ID, user.Email, user.Phone, user.FirstName, user.LastName,
		user.Status, user.Role, user.Metadata, user.UpdatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// UpdateStatus updates only the user's status.
func (r *UserRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.UserStatus) error {
	result, err := r.pool.pool.Exec(ctx, `
		UPDATE users
		SET status = $2, updated_at = $3
		WHERE id = $1
	`, id, status, time.Now().UTC())

	if err != nil {
		return fmt.Errorf("failed to update user status: %w", err)
	}

	if result.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

// AuditLogRepository implements ports.AuditLogRepository.
// Uses async commit (default) for high throughput - audit logs are append-only.
type AuditLogRepository struct {
	pool *ConnectionPool
}

// NewAuditLogRepository creates a new AuditLogRepository.
func NewAuditLogRepository(pool *ConnectionPool) *AuditLogRepository {
	return &AuditLogRepository{pool: pool}
}

// Create creates an audit log entry with ASYNC commit for speed.
func (r *AuditLogRepository) Create(ctx context.Context, log *domain.AuditLog) error {
	log.ID = uuidv7.New()
	log.CreatedAt = time.Now().UTC()

	// Use default async commit - audit logs can tolerate minor loss
	_, err := r.pool.pool.Exec(ctx, `
		INSERT INTO audit_logs (
			id, actor_id, actor_type, action, resource_type, resource_id,
			ip_address, user_agent, old_values, new_values, metadata, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`,
		log.ID, log.ActorID, log.ActorType, log.Action, log.ResourceType, log.ResourceID,
		log.IPAddress, log.UserAgent, log.OldValues, log.NewValues, log.Metadata, log.CreatedAt,
	)

	if err != nil {
		return fmt.Errorf("failed to create audit log: %w", err)
	}

	return nil
}

// CreateBatch creates multiple audit log entries efficiently.
func (r *AuditLogRepository) CreateBatch(ctx context.Context, logs []*domain.AuditLog) error {
	if len(logs) == 0 {
		return nil
	}

	batch := &pgx.Batch{}
	now := time.Now().UTC()

	for _, log := range logs {
		log.ID = uuidv7.New()
		log.CreatedAt = now

		batch.Queue(`
			INSERT INTO audit_logs (
				id, actor_id, actor_type, action, resource_type, resource_id,
				ip_address, user_agent, old_values, new_values, metadata, created_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		`,
			log.ID, log.ActorID, log.ActorType, log.Action, log.ResourceType, log.ResourceID,
			log.IPAddress, log.UserAgent, log.OldValues, log.NewValues, log.Metadata, log.CreatedAt,
		)
	}

	results := r.pool.pool.SendBatch(ctx, batch)
	defer results.Close()

	for range logs {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("failed to create audit log batch: %w", err)
		}
	}

	return nil
}
