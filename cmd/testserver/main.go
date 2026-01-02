// Package main provides a test server with mock database for smoke testing.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/paymora/backend/internal/core/domain"
	"github.com/paymora/backend/pkg/uuidv7"
)

// MockDB simulates database operations with configurable latency.
type MockDB struct {
	mu           sync.RWMutex
	users        map[uuid.UUID]*domain.User
	transactions map[uuid.UUID]*domain.Transaction
	accounts     map[uuid.UUID]*domain.UserAccount
	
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
		users:        make(map[uuid.UUID]*domain.User),
		transactions: make(map[uuid.UUID]*domain.Transaction),
		accounts:     make(map[uuid.UUID]*domain.UserAccount),
		readLatency:  readLatency,
		writeLatency: writeLatency,
	}
}

// SimulateRead simulates a database read with latency.
func (db *MockDB) SimulateRead(ctx context.Context) error {
	atomic.AddInt64(&db.readCount, 1)
	select {
	case <-time.After(db.readLatency):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SimulateWrite simulates a database write with latency.
func (db *MockDB) SimulateWrite(ctx context.Context) error {
	atomic.AddInt64(&db.writeCount, 1)
	select {
	case <-time.After(db.writeLatency):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SimulateDurableWrite simulates a write with synchronous commit (higher latency).
func (db *MockDB) SimulateDurableWrite(ctx context.Context) error {
	atomic.AddInt64(&db.writeCount, 1)
	// Durable writes have ~2x latency due to fsync
	select {
	case <-time.After(db.writeLatency * 2):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// CreateUser creates a mock user.
func (db *MockDB) CreateUser(ctx context.Context, email string) (*domain.User, error) {
	if err := db.SimulateWrite(ctx); err != nil {
		return nil, err
	}
	
	user := &domain.User{
		ID:        uuidv7.New(),
		Email:     email,
		Status:    domain.UserStatusActive,
		Role:      domain.UserRoleUser,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	
	db.mu.Lock()
	db.users[user.ID] = user
	db.mu.Unlock()
	
	return user, nil
}

// GetUser retrieves a mock user.
func (db *MockDB) GetUser(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	if err := db.SimulateRead(ctx); err != nil {
		return nil, err
	}
	
	db.mu.RLock()
	user := db.users[id]
	db.mu.RUnlock()
	
	return user, nil
}

// CreateTransaction creates a mock transaction with durable commit.
func (db *MockDB) CreateTransaction(ctx context.Context, amount int64) (*domain.Transaction, error) {
	// Transactions use durable writes
	if err := db.SimulateDurableWrite(ctx); err != nil {
		return nil, err
	}
	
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
	
	db.mu.Lock()
	db.transactions[tx.ID] = tx
	db.mu.Unlock()
	
	return tx, nil
}

// Stats returns database statistics.
func (db *MockDB) Stats() map[string]any {
	return map[string]any{
		"read_count":  atomic.LoadInt64(&db.readCount),
		"write_count": atomic.LoadInt64(&db.writeCount),
		"users":       len(db.users),
		"transactions": len(db.transactions),
	}
}

// Server wraps the HTTP server with metrics.
type Server struct {
	db      *MockDB
	mux     *http.ServeMux
	metrics *ServerMetrics
}

// ServerMetrics tracks server performance.
type ServerMetrics struct {
	mu             sync.Mutex
	requestCount   int64
	totalLatencyUs int64
	startTime      time.Time
}

// NewServer creates a new test server.
func NewServer(db *MockDB) *Server {
	s := &Server{
		db:      db,
		mux:     http.NewServeMux(),
		metrics: &ServerMetrics{startTime: time.Now()},
	}
	s.setupRoutes()
	return s
}

func (s *Server) setupRoutes() {
	// Health check
	s.mux.HandleFunc("GET /health", s.wrapHandler(s.healthHandler))
	
	// Ready check
	s.mux.HandleFunc("GET /ready", s.wrapHandler(s.readyHandler))
	
	// Simulated API endpoints
	s.mux.HandleFunc("GET /api/v1/user/{id}", s.wrapHandler(s.getUserHandler))
	s.mux.HandleFunc("POST /api/v1/users", s.wrapHandler(s.createUserHandler))
	s.mux.HandleFunc("POST /api/v1/transactions", s.wrapHandler(s.createTransactionHandler))
	
	// Metrics endpoint
	s.mux.HandleFunc("GET /metrics", s.metricsHandler)
	
	// Stats endpoint
	s.mux.HandleFunc("GET /stats", s.statsHandler)
}

func (s *Server) wrapHandler(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		handler(w, r)
		latency := time.Since(start)
		
		atomic.AddInt64(&s.metrics.requestCount, 1)
		atomic.AddInt64(&s.metrics.totalLatencyUs, latency.Microseconds())
	}
}

func (s *Server) healthHandler(w http.ResponseWriter, r *http.Request) {
	// Simulate a quick DB ping
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Millisecond)
	defer cancel()
	
	if err := s.db.SimulateRead(ctx); err != nil {
		http.Error(w, `{"status":"unhealthy"}`, http.StatusServiceUnavailable)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"healthy"}`))
}

func (s *Server) readyHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"status":"ready"}`))
}

func (s *Server) getUserHandler(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	
	user, err := s.db.GetUser(r.Context(), id)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	
	if user == nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(user)
}

func (s *Server) createUserHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// Generate random email for testing
		b := make([]byte, 8)
		rand.Read(b)
		req.Email = hex.EncodeToString(b) + "@test.com"
	}
	
	user, err := s.db.CreateUser(r.Context(), req.Email)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(user)
}

func (s *Server) createTransactionHandler(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount int64 `json:"amount"`
	}
	
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		req.Amount = 10000 // Default $100
	}
	
	tx, err := s.db.CreateTransaction(r.Context(), req.Amount)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(tx)
}

