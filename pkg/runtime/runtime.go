// Package runtime provides Go runtime optimization utilities.
// Configures GC, GOMAXPROCS, and memory limits for maximum performance.
package runtime

import (
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
)

// Config holds runtime configuration.
type Config struct {
	// GOMAXPROCS sets the number of OS threads. 0 = use NumCPU
	GOMAXPROCS int

	// GOGC sets the garbage collection target percentage.
	// Higher values = less frequent GC = lower latency but more memory.
	// Recommended: 200-400 for low-latency servers.
	GOGC int

	// MemoryLimitMB sets a soft memory limit for the Go runtime.
	// Helps prevent OOM by triggering more aggressive GC near the limit.
	// 0 = no limit
	MemoryLimitMB int64

	// DisableGCTuning skips GC configuration
	DisableGCTuning bool
}

// DefaultConfig returns the default high-performance configuration.
func DefaultConfig() Config {
	return Config{
		GOMAXPROCS:    0,    // Use all CPUs
		GOGC:          400,  // Less frequent GC
		MemoryLimitMB: 0,    // No limit by default
	}
}

// Apply applies the runtime configuration.
func (c Config) Apply() {
	// Set GOMAXPROCS
	if c.GOMAXPROCS > 0 {
		runtime.GOMAXPROCS(c.GOMAXPROCS)
	} else {
		// Use all available CPUs
		runtime.GOMAXPROCS(runtime.NumCPU())
	}

	if !c.DisableGCTuning {
		// Set GOGC
		if c.GOGC > 0 {
			debug.SetGCPercent(c.GOGC)
		}

		// Set memory limit
		if c.MemoryLimitMB > 0 {
			debug.SetMemoryLimit(c.MemoryLimitMB * 1024 * 1024)
		}
	}
}

// OptimizeForLatency configures the runtime for minimum latency.
// Use this for request-response servers.
func OptimizeForLatency() {
	Config{
		GOMAXPROCS:    runtime.NumCPU(),
		GOGC:          400,  // Less frequent GC
		MemoryLimitMB: 0,
	}.Apply()
}

// OptimizeForThroughput configures the runtime for maximum throughput.
// Use this for batch processing or high-volume servers.
func OptimizeForThroughput() {
	Config{
		GOMAXPROCS:    runtime.NumCPU(),
		GOGC:          200,  // Balance between GC pause and throughput
		MemoryLimitMB: 0,
	}.Apply()
}

// OptimizeFromEnv reads configuration from environment variables.
// Supports: GOMAXPROCS, GOGC, GOMEMLIMIT (in bytes or with suffix like 1GiB)
func OptimizeFromEnv() {
	cfg := DefaultConfig()

	if v := os.Getenv("GOMAXPROCS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.GOMAXPROCS = n
		}
	}

	if v := os.Getenv("GOGC"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.GOGC = n
		}
	}

	if v := os.Getenv("GOMEMLIMIT_MB"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			cfg.MemoryLimitMB = n
		}
	}

	cfg.Apply()
}

// Stats returns current runtime statistics.
func Stats() map[string]any {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	return map[string]any{
		"goroutines":       runtime.NumGoroutine(),
		"gomaxprocs":       runtime.GOMAXPROCS(0),
		"num_cpu":          runtime.NumCPU(),
		"num_gc":           m.NumGC,
		"alloc_mb":         float64(m.Alloc) / 1024 / 1024,
		"total_alloc_mb":   float64(m.TotalAlloc) / 1024 / 1024,
		"sys_mb":           float64(m.Sys) / 1024 / 1024,
		"heap_alloc_mb":    float64(m.HeapAlloc) / 1024 / 1024,
		"heap_sys_mb":      float64(m.HeapSys) / 1024 / 1024,
		"heap_idle_mb":     float64(m.HeapIdle) / 1024 / 1024,
		"heap_inuse_mb":    float64(m.HeapInuse) / 1024 / 1024,
		"heap_objects":     m.HeapObjects,
		"gc_pause_ns":      m.PauseNs[(m.NumGC+255)%256],
		"gc_pause_total_ms": float64(m.PauseTotalNs) / 1_000_000,
		"gc_cpu_fraction":  m.GCCPUFraction,
	}
}

// TriggerGC triggers a garbage collection.
// Use sparingly - typically only before benchmarks or during idle periods.
func TriggerGC() {
	runtime.GC()
}

// FreeOSMemory aggressively returns memory to the OS.
// Use after large temporary allocations.
func FreeOSMemory() {
	debug.FreeOSMemory()
}
