// Package pool provides high-performance object pooling to eliminate GC pressure.
// All hot-path allocations should use these pools to achieve zero-allocation patterns.
package pool

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// ByteBuffer is a reusable byte buffer.
type ByteBuffer struct {
	B []byte
}

// Reset resets the buffer for reuse.
func (b *ByteBuffer) Reset() {
	b.B = b.B[:0]
}

// Write appends data to the buffer.
func (b *ByteBuffer) Write(p []byte) (int, error) {
	b.B = append(b.B, p...)
	return len(p), nil
}

// WriteString appends a string to the buffer.
func (b *ByteBuffer) WriteString(s string) (int, error) {
	b.B = append(b.B, s...)
	return len(s), nil
}

// WriteByte appends a byte to the buffer.
func (b *ByteBuffer) WriteByte(c byte) error {
	b.B = append(b.B, c)
	return nil
}

// Len returns the length of the buffer.
func (b *ByteBuffer) Len() int {
	return len(b.B)
}

// Bytes returns the buffer contents.
func (b *ByteBuffer) Bytes() []byte {
	return b.B
}

// String returns the buffer contents as a string.
func (b *ByteBuffer) String() string {
	return string(b.B)
}

// Buffer pools for different sizes
var (
	// Small buffers (0-1KB)
	smallBufferPool = sync.Pool{
		New: func() any {
			return &ByteBuffer{B: make([]byte, 0, 1024)}
		},
	}

	// Medium buffers (1-8KB)
	mediumBufferPool = sync.Pool{
		New: func() any {
			return &ByteBuffer{B: make([]byte, 0, 8192)}
		},
	}

	// Large buffers (8-64KB)
	largeBufferPool = sync.Pool{
		New: func() any {
			return &ByteBuffer{B: make([]byte, 0, 65536)}
		},
	}
)

// GetSmallBuffer gets a small buffer (up to 1KB).
func GetSmallBuffer() *ByteBuffer {
	buf := smallBufferPool.Get().(*ByteBuffer)
	buf.Reset()
	return buf
}

// PutSmallBuffer returns a small buffer to the pool.
func PutSmallBuffer(buf *ByteBuffer) {
	if buf == nil || cap(buf.B) > 2048 {
		return // Don't pool buffers that grew too large
	}
	buf.Reset()
	smallBufferPool.Put(buf)
}

// GetMediumBuffer gets a medium buffer (up to 8KB).
func GetMediumBuffer() *ByteBuffer {
	buf := mediumBufferPool.Get().(*ByteBuffer)
	buf.Reset()
	return buf
}

// PutMediumBuffer returns a medium buffer to the pool.
func PutMediumBuffer(buf *ByteBuffer) {
	if buf == nil || cap(buf.B) > 16384 {
		return
	}
	buf.Reset()
	mediumBufferPool.Put(buf)
}

// GetLargeBuffer gets a large buffer (up to 64KB).
func GetLargeBuffer() *ByteBuffer {
	buf := largeBufferPool.Get().(*ByteBuffer)
	buf.Reset()
	return buf
}

// PutLargeBuffer returns a large buffer to the pool.
func PutLargeBuffer(buf *ByteBuffer) {
	if buf == nil || cap(buf.B) > 131072 {
		return
	}
	buf.Reset()
	largeBufferPool.Put(buf)
}

// Transaction pool for domain.Transaction objects
type Transaction struct {
	ID              uuid.UUID
	ReferenceID     string
	SourceAccountID *uuid.UUID
	DestAccountID   *uuid.UUID
	TransactionType string
	Amount          int64
	Currency        string
	Fee             int64
	Status          string
	Description     *string
	IdempotencyKey  *string
	Metadata        map[string]any
	CreatedAt       time.Time
	CompletedAt     *time.Time
}

// Reset resets the transaction for reuse.
func (t *Transaction) Reset() {
	t.ID = uuid.Nil
	t.ReferenceID = ""
	t.SourceAccountID = nil
	t.DestAccountID = nil
	t.TransactionType = ""
	t.Amount = 0
	t.Currency = ""
	t.Fee = 0
	t.Status = ""
	t.Description = nil
	t.IdempotencyKey = nil
	t.Metadata = nil
	t.CreatedAt = time.Time{}
	t.CompletedAt = nil
}

var transactionPool = sync.Pool{
	New: func() any {
		return &Transaction{}
	},
}

// GetTransaction gets a transaction from the pool.
func GetTransaction() *Transaction {
	tx := transactionPool.Get().(*Transaction)
	tx.Reset()
	return tx
}

// PutTransaction returns a transaction to the pool.
func PutTransaction(tx *Transaction) {
	if tx == nil {
		return
	}
	tx.Reset()
	transactionPool.Put(tx)
}

// User pool for domain.User objects
type User struct {
	ID           uuid.UUID
	Email        string
	Phone        *string
	PasswordHash string
	FirstName    *string
	LastName     *string
	Status       string
	Role         string
	Metadata     map[string]any
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Reset resets the user for reuse.
func (u *User) Reset() {
	u.ID = uuid.Nil
	u.Email = ""
	u.Phone = nil
	u.PasswordHash = ""
	u.FirstName = nil
	u.LastName = nil
	u.Status = ""
	u.Role = ""
	u.Metadata = nil
	u.CreatedAt = time.Time{}
	u.UpdatedAt = time.Time{}
}

var userPool = sync.Pool{
	New: func() any {
		return &User{}
	},
}

// GetUser gets a user from the pool.
func GetUser() *User {
	user := userPool.Get().(*User)
	user.Reset()
	return user
}

// PutUser returns a user to the pool.
func PutUser(user *User) {
	if user == nil {
		return
	}
	user.Reset()
	userPool.Put(user)
}

// StringSlice pool for []string
var stringSlicePool = sync.Pool{
	New: func() any {
		s := make([]string, 0, 16)
		return &s
	},
}

// GetStringSlice gets a string slice from the pool.
func GetStringSlice() *[]string {
	s := stringSlicePool.Get().(*[]string)
	*s = (*s)[:0]
	return s
}

// PutStringSlice returns a string slice to the pool.
func PutStringSlice(s *[]string) {
	if s == nil || cap(*s) > 256 {
		return
	}
	*s = (*s)[:0]
	stringSlicePool.Put(s)
}

// MapStringAny pool for map[string]any
var mapPool = sync.Pool{
	New: func() any {
		return make(map[string]any, 8)
	},
}

// GetMap gets a map from the pool.
func GetMap() map[string]any {
	m := mapPool.Get().(map[string]any)
	for k := range m {
		delete(m, k)
	}
	return m
}

// PutMap returns a map to the pool.
func PutMap(m map[string]any) {
	if m == nil || len(m) > 64 {
		return
	}
	for k := range m {
		delete(m, k)
	}
	mapPool.Put(m)
}

// UUID slice pool
var uuidSlicePool = sync.Pool{
	New: func() any {
		s := make([]uuid.UUID, 0, 16)
		return &s
	},
}

// GetUUIDSlice gets a UUID slice from the pool.
func GetUUIDSlice() *[]uuid.UUID {
	s := uuidSlicePool.Get().(*[]uuid.UUID)
	*s = (*s)[:0]
	return s
}

// PutUUIDSlice returns a UUID slice to the pool.
func PutUUIDSlice(s *[]uuid.UUID) {
	if s == nil || cap(*s) > 256 {
		return
	}
	*s = (*s)[:0]
	uuidSlicePool.Put(s)
}
