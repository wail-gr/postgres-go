// Package metrics provides lock-free performance metrics collection.
// Uses atomic operations and sharded histograms for zero contention.
package metrics

import (
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"
)

// Counter is a lock-free atomic counter.
type Counter struct {
	value int64
	_     [56]byte // padding to fill cache line
}

// Inc increments the counter by 1.
func (c *Counter) Inc() {
	atomic.AddInt64(&c.value, 1)
}

// Add adds n to the counter.
func (c *Counter) Add(n int64) {
	atomic.AddInt64(&c.value, n)
}

// Value returns the current counter value.
func (c *Counter) Value() int64 {
	return atomic.LoadInt64(&c.value)
}

// Reset resets the counter to 0.
func (c *Counter) Reset() {
	atomic.StoreInt64(&c.value, 0)
}

// ShardedCounter is a counter with per-CPU sharding for reduced contention.
type ShardedCounter struct {
	shards    []Counter
	shardMask uint32
}

// NewShardedCounter creates a new sharded counter.
func NewShardedCounter() *ShardedCounter {
	numShards := runtime.NumCPU() * 4
	// Round up to power of 2
	n := 1
	for n < numShards {
		n *= 2
	}
	if n > 64 {
		n = 64
	}

	return &ShardedCounter{
		shards:    make([]Counter, n),
		shardMask: uint32(n - 1),
	}
}

func (c *ShardedCounter) getShard() *Counter {
	var x int
	addr := uintptr(unsafe.Pointer(&x))
	idx := uint32(addr>>12) & c.shardMask
	return &c.shards[idx]
}

// Inc increments the counter by 1.
func (c *ShardedCounter) Inc() {
	c.getShard().Inc()
}

// Add adds n to the counter.
func (c *ShardedCounter) Add(n int64) {
	c.getShard().Add(n)
}

// Value returns the sum of all shards.
func (c *ShardedCounter) Value() int64 {
	var total int64
	for i := range c.shards {
		total += c.shards[i].Value()
	}
	return total
}

// Reset resets all shards to 0.
func (c *ShardedCounter) Reset() {
	for i := range c.shards {
		c.shards[i].Reset()
	}
}

// LatencyHistogram is a lock-free histogram for latency tracking.
// Uses sharding to eliminate contention.
type LatencyHistogram struct {
	shards    []histogramShard
	shardMask uint32
}

type histogramShard struct {
	// Buckets for latency ranges (in nanoseconds)
	// 0: <100µs, 1: 100µs-500µs, 2: 500µs-1ms, 3: 1-3ms, 4: 3-5ms, 5: 5-10ms, 6: >10ms
	buckets [7]int64
	sum     int64 // total latency in nanoseconds
	count   int64
	min     int64 // minimum latency
	max     int64 // maximum latency
	_       [8]byte // padding
}

// NewLatencyHistogram creates a new lock-free latency histogram.
func NewLatencyHistogram() *LatencyHistogram {
	numShards := runtime.NumCPU() * 4
	n := 1
	for n < numShards {
		n *= 2
	}
	if n > 64 {
		n = 64
	}

	h := &LatencyHistogram{
		shards:    make([]histogramShard, n),
		shardMask: uint32(n - 1),
	}

	// Initialize min to max int64
	for i := range h.shards {
		atomic.StoreInt64(&h.shards[i].min, 1<<62)
	}

	return h
}

func (h *LatencyHistogram) getShard() *histogramShard {
	var x int
	addr := uintptr(unsafe.Pointer(&x))
	idx := uint32(addr>>12) & h.shardMask
	return &h.shards[idx]
}

