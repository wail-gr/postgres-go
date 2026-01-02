// Package main provides a comprehensive load testing and smoke test utility.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Config holds load test configuration.
type Config struct {
	TargetURL       string
	Duration        time.Duration
	Concurrency     int
	RequestsPerSec  int // 0 = unlimited
	WarmupDuration  time.Duration
	Endpoints       []Endpoint
}

// Endpoint defines an endpoint to test.
type Endpoint struct {
	Name   string
	Method string
	Path   string
	Body   string
}

// Metrics collects performance metrics.
type Metrics struct {
	mu              sync.Mutex
	totalRequests   int64
	successRequests int64
	failedRequests  int64
	latencies       []time.Duration
	statusCodes     map[int]int64
	startTime       time.Time
	endTime         time.Time
	
	// Resource metrics
	maxMemoryMB     float64
	avgCPUPercent   float64
	cpuSamples      []float64
}

// NewMetrics creates a new metrics collector.
func NewMetrics() *Metrics {
	return &Metrics{
		latencies:   make([]time.Duration, 0, 100000),
		statusCodes: make(map[int]int64),
		startTime:   time.Now(),
	}
}

// RecordRequest records a single request's metrics.
func (m *Metrics) RecordRequest(latency time.Duration, statusCode int, success bool) {
	atomic.AddInt64(&m.totalRequests, 1)
	if success {
		atomic.AddInt64(&m.successRequests, 1)
	} else {
		atomic.AddInt64(&m.failedRequests, 1)
	}
	
	m.mu.Lock()
	m.latencies = append(m.latencies, latency)
	m.statusCodes[statusCode]++
	m.mu.Unlock()
}

// RecordResourceUsage records CPU and memory usage.
func (m *Metrics) RecordResourceUsage() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	
	memMB := float64(memStats.Alloc) / 1024 / 1024
	
	m.mu.Lock()
	if memMB > m.maxMemoryMB {
		m.maxMemoryMB = memMB
	}
	m.mu.Unlock()
}

// Finalize completes metrics collection.
func (m *Metrics) Finalize() {
	m.endTime = time.Now()
}

// Report generates a comprehensive performance report.
func (m *Metrics) Report() *PerformanceReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	
	duration := m.endTime.Sub(m.startTime)
	
	// Sort latencies for percentile calculation
	sort.Slice(m.latencies, func(i, j int) bool {
		return m.latencies[i] < m.latencies[j]
	})
	
	report := &PerformanceReport{
		TestDuration:    duration.String(),
		TotalRequests:   atomic.LoadInt64(&m.totalRequests),
		SuccessRequests: atomic.LoadInt64(&m.successRequests),
		FailedRequests:  atomic.LoadInt64(&m.failedRequests),
		StatusCodes:     m.statusCodes,
		MaxMemoryMB:     m.maxMemoryMB,
	}
	
	if len(m.latencies) > 0 {
		// Calculate RPS/QPS
		report.RequestsPerSecond = float64(report.TotalRequests) / duration.Seconds()
		
		// Calculate latency stats
		var sum time.Duration
		for _, l := range m.latencies {
			sum += l
		}
		report.AvgLatencyMs = float64(sum.Microseconds()) / float64(len(m.latencies)) / 1000
		report.MinLatencyMs = float64(m.latencies[0].Microseconds()) / 1000
		report.MaxLatencyMs = float64(m.latencies[len(m.latencies)-1].Microseconds()) / 1000
		
		// Percentiles
		report.P50LatencyMs = float64(m.latencies[len(m.latencies)*50/100].Microseconds()) / 1000
		report.P90LatencyMs = float64(m.latencies[len(m.latencies)*90/100].Microseconds()) / 1000
		report.P95LatencyMs = float64(m.latencies[len(m.latencies)*95/100].Microseconds()) / 1000
		report.P99LatencyMs = float64(m.latencies[len(m.latencies)*99/100].Microseconds()) / 1000
		
		// Calculate standard deviation
		avg := float64(sum.Microseconds()) / float64(len(m.latencies))
		var variance float64
		for _, l := range m.latencies {
			diff := float64(l.Microseconds()) - avg
			variance += diff * diff
		}
		report.StdDevLatencyMs = math.Sqrt(variance/float64(len(m.latencies))) / 1000
		
		// Latency histogram
		report.LatencyHistogram = m.buildHistogram()
	}
	
	// Success rate
	if report.TotalRequests > 0 {
		report.SuccessRate = float64(report.SuccessRequests) / float64(report.TotalRequests) * 100
	}
	
	// Throughput analysis
	report.ThroughputAnalysis = m.analyzeThroughput(duration)
	
	return report
}

