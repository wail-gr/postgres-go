// Package main provides a high-performance test server for smoke testing.
// Uses fasthttp and all optimizations for accurate benchmarking.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/paymora/backend/internal/core/domain"
	"github.com/paymora/backend/pkg/metrics"
	"github.com/paymora/backend/pkg/pool"
	goruntime "github.com/paymora/backend/pkg/runtime"
	"github.com/paymora/backend/pkg/uuidv7"
	"github.com/valyala/fasthttp"
)

// MockDB simulates database operations with realistic latency.
type MockDB struct {
	users        sync.Map
	transactions sync.Map

	// Simulated latency
	readLatency  time.Duration
	writeLatency time.Duration

	// Metrics
	readCount  int64
	writeCount int64
}

// NewMockDB creates a new mock database.
func NewMockDB(readLatency, writeLatency time.Duration) *MockDB {
	return &MockDB{
		readLatency:  readLatency,
		writeLatency: writeLatency,
	}
}

// SimulateRead simulates a database read with latency.
func (db *MockDB) SimulateRead() {
	atomic.AddInt64(&db.readCount, 1)
	time.Sleep(db.readLatency)
}

// SimulateWrite simulates a database write with latency.
func (db *MockDB) SimulateWrite() {
	atomic.AddInt64(&db.writeCount, 1)
	time.Sleep(db.writeLatency)
}

// CreateUser creates a mock user.
func (db *MockDB) CreateUser(email string) *domain.User {
	db.SimulateWrite()

	user := &domain.User{
		ID:        uuidv7.New(),
		Email:     email,
		Status:    domain.UserStatusActive,
		Role:      domain.UserRoleUser,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	db.users.Store(user.ID, user)
	return user
}

// GetUser retrieves a mock user.
func (db *MockDB) GetUser(id uuid.UUID) *domain.User {
	db.SimulateRead()
	if v, ok := db.users.Load(id); ok {
		return v.(*domain.User)
	}
	return nil
}

// CreateTransaction creates a mock transaction.
func (db *MockDB) CreateTransaction(amount int64) *domain.Transaction {
	db.SimulateWrite()

	b := make([]byte, 8)
	rand.Read(b)

	tx := &domain.Transaction{
		ID:              uuidv7.New(),
		ReferenceID:     "TXN-" + hex.EncodeToString(b),
		TransactionType: domain.TransactionTypeTransfer,
		Amount:          amount,
		Currency:        "USD",
		Status:          domain.TransactionStatusCompleted,
		CreatedAt:       time.Now(),
	}

	db.transactions.Store(tx.ID, tx)
	return tx
}

// Stats returns database statistics.
func (db *MockDB) Stats() map[string]any {
	var userCount, txCount int
	db.users.Range(func(_, _ any) bool { userCount++; return true })
	db.transactions.Range(func(_, _ any) bool { txCount++; return true })

	return map[string]any{
		"read_count":   atomic.LoadInt64(&db.readCount),
		"write_count":  atomic.LoadInt64(&db.writeCount),
		"users":        userCount,
		"transactions": txCount,
	}
}

// Server wraps the fasthttp server with metrics.
type Server struct {
	db        *MockDB
	metrics   *metrics.ServerMetrics
	startTime time.Time
}

// NewServer creates a new test server.
func NewServer(db *MockDB) *Server {
	return &Server{
		db:        db,
		metrics:   metrics.NewServerMetrics(),
		startTime: time.Now(),
	}
}

// Handler returns the fasthttp request handler.
func (s *Server) Handler(ctx *fasthttp.RequestCtx) {
	start := time.Now()
	s.metrics.ActiveConns.Inc()
	defer s.metrics.ActiveConns.Dec()

	path := string(ctx.Path())
	method := string(ctx.Method())

	switch {
	case method == "GET" && path == "/health":
		s.healthHandler(ctx)
	case method == "GET" && path == "/ready":
		s.readyHandler(ctx)
	case method == "GET" && path == "/metrics":
		s.metricsHandler(ctx)
	case method == "GET" && path == "/stats":
		s.statsHandler(ctx)
	case method == "POST" && path == "/api/v1/users":
		s.createUserHandler(ctx)
	case method == "POST" && path == "/api/v1/transactions":
		s.createTransactionHandler(ctx)
	default:
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		ctx.SetBodyString(`{"error":"not found"}`)
	}

	// Record metrics
	latency := time.Since(start)
	success := ctx.Response.StatusCode() >= 200 && ctx.Response.StatusCode() < 400
	s.metrics.RecordRequest(latency, success)
}

func (s *Server) healthHandler(ctx *fasthttp.RequestCtx) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyString(`{"status":"healthy"}`)
}

func (s *Server) readyHandler(ctx *fasthttp.RequestCtx) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyString(`{"status":"ready"}`)
}

