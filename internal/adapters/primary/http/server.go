// Package http provides a high-performance HTTP server using fasthttp.
// Achieves zero-allocation request handling for maximum throughput.
package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"github.com/paymora/backend/pkg/metrics"
	"github.com/paymora/backend/pkg/pool"
	"github.com/valyala/fasthttp"
)

// Server is a high-performance HTTP server.
type Server struct {
	server     *fasthttp.Server
	router     *Router
	metrics    *metrics.ServerMetrics
	addr       string
	isRunning  int32
	shutdownCh chan struct{}
}

// Config holds server configuration.
type Config struct {
	// Addr is the address to listen on (e.g., ":8080")
	Addr string

	// ReadTimeout is the maximum duration for reading the full request.
	ReadTimeout time.Duration

	// WriteTimeout is the maximum duration for writing the response.
	WriteTimeout time.Duration

	// IdleTimeout is the maximum duration to wait for the next request.
	IdleTimeout time.Duration

	// MaxConnsPerIP limits connections per IP. 0 = unlimited.
	MaxConnsPerIP int

	// MaxRequestsPerConn limits requests per connection. 0 = unlimited.
	MaxRequestsPerConn int

	// MaxRequestBodySize limits request body size in bytes.
	MaxRequestBodySize int

	// Concurrency is the maximum number of concurrent connections.
	Concurrency int

	// DisableKeepalive disables keep-alive connections.
	DisableKeepalive bool

	// Name is the server name sent in the Server header.
	Name string
}

// DefaultConfig returns the default high-performance configuration.
func DefaultConfig() Config {
	return Config{
		Addr:               ":8080",
		ReadTimeout:        5 * time.Second,
		WriteTimeout:       5 * time.Second,
		IdleTimeout:        60 * time.Second,
		MaxConnsPerIP:      0,
		MaxRequestsPerConn: 0,
		MaxRequestBodySize: 4 * 1024 * 1024, // 4MB
		Concurrency:        256 * 1024,       // 256K concurrent connections
		DisableKeepalive:   false,
		Name:               "PayMora",
	}
}

// NewServer creates a new high-performance HTTP server.
func NewServer(cfg Config) *Server {
	s := &Server{
		router:     NewRouter(),
		metrics:    metrics.NewServerMetrics(),
		addr:       cfg.Addr,
		shutdownCh: make(chan struct{}),
	}

	s.server = &fasthttp.Server{
		Handler:                       s.handleRequest,
		Name:                          cfg.Name,
		ReadTimeout:                   cfg.ReadTimeout,
		WriteTimeout:                  cfg.WriteTimeout,
		IdleTimeout:                   cfg.IdleTimeout,
		MaxConnsPerIP:                 cfg.MaxConnsPerIP,
		MaxRequestsPerConn:            cfg.MaxRequestsPerConn,
		MaxRequestBodySize:            cfg.MaxRequestBodySize,
		Concurrency:                   cfg.Concurrency,
		DisableKeepalive:              cfg.DisableKeepalive,
		DisableHeaderNamesNormalizing: true,
		NoDefaultServerHeader:         false,
		NoDefaultDate:                 false,
		NoDefaultContentType:          false,
		ReduceMemoryUsage:             false, // Keep false for performance
		TCPKeepalive:                  true,
		TCPKeepalivePeriod:            60 * time.Second,
	}

	// Register default routes
	s.registerDefaultRoutes()

	return s
}

// Router returns the server's router for registering routes.
func (s *Server) Router() *Router {
	return s.router
}

// Metrics returns the server's metrics.
func (s *Server) Metrics() *metrics.ServerMetrics {
	return s.metrics
}

// registerDefaultRoutes registers health and metrics endpoints.
func (s *Server) registerDefaultRoutes() {
	s.router.GET("/health", s.healthHandler)
	s.router.GET("/ready", s.readyHandler)
	s.router.GET("/metrics", s.metricsHandler)
}

// handleRequest is the main request handler with metrics.
func (s *Server) handleRequest(ctx *fasthttp.RequestCtx) {
	start := time.Now()
	s.metrics.ActiveConns.Inc()
	defer s.metrics.ActiveConns.Dec()

	// Record bytes in
	s.metrics.BytesIn.Add(int64(ctx.Request.Header.ContentLength()))

	// Route the request
	s.router.Handler(ctx)

	// Record metrics
	latency := time.Since(start)
	success := ctx.Response.StatusCode() >= 200 && ctx.Response.StatusCode() < 400
	s.metrics.RecordRequest(latency, success)

	// Record bytes out
	s.metrics.BytesOut.Add(int64(len(ctx.Response.Body())))
}

// healthHandler handles GET /health
func (s *Server) healthHandler(ctx *fasthttp.RequestCtx) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyString(`{"status":"healthy"}`)
}

// readyHandler handles GET /ready
func (s *Server) readyHandler(ctx *fasthttp.RequestCtx) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBodyString(`{"status":"ready"}`)
}

