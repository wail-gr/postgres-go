// Package domain contains the core business entities for PayMora.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// User represents a user in the system.
type User struct {
	ID           uuid.UUID         `json:"id"`
	Email        string            `json:"email"`
	Phone        *string           `json:"phone,omitempty"`
	PasswordHash string            `json:"-"`
	FirstName    *string           `json:"first_name,omitempty"`
	LastName     *string           `json:"last_name,omitempty"`
	Status       UserStatus        `json:"status"`
	Role         UserRole          `json:"role"`
	Metadata     map[string]any    `json:"metadata,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// UserStatus represents the possible states of a user account.
type UserStatus string

const (
	UserStatusPendingVerification UserStatus = "pending_verification"
	UserStatusActive              UserStatus = "active"
	UserStatusSuspended           UserStatus = "suspended"
	UserStatusClosed              UserStatus = "closed"
)

// UserRole represents the role/permissions level of a user.
type UserRole string

const (
	UserRoleUser     UserRole = "user"
	UserRoleMerchant UserRole = "merchant"
	UserRoleAdmin    UserRole = "admin"
	UserRoleSupport  UserRole = "support"
)

// KYCVerification represents a KYC verification record.
type KYCVerification struct {
	ID               uuid.UUID      `json:"id"`
	UserID           uuid.UUID      `json:"user_id"`
	VerificationType string         `json:"verification_type"`
	Status           KYCStatus      `json:"status"`
	DocumentType     *string        `json:"document_type,omitempty"`
	DocumentNumber   *string        `json:"document_number,omitempty"`
	DocumentCountry  *string        `json:"document_country,omitempty"`
	VerifiedAt       *time.Time     `json:"verified_at,omitempty"`
	ExpiresAt        *time.Time     `json:"expires_at,omitempty"`
	RejectionReason  *string        `json:"rejection_reason,omitempty"`
	RiskScore        *int16         `json:"risk_score,omitempty"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
}

// KYCStatus represents the status of a KYC verification.
type KYCStatus string

const (
	KYCStatusPending  KYCStatus = "pending"
	KYCStatusInReview KYCStatus = "in_review"
	KYCStatusApproved KYCStatus = "approved"
	KYCStatusRejected KYCStatus = "rejected"
	KYCStatusExpired  KYCStatus = "expired"
)

// UserAccount represents a financial account belonging to a user.
type UserAccount struct {
	ID          uuid.UUID      `json:"id"`
	UserID      uuid.UUID      `json:"user_id"`
	AccountType AccountType    `json:"account_type"`
	Currency    string         `json:"currency"`
	Balance     int64          `json:"balance"`     // In smallest currency unit (cents)
	Available   int64          `json:"available"`   // Available for transactions
	Pending     int64          `json:"pending"`     // Pending transactions
	Status      AccountStatus  `json:"status"`
	IsDefault   bool           `json:"is_default"`
	Metadata    map[string]any `json:"metadata,omitempty"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// AccountType represents the type of account.
type AccountType string

const (
	AccountTypeMain     AccountType = "main"
	AccountTypeSavings  AccountType = "savings"
	AccountTypeBusiness AccountType = "business"
	AccountTypeEscrow   AccountType = "escrow"
)

// AccountStatus represents the status of an account.
type AccountStatus string

const (
	AccountStatusActive AccountStatus = "active"
	AccountStatusFrozen AccountStatus = "frozen"
	AccountStatusClosed AccountStatus = "closed"
)
