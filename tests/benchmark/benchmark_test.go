// Package benchmark provides comprehensive benchmarking for PayMora components.
package benchmark

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/paymora/backend/internal/core/domain"
	"github.com/paymora/backend/pkg/uuidv7"
)

// BenchmarkUUIDv7Generation tests UUID v7 generation performance.
func BenchmarkUUIDv7Generation(b *testing.B) {
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = uuidv7.New()
		}
	})
}

// BenchmarkUUIDv7VsV4 compares UUID v7 vs standard UUID v4 generation.
func BenchmarkUUIDv7VsV4(b *testing.B) {
	b.Run("UUIDv7", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = uuidv7.New()
		}
	})

	b.Run("UUIDv4", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = uuid.New()
		}
	})
}

// BenchmarkTransactionCreation simulates transaction object creation.
func BenchmarkTransactionCreation(b *testing.B) {
	b.ReportAllocs()
	
	sourceID := uuidv7.New()
	destID := uuidv7.New()
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tx := &domain.Transaction{
			ID:              uuidv7.New(),
			ReferenceID:     generateRefID(),
			SourceAccountID: &sourceID,
			DestAccountID:   &destID,
			TransactionType: domain.TransactionTypeTransfer,
			Amount:          100000, // $1000.00
			Currency:        "USD",
			Fee:             100, // $1.00
			Status:          domain.TransactionStatusPending,
			CreatedAt:       time.Now(),
		}
		_ = tx
	}
}

// BenchmarkConcurrentTransactionCreation tests concurrent transaction creation.
func BenchmarkConcurrentTransactionCreation(b *testing.B) {
	b.ReportAllocs()
	
	sourceID := uuidv7.New()
	destID := uuidv7.New()
	
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			tx := &domain.Transaction{
				ID:              uuidv7.New(),
				ReferenceID:     generateRefID(),
				SourceAccountID: &sourceID,
				DestAccountID:   &destID,
				TransactionType: domain.TransactionTypeTransfer,
				Amount:          100000,
				Currency:        "USD",
				Status:          domain.TransactionStatusPending,
				CreatedAt:       time.Now(),
			}
			_ = tx
		}
	})
}

func generateRefID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return "TXN-" + hex.EncodeToString(b)
}

// LatencyHistogram tracks latency distribution.
type LatencyHistogram struct {
	mu      sync.Mutex
	buckets map[string]int64 // <1ms, 1-3ms, 3-5ms, 5-10ms, >10ms
	total   int64
	sum     int64 // microseconds
}

// NewLatencyHistogram creates a new histogram.
func NewLatencyHistogram() *LatencyHistogram {
	return &LatencyHistogram{
		buckets: map[string]int64{
			"<1ms":   0,
			"1-3ms":  0,
			"3-5ms":  0,
			"5-10ms": 0,
			">10ms":  0,
		},
	}
}

// Record records a latency measurement.
func (h *LatencyHistogram) Record(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	h.total++
	h.sum += d.Microseconds()
	
	ms := d.Milliseconds()
	switch {
	case ms < 1:
		h.buckets["<1ms"]++
	case ms < 3:
		h.buckets["1-3ms"]++
	case ms < 5:
		h.buckets["3-5ms"]++
	case ms < 10:
		h.buckets["5-10ms"]++
	default:
		h.buckets[">10ms"]++
	}
}

// Stats returns histogram statistics.
func (h *LatencyHistogram) Stats() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	
	avgUs := int64(0)
	if h.total > 0 {
		avgUs = h.sum / h.total
	}
	
	return map[string]any{
		"total_requests": h.total,
		"avg_latency_us": avgUs,
		"avg_latency_ms": float64(avgUs) / 1000,
		"distribution":   h.buckets,
	}
}

// ThroughputCounter tracks requests per second.
type ThroughputCounter struct {
	count     int64
	startTime time.Time
}

// NewThroughputCounter creates a new counter.
func NewThroughputCounter() *ThroughputCounter {
	return &ThroughputCounter{
		startTime: time.Now(),
	}
}

// Increment increments the counter atomically.
func (c *ThroughputCounter) Increment() {
	atomic.AddInt64(&c.count, 1)
}

// Add adds n to the counter atomically.
func (c *ThroughputCounter) Add(n int64) {
	atomic.AddInt64(&c.count, n)
}

// RPS returns current requests per second.
func (c *ThroughputCounter) RPS() float64 {
	elapsed := time.Since(c.startTime).Seconds()
	if elapsed == 0 {
		return 0
	}
	return float64(atomic.LoadInt64(&c.count)) / elapsed
}

// Stats returns throughput statistics.
func (c *ThroughputCounter) Stats() map[string]any {
	count := atomic.LoadInt64(&c.count)
	elapsed := time.Since(c.startTime)
	
	return map[string]any{
		"total_requests": count,
		"elapsed_seconds": elapsed.Seconds(),
		"requests_per_second": c.RPS(),
	}
}

// MockTransaction simulates a database transaction for testing.
type MockTransaction struct {
	latency time.Duration
}

// NewMockTransaction creates a mock with simulated latency.
func NewMockTransaction(latency time.Duration) *MockTransaction {
	return &MockTransaction{latency: latency}
}

// Execute simulates a transaction execution.
func (m *MockTransaction) Execute(ctx context.Context) error {
	select {
	case <-time.After(m.latency):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// BenchmarkMockTransactionLatency benchmarks with simulated DB latency.
func BenchmarkMockTransactionLatency(b *testing.B) {
	mock := NewMockTransaction(100 * time.Microsecond) // 0.1ms simulated latency
	ctx := context.Background()
	
	b.ReportAllocs()
	b.ResetTimer()
	
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = mock.Execute(ctx)
		}
	})
}