func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	count := atomic.LoadInt64(&s.metrics.requestCount)
	totalLatency := atomic.LoadInt64(&s.metrics.totalLatencyUs)
	elapsed := time.Since(s.metrics.startTime).Seconds()
	
	avgLatencyUs := int64(0)
	if count > 0 {
		avgLatencyUs = totalLatency / count
	}
	
	metrics := map[string]any{
		"uptime_seconds":     elapsed,
		"total_requests":     count,
		"requests_per_second": float64(count) / elapsed,
		"avg_latency_us":     avgLatencyUs,
		"avg_latency_ms":     float64(avgLatencyUs) / 1000,
		"goroutines":         runtime.NumGoroutine(),
	}
	
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	metrics["memory_alloc_mb"] = float64(memStats.Alloc) / 1024 / 1024
	metrics["memory_sys_mb"] = float64(memStats.Sys) / 1024 / 1024
	
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(metrics)
}

func (s *Server) statsHandler(w http.ResponseWriter, r *http.Request) {
	stats := s.db.Stats()
	
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(stats)
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func main() {
	// Configurable simulated latencies
	readLatency := 100 * time.Microsecond  // 0.1ms for reads
	writeLatency := 200 * time.Microsecond // 0.2ms for async writes (durable = 0.4ms)
	
	db := NewMockDB(readLatency, writeLatency)
	server := NewServer(db)
	
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	
	httpServer := &http.Server{
		Addr:         ":" + port,
		Handler:      server.Handler(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	
	// Start server
	go func() {
		log.Printf("🧪 Test server starting on port %s", port)
		log.Printf("   Simulated read latency:  %v", readLatency)
		log.Printf("   Simulated write latency: %v (durable: %v)", writeLatency, writeLatency*2)
		log.Println()
		log.Println("Endpoints:")
		log.Println("   GET  /health              - Health check")
		log.Println("   GET  /ready               - Readiness check")
		log.Println("   GET  /api/v1/user/{id}    - Get user")
		log.Println("   POST /api/v1/users        - Create user")
		log.Println("   POST /api/v1/transactions - Create transaction")
		log.Println("   GET  /metrics             - Server metrics")
		log.Println("   GET  /stats               - Database stats")
		log.Println()
		
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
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
	
	httpServer.Shutdown(ctx)
	
	// Print final stats
	fmt.Println("\n📊 Final Statistics:")
	stats := db.Stats()
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(stats)
}
