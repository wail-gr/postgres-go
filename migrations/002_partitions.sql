-- PayMora Partition Management
-- Creates initial partitions and management functions

-- ============================================================================
-- TRANSACTIONS PARTITIONS (Monthly)
-- ============================================================================

-- Create partitions for current year and next 3 months
CREATE TABLE transactions_y2026m01 PARTITION OF transactions
    FOR VALUES FROM ('2026-01-01') TO ('2026-02-01');

CREATE TABLE transactions_y2026m02 PARTITION OF transactions
    FOR VALUES FROM ('2026-02-01') TO ('2026-03-01');

CREATE TABLE transactions_y2026m03 PARTITION OF transactions
    FOR VALUES FROM ('2026-03-01') TO ('2026-04-01');

CREATE TABLE transactions_y2026m04 PARTITION OF transactions
    FOR VALUES FROM ('2026-04-01') TO ('2026-05-01');

-- ============================================================================
-- AUDIT_LOGS PARTITIONS (Daily)
-- ============================================================================

-- Create partitions for current week
CREATE TABLE audit_logs_20260101 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-01') TO ('2026-01-02');

CREATE TABLE audit_logs_20260102 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-02') TO ('2026-01-03');

CREATE TABLE audit_logs_20260103 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-03') TO ('2026-01-04');

CREATE TABLE audit_logs_20260104 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-04') TO ('2026-01-05');

CREATE TABLE audit_logs_20260105 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-05') TO ('2026-01-06');

CREATE TABLE audit_logs_20260106 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-06') TO ('2026-01-07');

CREATE TABLE audit_logs_20260107 PARTITION OF audit_logs
    FOR VALUES FROM ('2026-01-07') TO ('2026-01-08');

-- ============================================================================
-- PARTITION MANAGEMENT FUNCTIONS
-- ============================================================================

-- Function to create monthly transaction partitions
CREATE OR REPLACE FUNCTION create_transactions_partition(target_date date)
RETURNS void AS $$
DECLARE
    partition_name text;
    start_date date;
    end_date date;
BEGIN
    start_date := date_trunc('month', target_date)::date;
    end_date := (start_date + interval '1 month')::date;
    partition_name := 'transactions_y' || to_char(start_date, 'YYYY') || 'm' || to_char(start_date, 'MM');
    
    IF NOT EXISTS (
        SELECT 1 FROM pg_class WHERE relname = partition_name
    ) THEN
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF transactions FOR VALUES FROM (%L) TO (%L)',
            partition_name, start_date, end_date
        );
        RAISE NOTICE 'Created partition: %', partition_name;
    END IF;
END;
$$ LANGUAGE plpgsql;

-- Function to create daily audit_logs partitions
CREATE OR REPLACE FUNCTION create_audit_logs_partition(target_date date)
RETURNS void AS $$
DECLARE
    partition_name text;
    start_date date;
    end_date date;
BEGIN
    start_date := target_date;
    end_date := target_date + interval '1 day';
    partition_name := 'audit_logs_' || to_char(start_date, 'YYYYMMDD');
    
    IF NOT EXISTS (
        SELECT 1 FROM pg_class WHERE relname = partition_name
    ) THEN
        EXECUTE format(
            'CREATE TABLE %I PARTITION OF audit_logs FOR VALUES FROM (%L) TO (%L)',
            partition_name, start_date, end_date
        );
        RAISE NOTICE 'Created partition: %', partition_name;
    END IF;
END;
$$ LANGUAGE plpgsql;

-- Function to pre-create partitions (call daily via cron)
CREATE OR REPLACE FUNCTION maintain_partitions()
RETURNS void AS $$
DECLARE
    i integer;
BEGIN
    -- Create next 3 months of transaction partitions
    FOR i IN 0..3 LOOP
        PERFORM create_transactions_partition(
            (date_trunc('month', current_date) + (i || ' months')::interval)::date
        );
    END LOOP;
    
    -- Create next 7 days of audit_log partitions
    FOR i IN 0..7 LOOP
        PERFORM create_audit_logs_partition(current_date + i);
    END LOOP;
END;
$$ LANGUAGE plpgsql;

-- Function to drop old audit_logs partitions (retention: 90 days)
CREATE OR REPLACE FUNCTION cleanup_old_audit_partitions(retention_days integer DEFAULT 90)
RETURNS integer AS $$
DECLARE
    partition_record record;
    dropped_count integer := 0;
    cutoff_date date;
BEGIN
    cutoff_date := current_date - retention_days;
    
    FOR partition_record IN
        SELECT inhrelid::regclass::text AS partition_name
        FROM pg_inherits
        WHERE inhparent = 'audit_logs'::regclass
    LOOP
        -- Extract date from partition name (audit_logs_YYYYMMDD)
        IF to_date(right(partition_record.partition_name, 8), 'YYYYMMDD') < cutoff_date THEN
            EXECUTE format('DROP TABLE %I', partition_record.partition_name);
            dropped_count := dropped_count + 1;
            RAISE NOTICE 'Dropped partition: %', partition_record.partition_name;
        END IF;
    END LOOP;
    
    RETURN dropped_count;
END;
$$ LANGUAGE plpgsql;

-- ============================================================================
-- COMMENTS
-- ============================================================================

COMMENT ON FUNCTION generate_uuid_v7() IS 'Generates time-ordered UUID v7 to prevent B-Tree fragmentation';
COMMENT ON FUNCTION create_transactions_partition(date) IS 'Creates a monthly partition for transactions table';
COMMENT ON FUNCTION create_audit_logs_partition(date) IS 'Creates a daily partition for audit_logs table';
COMMENT ON FUNCTION maintain_partitions() IS 'Pre-creates upcoming partitions. Call daily via pg_cron.';
COMMENT ON FUNCTION cleanup_old_audit_partitions(integer) IS 'Drops audit_logs partitions older than retention period';