// Record records a latency measurement.
func (h *LatencyHistogram) Record(d time.Duration) {
	shard := h.getShard()
	ns := d.Nanoseconds()

	atomic.AddInt64(&shard.count, 1)
	atomic.AddInt64(&shard.sum, ns)

	// Update min
	for {
		min := atomic.LoadInt64(&shard.min)
		if ns >= min {
			break
		}
		if atomic.CompareAndSwapInt64(&shard.min, min, ns) {
			break
		}
	}

	// Update max
	for {
		max := atomic.LoadInt64(&shard.max)
		if ns <= max {
			break
		}
		if atomic.CompareAndSwapInt64(&shard.max, max, ns) {
			break
		}
	}

	// Bucket selection
	var bucket int
	switch {
	case ns < 100_000: // <100µs
		bucket = 0
	case ns < 500_000: // 100µs-500µs
		bucket = 1
	case ns < 1_000_000: // 500µs-1ms
		bucket = 2
	case ns < 3_000_000: // 1-3ms
		bucket = 3
	case ns < 5_000_000: // 3-5ms
		bucket = 4
	case ns < 10_000_000: // 5-10ms
		bucket = 5
	default: // >10ms
		bucket = 6
	}

	atomic.AddInt64(&shard.buckets[bucket], 1)
}

// RecordDuration is an alias for Record.
func (h *LatencyHistogram) RecordDuration(d time.Duration) {
	h.Record(d)
}

// Stats returns aggregated histogram statistics.
type HistogramStats struct {
	Count       int64            `json:"count"`
	Sum         int64            `json:"sum_ns"`
	Min         float64          `json:"min_ms"`
	Max         float64          `json:"max_ms"`
	Avg         float64          `json:"avg_ms"`
	Buckets     map[string]int64 `json:"buckets"`
	Percentiles map[string]float64 `json:"percentiles"`
}

// Stats returns the aggregated statistics.
func (h *LatencyHistogram) Stats() HistogramStats {
	var count, sum, min, max int64
	var buckets [7]int64

	min = 1 << 62

	for i := range h.shards {
		count += atomic.LoadInt64(&h.shards[i].count)
		sum += atomic.LoadInt64(&h.shards[i].sum)

		shardMin := atomic.LoadInt64(&h.shards[i].min)
		if shardMin < min && shardMin > 0 {
			min = shardMin
		}

		shardMax := atomic.LoadInt64(&h.shards[i].max)
		if shardMax > max {
			max = shardMax
		}

		for j := 0; j < 7; j++ {
			buckets[j] += atomic.LoadInt64(&h.shards[i].buckets[j])
		}
	}

	stats := HistogramStats{
		Count: count,
		Sum:   sum,
		Buckets: map[string]int64{
			"<100µs":    buckets[0],
			"100-500µs": buckets[1],
			"500µs-1ms": buckets[2],
			"1-3ms":     buckets[3],
			"3-5ms":     buckets[4],
			"5-10ms":    buckets[5],
			">10ms":     buckets[6],
		},
	}

	if count > 0 {
		stats.Avg = float64(sum) / float64(count) / 1_000_000 // to ms
		stats.Min = float64(min) / 1_000_000
		stats.Max = float64(max) / 1_000_000
	}

	// Estimate percentiles from buckets
	if count > 0 {
		stats.Percentiles = h.estimatePercentiles(buckets[:], count)
	}

	return stats
}

// estimatePercentiles estimates percentiles from histogram buckets.
func (h *LatencyHistogram) estimatePercentiles(buckets []int64, total int64) map[string]float64 {
	// Bucket upper bounds in ms
	bounds := []float64{0.1, 0.5, 1.0, 3.0, 5.0, 10.0, 100.0}
	percentiles := map[string]float64{}

	targets := []struct {
		name string
		pct  float64
	}{
		{"p50", 0.50},
		{"p90", 0.90},
		{"p95", 0.95},
		{"p99", 0.99},
	}

	for _, target := range targets {
		threshold := int64(float64(total) * target.pct)
		var cumulative int64
		for i, count := range buckets {
			cumulative += count
			if cumulative >= threshold {
				percentiles[target.name] = bounds[i]
				break
			}
		}
	}

	return percentiles
}

