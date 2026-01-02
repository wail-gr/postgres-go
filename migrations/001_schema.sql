-- PayMora High-Performance Fintech Backend
-- PostgreSQL 16+ Schema with UUID v7 and Partitioning
-- Designed for 25k Write TPS / 30k Read RPS with sub-3ms latency

-- ============================================================================
-- EXTENSIONS
-- ============================================================================

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- ============================================================================
-- UUID v7 GENERATION FUNCTION
-- ============================================================================
-- UUID v7 is time-ordered, preventing B-Tree fragmentation on inserts

CREATE OR REPLACE FUNCTION generate_uuid_v7()
RETURNS uuid AS $$
DECLARE
    unix_ts_ms bigint;
    uuid_bytes bytea;
BEGIN
    -- Get current Unix timestamp in milliseconds
    unix_ts_ms := (EXTRACT(EPOCH FROM clock_timestamp()) * 1000)::bigint;
    
    -- Build UUID v7: 48-bit timestamp + 4-bit version + 12-bit rand_a + 2-bit variant + 62-bit rand_b
    uuid_bytes := 
        -- First 6 bytes: 48-bit timestamp (big-endian)
        substring(int8send(unix_ts_ms) from 3 for 6)
        -- Next 2 bytes: version (7) + rand_a
        || set_byte(gen_random_bytes(2), 0, (get_byte(gen_random_bytes(1), 0) & x'0F'::int) | x'70'::int)
        -- Next 8 bytes: variant (10) + rand_b
        || set_byte(gen_random_bytes(8), 0, (get_byte(gen_random_bytes(1), 0) & x'3F'::int) | x'80'::int);
    
    RETURN encode(uuid_bytes, 'hex')::uuid;
END;
$$ LANGUAGE plpgsql VOLATILE;

-- ============================================================================
-- TABLE: users (Identity Core)
-- ============================================================================

CREATE TABLE users (
    id              uuid PRIMARY KEY DEFAULT generate_uuid_v7(),
    email           varchar(255) NOT NULL,
    phone           varchar(20),
    password_hash   varchar(255) NOT NULL,
    first_name      varchar(100),
    last_name       varchar(100),
    status          varchar(20) NOT NULL DEFAULT 'pending_verification',
    role            varchar(20) NOT NULL DEFAULT 'user',
    metadata        jsonb DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    
    CONSTRAINT users_email_unique UNIQUE (email),
    CONSTRAINT users_phone_unique UNIQUE (phone),
    CONSTRAINT users_status_check CHECK (status IN ('pending_verification', 'active', 'suspended', 'closed')),
    CONSTRAINT users_role_check CHECK (role IN ('user', 'merchant', 'admin', 'support'))
);

-- Indices for users (high-frequency lookups)
CREATE INDEX idx_users_email ON users (email);
CREATE INDEX idx_users_phone ON users (phone) WHERE phone IS NOT NULL;
CREATE INDEX idx_users_status ON users (status);
CREATE INDEX idx_users_created_at ON users (created_at DESC);

-- ============================================================================
-- TABLE: kyc_verification (Linked to users)
-- ============================================================================

CREATE TABLE kyc_verification (
    id                  uuid PRIMARY KEY DEFAULT generate_uuid_v7(),
    user_id             uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    verification_type   varchar(50) NOT NULL,
    status              varchar(20) NOT NULL DEFAULT 'pending',
    document_type       varchar(50),
    document_number     varchar(100),
    document_country    char(2),
    verified_at         timestamptz,
    expires_at          timestamptz,
    rejection_reason    text,
    risk_score          smallint,
    metadata            jsonb DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    
    CONSTRAINT kyc_status_check CHECK (status IN ('pending', 'in_review', 'approved', 'rejected', 'expired')),
    CONSTRAINT kyc_risk_score_check CHECK (risk_score IS NULL OR (risk_score >= 0 AND risk_score <= 100))
);

-- Indices for kyc_verification
CREATE INDEX idx_kyc_user_id ON kyc_verification (user_id);
CREATE INDEX idx_kyc_status ON kyc_verification (status);
CREATE INDEX idx_kyc_user_status ON kyc_verification (user_id, status);

-- ============================================================================
-- TABLE: user_accounts (Lightweight logical containers)
-- ============================================================================

CREATE TABLE user_accounts (
    id              uuid PRIMARY KEY DEFAULT generate_uuid_v7(),
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    account_type    varchar(20) NOT NULL DEFAULT 'main',
    currency        char(3) NOT NULL DEFAULT 'USD',
    balance         bigint NOT NULL DEFAULT 0,  -- Store as cents/smallest unit
    available       bigint NOT NULL DEFAULT 0,
    pending         bigint NOT NULL DEFAULT 0,
    status          varchar(20) NOT NULL DEFAULT 'active',
    is_default      boolean NOT NULL DEFAULT false,
    metadata        jsonb DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    
    CONSTRAINT accounts_balance_non_negative CHECK (balance >= 0),
    CONSTRAINT accounts_available_non_negative CHECK (available >= 0),
    CONSTRAINT accounts_status_check CHECK (status IN ('active', 'frozen', 'closed')),
    CONSTRAINT accounts_type_check CHECK (account_type IN ('main', 'savings', 'business', 'escrow'))
);

