// Package http provides high-performance HTTP handlers for the PayMora API.
// Uses fasthttp with zero-allocation patterns for maximum throughput.
package http

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/paymora/backend/pkg/pool"
	"github.com/paymora/backend/pkg/uuidv7"
	"github.com/valyala/fasthttp"
)

// ============================================================================
// fasthttp Handlers (High Performance)
// ============================================================================

// FastHandlers contains all fasthttp handlers with their dependencies.
type FastHandlers struct {
	// Add dependencies here (repositories, services, etc.)
}

// NewFastHandlers creates a new FastHandlers instance.
func NewFastHandlers() *FastHandlers {
	return &FastHandlers{}
}

// RegisterRoutes registers all API routes with the fasthttp router.
func (h *FastHandlers) RegisterRoutes(r *Router) {
	r.GET("/api/v1/users", h.ListUsers)
	r.POST("/api/v1/users", h.CreateUser)
	r.POST("/api/v1/transactions", h.CreateTransaction)
}

// ListUsers handles GET /api/v1/users
func (h *FastHandlers) ListUsers(ctx *fasthttp.RequestCtx) {
	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"users":[{"id":"`)
	buf.WriteString(uuidv7.New().String())
	buf.WriteString(`","email":"user@example.com","status":"active"}]}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBody(buf.Bytes())
}

// CreateUser handles POST /api/v1/users
func (h *FastHandlers) CreateUser(ctx *fasthttp.RequestCtx) {
	id := uuidv7.New()

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"id":"`)
	buf.WriteString(id.String())
	buf.WriteString(`","email":"new@example.com","status":"pending_verification","created_at":"`)
	buf.WriteString(time.Now().UTC().Format(time.RFC3339))
	buf.WriteString(`"}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusCreated)
	ctx.SetBody(buf.Bytes())
}

// CreateTransaction handles POST /api/v1/transactions
func (h *FastHandlers) CreateTransaction(ctx *fasthttp.RequestCtx) {
	id := uuidv7.New()
	refID := "TXN-" + id.String()[:8]

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"id":"`)
	buf.WriteString(id.String())
	buf.WriteString(`","reference_id":"`)
	buf.WriteString(refID)
	buf.WriteString(`","status":"completed","amount":10000,"currency":"USD","created_at":"`)
	buf.WriteString(time.Now().UTC().Format(time.RFC3339))
	buf.WriteString(`"}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusCreated)
	ctx.SetBody(buf.Bytes())
}

// ============================================================================
// Legacy net/http Handlers (kept for compatibility)
// ============================================================================

// Handlers wraps FastHandlers for backwards compatibility.
type Handlers = FastHandlers

// NewHandlers creates handlers (alias for NewFastHandlers).
func NewHandlers() *Handlers {
	return NewFastHandlers()
}

// Response is a standard API response.
type Response struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Error   string `json:"error,omitempty"`
}

// WriteJSON writes a JSON response (legacy net/http).
func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("Failed to encode response: %v", err)
	}
}

// WriteSuccess writes a successful JSON response (legacy).
func WriteSuccess(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusOK, Response{Success: true, Data: data})
}

// WriteCreated writes a 201 Created response (legacy).
func WriteCreated(w http.ResponseWriter, data any) {
	WriteJSON(w, http.StatusCreated, Response{Success: true, Data: data})
}

// WriteError writes an error JSON response (legacy).
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, Response{Success: false, Error: message})
}

// WriteBadRequest writes a 400 Bad Request response (legacy).
func WriteBadRequest(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusBadRequest, message)
}

// WriteNotFound writes a 404 Not Found response (legacy).
func WriteNotFound(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusNotFound, message)
}

// WriteInternalError writes a 500 Internal Server Error response (legacy).
func WriteInternalError(w http.ResponseWriter, message string) {
	WriteError(w, http.StatusInternalServerError, message)
}

// DecodeJSON decodes a JSON request body (legacy).
func DecodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// ============================================================================
// Path parameter utilities
// ============================================================================

// ExtractPathParam extracts a parameter from the path.
func ExtractPathParam(path, prefix string) string {
	if len(path) > len(prefix) {
		return path[len(prefix):]
	}
	return ""
}

// ParseUUID parses a UUID from a string.
func ParseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