func (m *Metrics) buildHistogram() map[string]int64 {
	hist := map[string]int64{
		"<1ms":    0,
		"1-3ms":   0,
		"3-5ms":   0,
		"5-10ms":  0,
		"10-50ms": 0,
		">50ms":   0,
	}
	
	for _, l := range m.latencies {
		ms := l.Milliseconds()
		switch {
		case ms < 1:
			hist["<1ms"]++
		case ms < 3:
			hist["1-3ms"]++
		case ms < 5:
			hist["3-5ms"]++
		case ms < 10:
			hist["5-10ms"]++
		case ms < 50:
			hist["10-50ms"]++
		default:
			hist[">50ms"]++
		}
	}
	
	return hist
}

func (m *Metrics) analyzeThroughput(duration time.Duration) ThroughputAnalysis {
	total := atomic.LoadInt64(&m.totalRequests)
	success := atomic.LoadInt64(&m.successRequests)
	
	return ThroughputAnalysis{
		TotalRPS:      float64(total) / duration.Seconds(),
		SuccessfulRPS: float64(success) / duration.Seconds(),
		ErrorRPS:      float64(total-success) / duration.Seconds(),
	}
}

// PerformanceReport contains the final test report.
type PerformanceReport struct {
	TestDuration       string               `json:"test_duration"`
	TotalRequests      int64                `json:"total_requests"`
	SuccessRequests    int64                `json:"success_requests"`
	FailedRequests     int64                `json:"failed_requests"`
	SuccessRate        float64              `json:"success_rate_percent"`
	RequestsPerSecond  float64              `json:"requests_per_second"`
	AvgLatencyMs       float64              `json:"avg_latency_ms"`
	MinLatencyMs       float64              `json:"min_latency_ms"`
	MaxLatencyMs       float64              `json:"max_latency_ms"`
	P50LatencyMs       float64              `json:"p50_latency_ms"`
	P90LatencyMs       float64              `json:"p90_latency_ms"`
	P95LatencyMs       float64              `json:"p95_latency_ms"`
	P99LatencyMs       float64              `json:"p99_latency_ms"`
	StdDevLatencyMs    float64              `json:"stddev_latency_ms"`
	LatencyHistogram   map[string]int64     `json:"latency_histogram"`
	StatusCodes        map[int]int64        `json:"status_codes"`
	MaxMemoryMB        float64              `json:"max_memory_mb"`
	ThroughputAnalysis ThroughputAnalysis   `json:"throughput_analysis"`
}

// ThroughputAnalysis contains throughput breakdown.
type ThroughputAnalysis struct {
	TotalRPS      float64 `json:"total_rps"`
	SuccessfulRPS float64 `json:"successful_rps"`
	ErrorRPS      float64 `json:"error_rps"`
}

// LoadTester performs the load test.
type LoadTester struct {
	config  Config
	client  *http.Client
	metrics *Metrics
	done    chan struct{}
}

// NewLoadTester creates a new load tester.
func NewLoadTester(config Config) *LoadTester {
	return &LoadTester{
		config: config,
		client: &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        1000,
				MaxIdleConnsPerHost: 1000,
				MaxConnsPerHost:     1000,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		metrics: NewMetrics(),
		done:    make(chan struct{}),
	}
}

// Run executes the load test.
func (lt *LoadTester) Run() *PerformanceReport {
	fmt.Printf("🚀 Starting load test against %s\n", lt.config.TargetURL)
	fmt.Printf("   Duration: %s, Concurrency: %d\n", lt.config.Duration, lt.config.Concurrency)
	fmt.Println()
	
	// Start resource monitoring
	go lt.monitorResources()
	
	// Warmup phase
	if lt.config.WarmupDuration > 0 {
		fmt.Printf("⏳ Warming up for %s...\n", lt.config.WarmupDuration)
		lt.runPhase(lt.config.WarmupDuration, lt.config.Concurrency/2)
		lt.metrics = NewMetrics() // Reset metrics after warmup
	}
	
	// Main test phase
	fmt.Println("🔥 Running main test phase...")
	lt.runPhase(lt.config.Duration, lt.config.Concurrency)
	
	close(lt.done)
	lt.metrics.Finalize()
	
	return lt.metrics.Report()
}

func (lt *LoadTester) runPhase(duration time.Duration, concurrency int) {
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lt.worker(ctx)
		}()
	}
	
	wg.Wait()
}

func (lt *LoadTester) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			for _, endpoint := range lt.config.Endpoints {
				lt.makeRequest(endpoint)
			}
		}
	}
}

