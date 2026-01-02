// Package domain contains the core business entities for PayMora.
package domain

import (
	"net"
	"time"

	"github.com/google/uuid"
)

// AuditLog represents an audit log entry.
type AuditLog struct {
	ID           uuid.UUID      `json:"id"`
	ActorID      *uuid.UUID     `json:"actor_id,omitempty"`
	ActorType    ActorType      `json:"actor_type"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   *uuid.UUID     `json:"resource_id,omitempty"`
	IPAddress    net.IP         `json:"ip_address,omitempty"`
	UserAgent    *string        `json:"user_agent,omitempty"`
	OldValues    map[string]any `json:"old_values,omitempty"`
	NewValues    map[string]any `json:"new_values,omitempty"`
	Metadata     map[string]any `json:"metadata,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
}

// ActorType represents who performed an action.
type ActorType string

const (
	ActorTypeUser   ActorType = "user"
	ActorTypeSystem ActorType = "system"
	ActorTypeAdmin  ActorType = "admin"
	ActorTypeAPI    ActorType = "api"
)

// Session represents a user session.
type Session struct {
	ID             uuid.UUID      `json:"id"`
	UserID         uuid.UUID      `json:"user_id"`
	TokenHash      string         `json:"-"`
	RefreshHash    *string        `json:"-"`
	IPAddress      net.IP         `json:"ip_address,omitempty"`
	UserAgent      *string        `json:"user_agent,omitempty"`
	DeviceID       *string        `json:"device_id,omitempty"`
	ExpiresAt      time.Time      `json:"expires_at"`
	RefreshExpires *time.Time     `json:"refresh_expires,omitempty"`
	LastActiveAt   time.Time      `json:"last_active_at"`
	Revoked        bool           `json:"revoked"`
	RevokedAt      *time.Time     `json:"revoked_at,omitempty"`
	Metadata       map[string]any `json:"metadata,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
}

// IsValid checks if the session is still valid.
func (s *Session) IsValid() bool {
	return !s.Revoked && s.ExpiresAt.After(time.Now())
}

// IsRefreshable checks if the session can still be refreshed.
func (s *Session) IsRefreshable() bool {
	if s.Revoked || s.RefreshExpires == nil {
		return false
	}
	return s.RefreshExpires.After(time.Now())
}
