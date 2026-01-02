# Performance Tuning Guide

## PostgreSQL Configuration

### Memory Settings

```conf
# Shared memory for caching data pages
shared_buffers = 8GB                 # 25% of total RAM

# Per-query memory for sorts, hashes, joins
work_mem = 64MB                      # Careful: multiplied by max_connections

# Memory for maintenance operations
maintenance_work_mem = 2GB           # VACUUM, CREATE INDEX, etc.

# Query planner's estimate of available cache
effective_cache_size = 24GB          # 75% of total RAM
```

### WAL Configuration (Write-Ahead Log)

```conf
# WAL buffer size
wal_buffers = 64MB                   # Large buffer for write-heavy workloads

# Commit behavior - CRITICAL for performance
synchronous_commit = off             # Global default: async
                                     # Use SET LOCAL for critical transactions

# WAL compression
wal_compression = lz4                # Reduce WAL I/O

# Maximum WAL size before checkpoint
max_wal_size = 4GB                   # Larger = less frequent checkpoints
min_wal_size = 1GB                   # Keep WAL around for reuse
```

### Checkpoint Settings

```conf
# Time between automatic checkpoints
checkpoint_timeout = 15min           # Longer = better steady-state performance

# Spread checkpoint I/O over this fraction of checkpoint_timeout
checkpoint_completion_target = 0.9   # Smooth I/O pattern
```

### Query Planner (NVMe Optimized)

```conf
# Cost of random page fetch (lower = prefer index scans)
random_page_cost = 1.1               # NVMe: random ≈ sequential

# I/O parallelism
effective_io_concurrency = 200       # High concurrent I/O for NVMe

# Sequential page cost (baseline)
seq_page_cost = 1.0
```

### Autovacuum (Aggressive for High-Write)

```conf
autovacuum = on
autovacuum_naptime = 10s             # Check every 10 seconds
autovacuum_vacuum_threshold = 50     # Minimum tuples before vacuum
autovacuum_vacuum_scale_factor = 0.01  # 1% of table triggers vacuum
autovacuum_vacuum_cost_delay = 2ms   # Less throttling
autovacuum_vacuum_cost_limit = 1000  # Higher budget
autovacuum_max_workers = 6           # More parallel workers
```

## PgBouncer Configuration

### Pool Settings

```ini
[pgbouncer]
# Pool mode - CRITICAL choice
pool_mode = transaction              # Release after each transaction
                                     # Enables high connection reuse

# Connection limits
max_client_conn = 10000              # From application
default_pool_size = 100              # Actual PostgreSQL connections
min_pool_size = 20                   # Always keep warm connections
reserve_pool_size = 25               # Emergency pool
```

### Timeouts

```ini
# Client-side timeouts
client_login_timeout = 30
client_idle_timeout = 600            # 10 minutes

# Server-side timeouts
server_connect_timeout = 5
server_idle_timeout = 300            # 5 minutes
server_lifetime = 3600               # 1 hour
```

## Application-Level Optimizations

### Connection Pool (pgx)

```go
poolConfig.MaxConns = 50             # Match PostgreSQL capacity
poolConfig.MinConns = 10             # Warm connections
poolConfig.MaxConnLifetime = time.Hour
poolConfig.MaxConnIdleTime = 30 * time.Minute
poolConfig.HealthCheckPeriod = 30 * time.Second
```

### Query Patterns

**DO:**
```go
// Batch inserts
batch := &pgx.Batch{}
for _, item := range items {
    batch.Queue("INSERT INTO ...", item.Values...)
}
results := pool.SendBatch(ctx, batch)
```

**DON'T:**
```go
// Individual inserts in a loop
for _, item := range items {
    pool.Exec(ctx, "INSERT INTO ...", item.Values...)  // N round trips!
}
```

### Index Strategy

**High-frequency lookups:**
```sql
CREATE INDEX idx_users_email ON users (email);          -- Equality
CREATE INDEX idx_txn_created ON transactions (created_at DESC);  -- Range
```

**Covering indexes (index-only scans):**
```sql
CREATE INDEX idx_accounts_balance ON user_accounts (user_id, balance);
```

**Partial indexes (reduce index size):**
```sql
CREATE INDEX idx_sessions_active ON sessions (token_hash)
WHERE revoked = false;  -- Only non-revoked sessions
```

## Benchmarking

### Go Benchmarks

```bash
# Run all benchmarks
go test -bench=. -benchmem ./tests/benchmark/

# Run specific benchmark
go test -bench=BenchmarkUUIDv7 -benchmem ./tests/benchmark/
```

### Load Testing

```bash
# Quick test
go run cmd/loadtest/main.go -duration 10s -concurrency 50

# Full stress test
go run cmd/loadtest/main.go -duration 60s -concurrency 200 -warmup 10s
```

### PostgreSQL Query Analysis

```sql
-- Enable timing
\timing on

-- Explain plan
EXPLAIN (ANALYZE, BUFFERS, FORMAT TEXT) 
SELECT * FROM transactions WHERE source_account_id = $1;

-- Find slow queries
SELECT query, calls, mean_time, total_time
FROM pg_stat_statements
ORDER BY mean_time DESC
LIMIT 10;
```

## Monitoring Queries

### Connection Pool Status

```sql
SELECT 
    state,
    COUNT(*) as connections
FROM pg_stat_activity
GROUP BY state;
```

### Partition Statistics

```sql
SELECT 
    relname as partition,
    n_live_tup as rows,
    pg_size_pretty(pg_relation_size(oid)) as size
FROM pg_stat_user_tables
WHERE relname LIKE 'transactions_%'
ORDER BY relname;
```

### Vacuum Progress

```sql
SELECT 
    relname,
    n_dead_tup,
    last_autovacuum
FROM pg_stat_user_tables
WHERE n_dead_tup > 1000
ORDER BY n_dead_tup DESC;
```

## Troubleshooting

### High Latency

1. Check `synchronous_commit` setting
2. Verify connection pool not exhausted
3. Look for table bloat (vacuum lag)
4. Check for lock contention

### Connection Exhaustion

1. Increase `max_client_conn` in PgBouncer
2. Reduce connection timeouts
3. Check for connection leaks in application
4. Enable `log_connections` temporarily

### Write Throughput Degradation

1. Check WAL disk I/O (separate disk recommended)
2. Increase `wal_buffers`
3. Extend `checkpoint_timeout`
4. Verify autovacuum is keeping up