func (s *Server) createUserHandler(ctx *fasthttp.RequestCtx) {
	// Generate random email
	b := make([]byte, 8)
	rand.Read(b)
	email := hex.EncodeToString(b) + "@test.com"

	user := s.db.CreateUser(email)

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"id":"`)
	buf.WriteString(user.ID.String())
	buf.WriteString(`","email":"`)
	buf.WriteString(user.Email)
	buf.WriteString(`","status":"`)
	buf.WriteString(string(user.Status))
	buf.WriteString(`","created_at":"`)
	buf.WriteString(user.CreatedAt.Format(time.RFC3339))
	buf.WriteString(`"}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusCreated)
	ctx.SetBody(buf.Bytes())
}

func (s *Server) createTransactionHandler(ctx *fasthttp.RequestCtx) {
	tx := s.db.CreateTransaction(10000)

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"id":"`)
	buf.WriteString(tx.ID.String())
	buf.WriteString(`","reference_id":"`)
	buf.WriteString(tx.ReferenceID)
	buf.WriteString(`","status":"`)
	buf.WriteString(string(tx.Status))
	buf.WriteString(`","amount":`)
	fmt.Fprintf(buf, "%d", tx.Amount)
	buf.WriteString(`,"currency":"`)
	buf.WriteString(tx.Currency)
	buf.WriteString(`","created_at":"`)
	buf.WriteString(tx.CreatedAt.Format(time.RFC3339))
	buf.WriteString(`"}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusCreated)
	ctx.SetBody(buf.Bytes())
}

func (s *Server) metricsHandler(ctx *fasthttp.RequestCtx) {
	stats := s.metrics.Stats()

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"uptime_seconds":`)
	fmt.Fprintf(buf, "%.2f", stats["uptime_seconds"])
	buf.WriteString(`,"total_requests":`)
	fmt.Fprintf(buf, "%d", stats["total_requests"])
	buf.WriteString(`,"success_requests":`)
	fmt.Fprintf(buf, "%d", stats["success_requests"])
	buf.WriteString(`,"requests_per_second":`)
	fmt.Fprintf(buf, "%.2f", stats["requests_per_second"])
	buf.WriteString(`,"active_connections":`)
	fmt.Fprintf(buf, "%d", stats["active_connections"])
	buf.WriteString(`}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBody(buf.Bytes())
}

func (s *Server) statsHandler(ctx *fasthttp.RequestCtx) {
	dbStats := s.db.Stats()

	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	buf.WriteString(`{"read_count":`)
	fmt.Fprintf(buf, "%d", dbStats["read_count"])
	buf.WriteString(`,"write_count":`)
	fmt.Fprintf(buf, "%d", dbStats["write_count"])
	buf.WriteString(`,"users":`)
	fmt.Fprintf(buf, "%d", dbStats["users"])
	buf.WriteString(`,"transactions":`)
	fmt.Fprintf(buf, "%d", dbStats["transactions"])
	buf.WriteString(`}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBody(buf.Bytes())
}

func main() {
	// Optimize Go runtime
	goruntime.OptimizeForLatency()

	// Simulated latencies (very realistic for optimized PostgreSQL)
	readLatency := 50 * time.Microsecond   // 0.05ms for reads
	writeLatency := 100 * time.Microsecond // 0.1ms for async writes

	db := NewMockDB(readLatency, writeLatency)
	server := NewServer(db)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	httpServer := &fasthttp.Server{
		Handler:                       server.Handler,
		Name:                          "PayMora-Test",
		ReadTimeout:                   5 * time.Second,
		WriteTimeout:                  5 * time.Second,
		IdleTimeout:                   60 * time.Second,
		MaxConnsPerIP:                 0,
		MaxRequestsPerConn:            0,
		Concurrency:                   512 * 1024,
		DisableKeepalive:              false,
		TCPKeepalive:                  true,
		DisableHeaderNamesNormalizing: true,
		NoDefaultServerHeader:         false,
		NoDefaultDate:                 false,
		NoDefaultContentType:          false,
		ReduceMemoryUsage:             false,
	}

	// Start server
	go func() {
		log.Printf("🧪 High-Performance Test Server starting on port %s", port)
		log.Printf("   Simulated read latency:  %v", readLatency)
		log.Printf("   Simulated write latency: %v", writeLatency)
		log.Printf("   Max concurrency: %d", httpServer.Concurrency)
		log.Println()
		log.Println("Endpoints:")
		log.Println("   GET  /health              - Health check")
		log.Println("   GET  /ready               - Readiness check")
		log.Println("   POST /api/v1/users        - Create user")
		log.Println("   POST /api/v1/transactions - Create transaction")
		log.Println("   GET  /metrics             - Server metrics")
		log.Println("   GET  /stats               - Database stats")
		log.Println()

		if err := httpServer.ListenAndServe(":" + port); err != nil {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = ctx // Used for graceful shutdown context

	if err := httpServer.Shutdown(); err != nil {
		log.Printf("Shutdown error: %v", err)
	}

	// Print final stats
	fmt.Println("\n📊 Final Statistics:")
	fmt.Printf("   Metrics: %+v\n", server.metrics.Stats())
	fmt.Printf("   DB Stats: %+v\n", db.Stats())
}
