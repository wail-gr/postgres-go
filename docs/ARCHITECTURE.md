# Architecture Documentation

## Overview

PayMora is designed as a high-performance fintech backend following **Clean Architecture** (Hexagonal Architecture) principles. This ensures separation of concerns, testability, and flexibility to swap implementations.

## Design Principles

### 1. UUID v7 for Primary Keys

**Problem:** Standard UUID v4 causes B-Tree fragmentation due to random distribution, leading to:
- Index page splits
- Poor cache locality
- Degraded insert performance under high load

**Solution:** UUID v7 is time-ordered (48-bit timestamp prefix), providing:
- Sequential inserts that append to B-Tree leaves
- Better cache utilization
- 2-3x improved insert throughput

```
UUID v7 Format:
┌──────────────────────────────────────────────────────────────┐
│ 48-bit timestamp │ 4-bit ver │ 12-bit rand │ 2-bit var │ 62-bit rand │
└──────────────────────────────────────────────────────────────┘
```

### 2. Hybrid Durability Model

**Problem:** Full ACID compliance (`synchronous_commit=on`) adds ~2-5ms latency per write due to WAL fsync.

**Solution:** Hybrid approach:

| Operation Type | Durability | Latency | Risk |
|---------------|------------|---------|------|
| Financial transactions | `synchronous_commit=on` | ~2-5ms | None - data guaranteed |
| Audit logs | `synchronous_commit=off` | <1ms | May lose last ~3 WAL segments on crash |
| Sessions | `synchronous_commit=off` | <1ms | Acceptable - sessions are regenerated |

```go
// Fast path (default)
durability.ExecuteInTx(ctx, pool, func(tx pgx.Tx) error {
    // Audit logs, sessions - async commit
})

// Safe path (explicit)
durability.WithDurability(ctx, pool, func(tx pgx.Tx) error {
    // Financial transactions - sync commit
    tx.Exec(ctx, "SET LOCAL synchronous_commit = on")
})
```

### 3. Table Partitioning

High-volume tables use declarative partitioning:

**Transactions (Monthly):**
- Enables efficient pruning of old data
- Parallel query execution across partitions
- Simplified archival (detach old partitions)

**Audit Logs (Daily):**
- Fast retention management
- Drop entire partitions instead of DELETE
- Reduced vacuum overhead

```sql
CREATE TABLE transactions (...) PARTITION BY RANGE (created_at);
CREATE TABLE audit_logs (...) PARTITION BY RANGE (created_at);
```

Partition maintenance runs via `pg_cron`:
```sql
SELECT maintain_partitions(); -- Creates future partitions
SELECT cleanup_old_audit_partitions(90); -- 90-day retention
```

### 4. Connection Management

**Application → PgBouncer → PostgreSQL**

| Component | Connections | Purpose |
|-----------|-------------|---------|
| Application | Unlimited | Handles all client requests |
| PgBouncer | 10,000 max | Connection multiplexing |
| PostgreSQL | 200 max | Actual DB connections |

PgBouncer in `transaction` mode releases connections after each transaction, enabling high connection reuse.

## Layer Responsibilities

### Domain Layer (`internal/core/domain/`)
- Pure business entities
- No external dependencies
- Validation logic

### Ports Layer (`internal/core/ports/`)
- Interface definitions (contracts)
- Repository interfaces
- Service interfaces

### Adapters Layer (`internal/adapters/`)

**Primary Adapters (Driving):**
- HTTP handlers
- gRPC handlers (future)
- CLI commands

**Secondary Adapters (Driven):**
- PostgreSQL repositories
- Redis cache (future)
- External APIs (future)

### Package Layer (`pkg/`)
- Shared utilities
- Cross-cutting concerns
- No domain logic

## Data Flow

```
HTTP Request
     │
     ▼
┌─────────────┐
│ HTTP Handler│ (Primary Adapter)
└─────────────┘
     │
     ▼
┌─────────────┐
│   Service   │ (Business Logic)
└─────────────┘
     │
     ▼
┌─────────────┐
│ Repository  │ (Port Interface)
└─────────────┘
     │
     ▼
┌─────────────┐
│  Postgres   │ (Secondary Adapter)
└─────────────┘
     │
     ▼
┌─────────────┐
│  PgBouncer  │ (Connection Pool)
└─────────────┘
     │
     ▼
┌─────────────┐
│ PostgreSQL  │ (Database)
└─────────────┘
```

## Performance Considerations

### Hot Path Optimizations
1. **Connection pooling** - Avoid connection overhead
2. **Prepared statements** - Reduce parse time
3. **Batch operations** - Reduce round trips
4. **Async commit** - Eliminate fsync latency for non-critical writes

### Cold Path Optimizations
1. **Partitioning** - Query only relevant partitions
2. **Covering indexes** - Index-only scans
3. **JSONB selective indexing** - Only index frequently queried keys

## Scaling Strategy

### Vertical Scaling
- Increase PostgreSQL resources
- Tune shared_buffers, work_mem
- Add more PgBouncer capacity

### Horizontal Scaling (Future)
- Read replicas for read-heavy workloads
- Sharding by user_id or region
- Connection proxy (e.g., Citus, Vitess)

## Monitoring Points

| Metric | Target | Alert Threshold |
|--------|--------|-----------------|
| P99 Latency | <3ms | >10ms |
| Error Rate | <0.1% | >1% |
| Connection Pool Utilization | <80% | >90% |
| WAL Write Rate | Baseline | >2x baseline |
| Autovacuum Lag | <10k tuples | >100k tuples |