// metricsHandler handles GET /metrics
func (s *Server) metricsHandler(ctx *fasthttp.RequestCtx) {
	buf := pool.GetMediumBuffer()
	defer pool.PutMediumBuffer(buf)

	stats := s.metrics.Stats()
	
	// Simple JSON encoding to avoid allocation
	buf.WriteString(`{"uptime_seconds":`)
	fmt.Fprintf(buf, "%.2f", stats["uptime_seconds"])
	buf.WriteString(`,"total_requests":`)
	fmt.Fprintf(buf, "%d", stats["total_requests"])
	buf.WriteString(`,"success_requests":`)
	fmt.Fprintf(buf, "%d", stats["success_requests"])
	buf.WriteString(`,"error_requests":`)
	fmt.Fprintf(buf, "%d", stats["error_requests"])
	buf.WriteString(`,"requests_per_second":`)
	fmt.Fprintf(buf, "%.2f", stats["requests_per_second"])
	buf.WriteString(`,"active_connections":`)
	fmt.Fprintf(buf, "%d", stats["active_connections"])
	buf.WriteString(`}`)

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBody(buf.Bytes())
}

// Start starts the server.
func (s *Server) Start() error {
	if !atomic.CompareAndSwapInt32(&s.isRunning, 0, 1) {
		return fmt.Errorf("server already running")
	}

	log.Printf("🚀 PayMora server starting on %s", s.addr)
	return s.server.ListenAndServe(s.addr)
}

// StartAsync starts the server in a goroutine.
func (s *Server) StartAsync() error {
	if !atomic.CompareAndSwapInt32(&s.isRunning, 0, 1) {
		return fmt.Errorf("server already running")
	}

	go func() {
		log.Printf("🚀 PayMora server starting on %s", s.addr)
		if err := s.server.ListenAndServe(s.addr); err != nil {
			log.Printf("Server error: %v", err)
		}
		close(s.shutdownCh)
	}()

	return nil
}

// Shutdown gracefully shuts down the server.
func (s *Server) Shutdown(ctx context.Context) error {
	if !atomic.CompareAndSwapInt32(&s.isRunning, 1, 0) {
		return nil
	}

	log.Println("Shutting down server...")
	return s.server.Shutdown()
}

// Wait waits for the server to shut down.
func (s *Server) Wait() {
	<-s.shutdownCh
}

// Router handles HTTP routing with zero allocations.
type Router struct {
	routes map[string]map[string]fasthttp.RequestHandler // method -> path -> handler
}

// NewRouter creates a new router.
func NewRouter() *Router {
	return &Router{
		routes: make(map[string]map[string]fasthttp.RequestHandler),
	}
}

// Handle registers a handler for a method and path.
func (r *Router) Handle(method, path string, handler fasthttp.RequestHandler) {
	if r.routes[method] == nil {
		r.routes[method] = make(map[string]fasthttp.RequestHandler)
	}
	r.routes[method][path] = handler
}

// GET registers a GET handler.
func (r *Router) GET(path string, handler fasthttp.RequestHandler) {
	r.Handle("GET", path, handler)
}

// POST registers a POST handler.
func (r *Router) POST(path string, handler fasthttp.RequestHandler) {
	r.Handle("POST", path, handler)
}

// PUT registers a PUT handler.
func (r *Router) PUT(path string, handler fasthttp.RequestHandler) {
	r.Handle("PUT", path, handler)
}

// DELETE registers a DELETE handler.
func (r *Router) DELETE(path string, handler fasthttp.RequestHandler) {
	r.Handle("DELETE", path, handler)
}

// PATCH registers a PATCH handler.
func (r *Router) PATCH(path string, handler fasthttp.RequestHandler) {
	r.Handle("PATCH", path, handler)
}

// Handler returns the main request handler.
func (r *Router) Handler(ctx *fasthttp.RequestCtx) {
	method := string(ctx.Method())
	path := string(ctx.Path())

	if handlers, ok := r.routes[method]; ok {
		if handler, ok := handlers[path]; ok {
			handler(ctx)
			return
		}
	}

	// 404 Not Found
	ctx.SetStatusCode(fasthttp.StatusNotFound)
	ctx.SetContentType("application/json")
	ctx.SetBodyString(`{"error":"not found"}`)
}

// JSON writes a JSON response.
func JSON(ctx *fasthttp.RequestCtx, statusCode int, v any) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(statusCode)

	// Use sonic for encoding if available
	data, err := MarshalJSON(v)
	if err != nil {
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.SetBodyString(`{"error":"json encoding failed"}`)
		return
	}
	ctx.SetBody(data)
}

// Error writes an error response.
func Error(ctx *fasthttp.RequestCtx, statusCode int, message string) {
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(statusCode)
	
	buf := pool.GetSmallBuffer()
	defer pool.PutSmallBuffer(buf)
	
	buf.WriteString(`{"error":"`)
	buf.WriteString(message)
	buf.WriteString(`"}`)
	
	ctx.SetBody(buf.Bytes())
}

// MarshalJSON marshals v to JSON.
func MarshalJSON(v any) ([]byte, error) {
	return json.Marshal(v)
}
