// Package domain contains the core business entities for PayMora.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// Transaction represents a financial transaction.
type Transaction struct {
	ID              uuid.UUID         `json:"id"`
	ReferenceID     string            `json:"reference_id"`
	SourceAccountID *uuid.UUID        `json:"source_account_id,omitempty"`
	DestAccountID   *uuid.UUID        `json:"dest_account_id,omitempty"`
	TransactionType TransactionType   `json:"transaction_type"`
	Amount          int64             `json:"amount"`   // In smallest currency unit
	Currency        string            `json:"currency"`
	Fee             int64             `json:"fee"`
	Status          TransactionStatus `json:"status"`
	Description     *string           `json:"description,omitempty"`
	IdempotencyKey  *string           `json:"idempotency_key,omitempty"`
	Metadata        map[string]any    `json:"metadata,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	CompletedAt     *time.Time        `json:"completed_at,omitempty"`
}

// TransactionType represents the type of transaction.
type TransactionType string

const (
	TransactionTypeDeposit    TransactionType = "deposit"
	TransactionTypeWithdrawal TransactionType = "withdrawal"
	TransactionTypeTransfer   TransactionType = "transfer"
	TransactionTypePayment    TransactionType = "payment"
	TransactionTypeRefund     TransactionType = "refund"
	TransactionTypeFee        TransactionType = "fee"
	TransactionTypeAdjustment TransactionType = "adjustment"
)

// TransactionStatus represents the status of a transaction.
type TransactionStatus string

const (
	TransactionStatusPending    TransactionStatus = "pending"
	TransactionStatusProcessing TransactionStatus = "processing"
	TransactionStatusCompleted  TransactionStatus = "completed"
	TransactionStatusFailed     TransactionStatus = "failed"
	TransactionStatusReversed   TransactionStatus = "reversed"
)

// TransactionRequest represents a request to create a transaction.
type TransactionRequest struct {
	SourceAccountID *uuid.UUID      `json:"source_account_id,omitempty"`
	DestAccountID   *uuid.UUID      `json:"dest_account_id,omitempty"`
	TransactionType TransactionType `json:"transaction_type"`
	Amount          int64           `json:"amount"`
	Currency        string          `json:"currency"`
	Description     *string         `json:"description,omitempty"`
	IdempotencyKey  *string         `json:"idempotency_key,omitempty"`
	Metadata        map[string]any  `json:"metadata,omitempty"`
}