// Gauge is an atomic gauge that can be set to any value.
type Gauge struct {
	value int64
	_     [56]byte
}

// Set sets the gauge value.
func (g *Gauge) Set(v int64) {
	atomic.StoreInt64(&g.value, v)
}

// Inc increments the gauge by 1.
func (g *Gauge) Inc() {
	atomic.AddInt64(&g.value, 1)
}

// Dec decrements the gauge by 1.
func (g *Gauge) Dec() {
	atomic.AddInt64(&g.value, -1)
}

// Add adds n to the gauge.
func (g *Gauge) Add(n int64) {
	atomic.AddInt64(&g.value, n)
}

// Value returns the gauge value.
func (g *Gauge) Value() int64 {
	return atomic.LoadInt64(&g.value)
}

// RateCounter tracks rate over time.
type RateCounter struct {
	counter   ShardedCounter
	startTime int64 // Unix nano
}

// NewRateCounter creates a new rate counter.
func NewRateCounter() *RateCounter {
	return &RateCounter{
		counter:   *NewShardedCounter(),
		startTime: time.Now().UnixNano(),
	}
}

// Inc increments the counter.
func (r *RateCounter) Inc() {
	r.counter.Inc()
}

// Add adds n to the counter.
func (r *RateCounter) Add(n int64) {
	r.counter.Add(n)
}

// Rate returns the current rate per second.
func (r *RateCounter) Rate() float64 {
	elapsed := float64(time.Now().UnixNano()-r.startTime) / float64(time.Second)
	if elapsed <= 0 {
		return 0
	}
	return float64(r.counter.Value()) / elapsed
}

// Count returns the total count.
func (r *RateCounter) Count() int64 {
	return r.counter.Value()
}

// Reset resets the counter and start time.
func (r *RateCounter) Reset() {
	r.counter.Reset()
	atomic.StoreInt64(&r.startTime, time.Now().UnixNano())
}

// ServerMetrics holds all server performance metrics.
type ServerMetrics struct {
	RequestCount    *ShardedCounter
	SuccessCount    *ShardedCounter
	ErrorCount      *ShardedCounter
	Latency         *LatencyHistogram
	ActiveConns     *Gauge
	BytesIn         *ShardedCounter
	BytesOut        *ShardedCounter
	startTime       time.Time
}

// NewServerMetrics creates a new server metrics instance.
func NewServerMetrics() *ServerMetrics {
	return &ServerMetrics{
		RequestCount:  NewShardedCounter(),
		SuccessCount:  NewShardedCounter(),
		ErrorCount:    NewShardedCounter(),
		Latency:       NewLatencyHistogram(),
		ActiveConns:   &Gauge{},
		BytesIn:       NewShardedCounter(),
		BytesOut:      NewShardedCounter(),
		startTime:     time.Now(),
	}
}

// RecordRequest records a request with its latency and success status.
func (m *ServerMetrics) RecordRequest(latency time.Duration, success bool) {
	m.RequestCount.Inc()
	m.Latency.Record(latency)
	if success {
		m.SuccessCount.Inc()
	} else {
		m.ErrorCount.Inc()
	}
}

// Stats returns all metrics as a map.
func (m *ServerMetrics) Stats() map[string]any {
	elapsed := time.Since(m.startTime)
	total := m.RequestCount.Value()

	return map[string]any{
		"uptime_seconds":       elapsed.Seconds(),
		"total_requests":       total,
		"success_requests":     m.SuccessCount.Value(),
		"error_requests":       m.ErrorCount.Value(),
		"requests_per_second":  float64(total) / elapsed.Seconds(),
		"active_connections":   m.ActiveConns.Value(),
		"bytes_in":             m.BytesIn.Value(),
		"bytes_out":            m.BytesOut.Value(),
		"latency":              m.Latency.Stats(),
	}
}