-- Indices for user_accounts
CREATE INDEX idx_accounts_user_id ON user_accounts (user_id);
CREATE INDEX idx_accounts_user_currency ON user_accounts (user_id, currency);
CREATE INDEX idx_accounts_user_default ON user_accounts (user_id) WHERE is_default = true;

-- ============================================================================
-- TABLE: transactions (Partitioned by RANGE on created_at - Monthly)
-- ============================================================================

CREATE TABLE transactions (
    id                  uuid NOT NULL DEFAULT generate_uuid_v7(),
    reference_id        varchar(50) NOT NULL,
    source_account_id   uuid,
    dest_account_id     uuid,
    transaction_type    varchar(30) NOT NULL,
    amount              bigint NOT NULL,
    currency            char(3) NOT NULL,
    fee                 bigint NOT NULL DEFAULT 0,
    status              varchar(20) NOT NULL DEFAULT 'pending',
    description         text,
    idempotency_key     varchar(64),
    metadata            jsonb DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now(),
    completed_at        timestamptz,
    
    CONSTRAINT transactions_pkey PRIMARY KEY (id, created_at),
    CONSTRAINT transactions_amount_positive CHECK (amount > 0),
    CONSTRAINT transactions_fee_non_negative CHECK (fee >= 0),
    CONSTRAINT transactions_status_check CHECK (status IN ('pending', 'processing', 'completed', 'failed', 'reversed')),
    CONSTRAINT transactions_type_check CHECK (transaction_type IN (
        'deposit', 'withdrawal', 'transfer', 'payment', 'refund', 'fee', 'adjustment'
    ))
) PARTITION BY RANGE (created_at);

-- Indices for transactions (applied to all partitions)
CREATE INDEX idx_txn_reference ON transactions (reference_id);
CREATE INDEX idx_txn_source ON transactions (source_account_id, created_at DESC) WHERE source_account_id IS NOT NULL;
CREATE INDEX idx_txn_dest ON transactions (dest_account_id, created_at DESC) WHERE dest_account_id IS NOT NULL;
CREATE INDEX idx_txn_status ON transactions (status) WHERE status != 'completed';
CREATE INDEX idx_txn_idempotency ON transactions (idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX idx_txn_created ON transactions (created_at DESC);

-- ============================================================================
-- TABLE: audit_logs (Partitioned by RANGE on created_at - Daily)
-- ============================================================================

CREATE TABLE audit_logs (
    id              uuid NOT NULL DEFAULT generate_uuid_v7(),
    actor_id        uuid,
    actor_type      varchar(20) NOT NULL DEFAULT 'user',
    action          varchar(50) NOT NULL,
    resource_type   varchar(50) NOT NULL,
    resource_id     uuid,
    ip_address      inet,
    user_agent      text,
    old_values      jsonb,
    new_values      jsonb,
    metadata        jsonb DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    
    CONSTRAINT audit_logs_pkey PRIMARY KEY (id, created_at),
    CONSTRAINT audit_actor_type_check CHECK (actor_type IN ('user', 'system', 'admin', 'api'))
) PARTITION BY RANGE (created_at);

-- Indices for audit_logs (applied to all partitions)
CREATE INDEX idx_audit_actor ON audit_logs (actor_id, created_at DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_resource ON audit_logs (resource_type, resource_id, created_at DESC);
CREATE INDEX idx_audit_action ON audit_logs (action, created_at DESC);
CREATE INDEX idx_audit_created ON audit_logs (created_at DESC);

-- ============================================================================
-- TABLE: sessions (High I/O, optimized indices)
-- ============================================================================

CREATE TABLE sessions (
    id              uuid PRIMARY KEY DEFAULT generate_uuid_v7(),
    user_id         uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash      varchar(64) NOT NULL,
    refresh_hash    varchar(64),
    ip_address      inet,
    user_agent      text,
    device_id       varchar(64),
    expires_at      timestamptz NOT NULL,
    refresh_expires timestamptz,
    last_active_at  timestamptz NOT NULL DEFAULT now(),
    revoked         boolean NOT NULL DEFAULT false,
    revoked_at      timestamptz,
    metadata        jsonb DEFAULT '{}',
    created_at      timestamptz NOT NULL DEFAULT now(),
    
    CONSTRAINT sessions_token_unique UNIQUE (token_hash)
);

-- Indices for sessions (critical for auth performance)
CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_token ON sessions (token_hash) WHERE revoked = false;
CREATE INDEX idx_sessions_expires ON sessions (expires_at) WHERE revoked = false;
CREATE INDEX idx_sessions_user_active ON sessions (user_id, last_active_at DESC) WHERE revoked = false;

-- Partial index for cleanup
CREATE INDEX idx_sessions_cleanup ON sessions (expires_at) WHERE revoked = false AND expires_at < now();

-- ============================================================================
-- UPDATED_AT TRIGGER FUNCTION
-- ============================================================================

CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Apply triggers
CREATE TRIGGER tr_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER tr_kyc_updated_at BEFORE UPDATE ON kyc_verification
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();

CREATE TRIGGER tr_accounts_updated_at BEFORE UPDATE ON user_accounts
    FOR EACH ROW EXECUTE FUNCTION update_updated_at_column();
