// Package uuidv7 provides UUID v7 generation utilities.
// UUID v7 is time-ordered, which prevents B-Tree fragmentation
// and provides better insert performance than random UUID v4.
package uuidv7

import (
	"crypto/rand"
	"encoding/binary"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	// lastTimestamp stores the last used timestamp for monotonicity
	lastTimestamp int64
	// counter is used when multiple UUIDs are generated in the same millisecond
	counter uint16
	mu      sync.Mutex
)

// New generates a new UUID v7.
// UUID v7 layout:
// - 48 bits: Unix timestamp in milliseconds
// - 4 bits: Version (7)
// - 12 bits: Random or counter
// - 2 bits: Variant (10)
// - 62 bits: Random
func New() uuid.UUID {
	mu.Lock()
	defer mu.Unlock()

	// Get current timestamp in milliseconds
	now := time.Now().UnixMilli()

	// Handle clock regression or same millisecond
	if now <= lastTimestamp {
		counter++
		if counter > 0x0FFF { // 12-bit overflow
			// Wait for next millisecond
			for now <= lastTimestamp {
				now = time.Now().UnixMilli()
			}
			counter = 0
		}
	} else {
		counter = 0
	}
	lastTimestamp = now

	var u uuid.UUID

	// Bytes 0-5: 48-bit timestamp (big-endian)
	binary.BigEndian.PutUint32(u[0:4], uint32(now>>16))
	binary.BigEndian.PutUint16(u[4:6], uint16(now))

	// Bytes 6-7: Version (7) + 12-bit rand_a/counter
	randA := make([]byte, 2)
	rand.Read(randA)
	u[6] = 0x70 | (randA[0] & 0x0F) // Version 7
	u[7] = randA[1]

	// Use counter for sub-millisecond ordering if in same millisecond
	if counter > 0 {
		u[6] = 0x70 | byte((counter>>8)&0x0F)
		u[7] = byte(counter)
	}

	// Bytes 8-15: Variant (10) + 62-bit rand_b
	randB := make([]byte, 8)
	rand.Read(randB)
	u[8] = 0x80 | (randB[0] & 0x3F) // Variant 10
	copy(u[9:], randB[1:7])

	return u
}

// NewString generates a new UUID v7 as a string.
func NewString() string {
	return New().String()
}

// MustParse parses a UUID string and panics on error.
func MustParse(s string) uuid.UUID {
	return uuid.MustParse(s)
}

// Parse parses a UUID string.
func Parse(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}

// IsValid checks if a string is a valid UUID.
func IsValid(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

// ExtractTimestamp extracts the timestamp from a UUID v7.
func ExtractTimestamp(u uuid.UUID) time.Time {
	// Extract 48-bit timestamp from bytes 0-5
	msec := int64(binary.BigEndian.Uint32(u[0:4]))<<16 |
		int64(binary.BigEndian.Uint16(u[4:6]))
	return time.UnixMilli(msec)
}

// IsV7 checks if a UUID is version 7.
func IsV7(u uuid.UUID) bool {
	// Version is in the upper 4 bits of byte 6
	return (u[6] >> 4) == 7
}

// Nil returns the nil UUID.
func Nil() uuid.UUID {
	return uuid.Nil
}

// IsNil checks if a UUID is the nil UUID.
func IsNil(u uuid.UUID) bool {
	return u == uuid.Nil
}
