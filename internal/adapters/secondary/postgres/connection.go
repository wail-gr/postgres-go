// Package postgres provides PostgreSQL database adapters using pgx/v5.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PoolConfig contains configuration for the connection pool.
type PoolConfig struct {
	// DatabaseURL is the PostgreSQL connection string.
	// Format: postgres://user:password@host:port/database?sslmode=prefer
	DatabaseURL string

	// MaxConns is the maximum number of connections in the pool.
	// For high-throughput applications with PgBouncer, keep this moderate.
	MaxConns int32

	// MinConns is the minimum number of connections to maintain.
	MinConns int32

	// MaxConnLifetime is the maximum lifetime of a connection.
	MaxConnLifetime time.Duration

	// MaxConnIdleTime is the maximum time a connection can be idle.
	MaxConnIdleTime time.Duration

	// HealthCheckPeriod is how often to check connection health.
	HealthCheckPeriod time.Duration
}

// ConnectionPool wraps pgxpool.Pool with additional functionality.
type ConnectionPool struct {
	pool   *pgxpool.Pool
	config PoolConfig
}

// NewConnectionPool creates a new connection pool with optimized settings.
func NewConnectionPool(ctx context.Context, cfg PoolConfig) (*ConnectionPool, error) {
	// Parse the connection string
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database URL: %w", err)
	}

	// Apply pool settings
	if cfg.MaxConns > 0 {
		poolConfig.MaxConns = cfg.MaxConns
	} else {
		poolConfig.MaxConns = 50 // Default for high-throughput
	}

	if cfg.MinConns > 0 {
		poolConfig.MinConns = cfg.MinConns
	} else {
		poolConfig.MinConns = 10
	}

	if cfg.MaxConnLifetime > 0 {
		poolConfig.MaxConnLifetime = cfg.MaxConnLifetime
	} else {
		poolConfig.MaxConnLifetime = time.Hour
	}

	if cfg.MaxConnIdleTime > 0 {
		poolConfig.MaxConnIdleTime = cfg.MaxConnIdleTime
	} else {
		poolConfig.MaxConnIdleTime = 30 * time.Minute
	}

	if cfg.HealthCheckPeriod > 0 {
		poolConfig.HealthCheckPeriod = cfg.HealthCheckPeriod
	} else {
		poolConfig.HealthCheckPeriod = 30 * time.Second
	}

	// Configure connection-level settings
	poolConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol

	// Create the pool
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	return &ConnectionPool{
		pool:   pool,
		config: cfg,
	}, nil
}

// Pool returns the underlying pgxpool.Pool.
func (cp *ConnectionPool) Pool() *pgxpool.Pool {
	return cp.pool
}

// Ping verifies database connectivity.
func (cp *ConnectionPool) Ping(ctx context.Context) error {
	return cp.pool.Ping(ctx)
}

// Close closes all connections in the pool.
func (cp *ConnectionPool) Close() {
	cp.pool.Close()
}

// Acquire gets a connection from the pool.
func (cp *ConnectionPool) Acquire(ctx context.Context) (*pgxpool.Conn, error) {
	return cp.pool.Acquire(ctx)
}

// Exec executes a query that doesn't return rows.
func (cp *ConnectionPool) Exec(ctx context.Context, sql string, args ...any) error {
	_, err := cp.pool.Exec(ctx, sql, args...)
	return err
}

// Query executes a query that returns rows.
func (cp *ConnectionPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return cp.pool.Query(ctx, sql, args...)
}

// QueryRow executes a query that returns a single row.
func (cp *ConnectionPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return cp.pool.QueryRow(ctx, sql, args...)
}

// BeginTx starts a new transaction.
func (cp *ConnectionPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	return cp.pool.BeginTx(ctx, opts)
}

// Stats returns pool statistics.
func (cp *ConnectionPool) Stats() *pgxpool.Stat {
	return cp.pool.Stat()
}

// StatsJSON returns pool statistics as a map.
func (cp *ConnectionPool) StatsJSON() map[string]any {
	stats := cp.pool.Stat()
	return map[string]any{
		"total_conns":          stats.TotalConns(),
		"acquired_conns":       stats.AcquiredConns(),
		"idle_conns":           stats.IdleConns(),
		"constructing_conns":   stats.ConstructingConns(),
		"max_conns":            stats.MaxConns(),
		"acquire_count":        stats.AcquireCount(),
		"acquire_duration_ms":  stats.AcquireDuration().Milliseconds(),
		"empty_acquire_count":  stats.EmptyAcquireCount(),
		"canceled_acquire_count": stats.CanceledAcquireCount(),
	}
}