func (lt *LoadTester) makeRequest(endpoint Endpoint) {
	url := lt.config.TargetURL + endpoint.Path
	
	start := time.Now()
	resp, err := lt.client.Get(url)
	latency := time.Since(start)
	
	if err != nil {
		lt.metrics.RecordRequest(latency, 0, false)
		return
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	
	success := resp.StatusCode >= 200 && resp.StatusCode < 300
	lt.metrics.RecordRequest(latency, resp.StatusCode, success)
}

func (lt *LoadTester) monitorResources() {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	
	for {
		select {
		case <-lt.done:
			return
		case <-ticker.C:
			lt.metrics.RecordResourceUsage()
		}
	}
}

// PrintReport prints a formatted report to stdout.
func PrintReport(r *PerformanceReport) {
	fmt.Println()
	fmt.Println("═══════════════════════════════════════════════════════════════")
	fmt.Println("                    PERFORMANCE TEST REPORT                     ")
	fmt.Println("═══════════════════════════════════════════════════════════════")
	fmt.Println()
	
	fmt.Println("📊 SUMMARY")
	fmt.Println("───────────────────────────────────────────────────────────────")
	fmt.Printf("   Test Duration:     %s\n", r.TestDuration)
	fmt.Printf("   Total Requests:    %d\n", r.TotalRequests)
	fmt.Printf("   Successful:        %d (%.2f%%)\n", r.SuccessRequests, r.SuccessRate)
	fmt.Printf("   Failed:            %d\n", r.FailedRequests)
	fmt.Println()
	
	fmt.Println("⚡ THROUGHPUT")
	fmt.Println("───────────────────────────────────────────────────────────────")
	fmt.Printf("   Requests/Second:   %.2f RPS\n", r.RequestsPerSecond)
	fmt.Printf("   Successful RPS:    %.2f\n", r.ThroughputAnalysis.SuccessfulRPS)
	fmt.Printf("   Error RPS:         %.2f\n", r.ThroughputAnalysis.ErrorRPS)
	fmt.Println()
	
	fmt.Println("⏱️  LATENCY")
	fmt.Println("───────────────────────────────────────────────────────────────")
	fmt.Printf("   Average:           %.3f ms\n", r.AvgLatencyMs)
	fmt.Printf("   Min:               %.3f ms\n", r.MinLatencyMs)
	fmt.Printf("   Max:               %.3f ms\n", r.MaxLatencyMs)
	fmt.Printf("   Std Dev:           %.3f ms\n", r.StdDevLatencyMs)
	fmt.Println()
	fmt.Println("   Percentiles:")
	fmt.Printf("     P50:             %.3f ms\n", r.P50LatencyMs)
	fmt.Printf("     P90:             %.3f ms\n", r.P90LatencyMs)
	fmt.Printf("     P95:             %.3f ms\n", r.P95LatencyMs)
	fmt.Printf("     P99:             %.3f ms\n", r.P99LatencyMs)
	
	// Check against target
	target := 3.0 // 3ms target
	if r.P99LatencyMs <= target {
		fmt.Printf("   ✅ P99 meets target (≤%.0fms)\n", target)
	} else {
		fmt.Printf("   ⚠️  P99 exceeds target (>%.0fms)\n", target)
	}
	fmt.Println()
	
	fmt.Println("📈 LATENCY DISTRIBUTION")
	fmt.Println("───────────────────────────────────────────────────────────────")
	keys := []string{"<1ms", "1-3ms", "3-5ms", "5-10ms", "10-50ms", ">50ms"}
	for _, k := range keys {
		count := r.LatencyHistogram[k]
		pct := float64(count) / float64(r.TotalRequests) * 100
		bar := ""
		for i := 0; i < int(pct/2); i++ {
			bar += "█"
		}
		fmt.Printf("   %-8s %6d (%5.1f%%) %s\n", k, count, pct, bar)
	}
	fmt.Println()
	
	fmt.Println("💾 RESOURCE USAGE")
	fmt.Println("───────────────────────────────────────────────────────────────")
	fmt.Printf("   Max Memory:        %.2f MB\n", r.MaxMemoryMB)
	fmt.Println()
	
	fmt.Println("🎯 STATUS CODES")
	fmt.Println("───────────────────────────────────────────────────────────────")
	for code, count := range r.StatusCodes {
		fmt.Printf("   HTTP %d:           %d\n", code, count)
	}
	fmt.Println()
	
	// Overall verdict
	fmt.Println("═══════════════════════════════════════════════════════════════")
	if r.SuccessRate >= 99 && r.P99LatencyMs <= 3.0 && r.RequestsPerSecond >= 1000 {
		fmt.Println("✅ VERDICT: PASSED - Meets performance targets")
	} else {
		fmt.Println("⚠️  VERDICT: NEEDS ATTENTION - Review metrics above")
	}
	fmt.Println("═══════════════════════════════════════════════════════════════")
}

func main() {
	// Parse flags
	url := flag.String("url", "http://localhost:8080", "Target URL")
	duration := flag.Duration("duration", 30*time.Second, "Test duration")
	concurrency := flag.Int("concurrency", 100, "Number of concurrent workers")
	warmup := flag.Duration("warmup", 5*time.Second, "Warmup duration")
	outputJSON := flag.Bool("json", false, "Output as JSON")
	flag.Parse()
	
	config := Config{
		TargetURL:      *url,
		Duration:       *duration,
		Concurrency:    *concurrency,
		WarmupDuration: *warmup,
		Endpoints: []Endpoint{
			{Name: "health", Method: "GET", Path: "/health"},
			{Name: "ready", Method: "GET", Path: "/ready"},
		},
	}
	
	tester := NewLoadTester(config)
	report := tester.Run()
	
	if *outputJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		enc.Encode(report)
	} else {
		PrintReport(report)
	}
}
