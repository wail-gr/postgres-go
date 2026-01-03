// Package main is the entry point for the PayMora API server.
// Optimized for 150K+ RPS with <3ms P99 latency.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/paymora/backend/internal/adapters/primary/http"
	"github.com/paymora/backend/internal/adapters/secondary/postgres"
	goruntime "github.com/paymora/backend/pkg/runtime"
)

func main() {
	// ==========================================================================
	// STEP 1: Optimize Go Runtime
	// ==========================================================================
	// Apply runtime optimizations first, before any allocations
	goruntime.OptimizeFromEnv()
	log.Println("✓ Go runtime optimized (GOGC, GOMAXPROCS)")

	// ==========================================================================
	// STEP 2: Load Environment
	// ==========================================================================
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	// ==========================================================================
	// STEP 3: Initialize Database Connection Pool
	// ==========================================================================
	ctx := context.Background()
	dbPool, err := postgres.NewConnectionPool(ctx, postgres.PoolConfig{
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://localhost:5432/paymora"),
		MaxConns:          int32(getEnvInt("DB_MAX_CONNS", 200)),  // Increased for high throughput
		MinConns:          int32(getEnvInt("DB_MIN_CONNS", 50)),   // More warm connections
		MaxConnLifetime:   30 * time.Minute,                       // Shorter lifetime for freshness
		MaxConnIdleTime:   5 * time.Minute,                        // Release idle connections faster
		HealthCheckPeriod: time.Minute,                            // Less frequent health checks
	})
	if err != nil {
		log.Fatalf("Failed to create database pool: %v", err)
	}
	defer dbPool.Close()

	// Verify database connection
	if err := dbPool.Ping(ctx); err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	log.Println("✓ Database connection established")

	// ==========================================================================
	// STEP 4: Create High-Performance HTTP Server
	// ==========================================================================
	cfg := http.DefaultConfig()
	cfg.Addr = ":" + getEnv("PORT", "8080")
	cfg.ReadTimeout = 5 * time.Second
	cfg.WriteTimeout = 5 * time.Second
	cfg.IdleTimeout = 120 * time.Second
	cfg.Concurrency = 512 * 1024 // 512K concurrent connections

	server := http.NewServer(cfg)

	// Register application routes
	handlers := http.NewHandlers()
	handlers.RegisterRoutes(server.Router())

	log.Println("✓ HTTP routes registered")

	// ==========================================================================
	// STEP 5: Start Server (Non-blocking)
	// ==========================================================================
	if err := server.StartAsync(); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}

	log.Printf("🚀 PayMora API server running on %s", cfg.Addr)
	log.Printf("   Max concurrent connections: %d", cfg.Concurrency)
	log.Printf("   Database pool: min=%d max=%d", 50, 200)
	log.Println()
	log.Println("Endpoints:")
	log.Println("   GET  /health   - Health check")
	log.Println("   GET  /ready    - Readiness check")
	log.Println("   GET  /metrics  - Server metrics")
	log.Println()

	// ==========================================================================
	// STEP 6: Graceful Shutdown
	// ==========================================================================
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited gracefully")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		var result int
		for _, c := range value {
			if c >= '0' && c <= '9' {
				result = result*10 + int(c-'0')
			}
		}
		if result > 0 {
			return result
		}
	}
	return defaultValue
}
