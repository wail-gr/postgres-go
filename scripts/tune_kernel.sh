#!/bin/bash
# =============================================================================
# PayMora Linux Kernel Tuning Script
# Optimized for High-Throughput, Low-Latency Network Applications
# Target: 150K+ RPS with <3ms P99 latency
# =============================================================================
#
# Run as root: sudo ./tune_kernel.sh
#
# IMPORTANT: These settings are for bare-metal Linux servers.
# Review and adjust values based on your specific hardware.
# =============================================================================

set -e

echo "🔧 PayMora Kernel Tuning Script"
echo "================================"

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo "❌ Please run as root: sudo $0"
    exit 1
fi

echo "📝 Backing up current sysctl settings..."
sysctl -a > /tmp/sysctl_backup_$(date +%Y%m%d_%H%M%S).conf 2>/dev/null || true

echo ""
echo "🌐 Applying Network Stack Optimizations..."

# =============================================================================
# NETWORK CORE SETTINGS
# =============================================================================

# Maximum number of connections that can be queued for acceptance
sysctl -w net.core.somaxconn=65535

# Maximum number of packets queued on the INPUT side
sysctl -w net.core.netdev_max_backlog=65535

# Maximum socket receive/send buffer sizes
sysctl -w net.core.rmem_max=16777216
sysctl -w net.core.wmem_max=16777216
sysctl -w net.core.rmem_default=1048576
sysctl -w net.core.wmem_default=1048576

# Increase the maximum amount of option memory buffers
sysctl -w net.core.optmem_max=65535

# =============================================================================
# TCP SETTINGS
# =============================================================================

# TCP receive/send buffer sizes (min, default, max)
sysctl -w net.ipv4.tcp_rmem="4096 1048576 16777216"
sysctl -w net.ipv4.tcp_wmem="4096 1048576 16777216"

# Maximum number of SYN requests queued
sysctl -w net.ipv4.tcp_max_syn_backlog=65535

# TIME_WAIT sockets - reuse and recycle
sysctl -w net.ipv4.tcp_tw_reuse=1

# Reduce TIME_WAIT duration (default 60s, reduced to 15s)
sysctl -w net.ipv4.tcp_fin_timeout=15

# Reduce keepalive time (default 7200s)
sysctl -w net.ipv4.tcp_keepalive_time=300
sysctl -w net.ipv4.tcp_keepalive_probes=5
sysctl -w net.ipv4.tcp_keepalive_intvl=15

# Enable TCP Fast Open
sysctl -w net.ipv4.tcp_fastopen=3

# Disable TCP slow start after idle
sysctl -w net.ipv4.tcp_slow_start_after_idle=0

# Enable TCP window scaling
sysctl -w net.ipv4.tcp_window_scaling=1

# Enable TCP timestamps (for better RTT estimation)
sysctl -w net.ipv4.tcp_timestamps=1

# Enable TCP selective acknowledgments
sysctl -w net.ipv4.tcp_sack=1

# Maximum orphaned sockets
sysctl -w net.ipv4.tcp_max_orphans=262144

# Maximum number of sockets in TIME-WAIT
sysctl -w net.ipv4.tcp_max_tw_buckets=2000000

# Enable low latency mode
sysctl -w net.ipv4.tcp_low_latency=1 2>/dev/null || true

# =============================================================================
# LOCAL PORT RANGE
# =============================================================================

# Increase local port range for outbound connections
sysctl -w net.ipv4.ip_local_port_range="1024 65535"

# =============================================================================
# CONNECTION TRACKING (if using conntrack)
# =============================================================================

# Increase connection tracking table size
sysctl -w net.netfilter.nf_conntrack_max=2000000 2>/dev/null || true
sysctl -w net.nf_conntrack_max=2000000 2>/dev/null || true

echo ""
echo "💾 Applying Memory Optimizations..."

# =============================================================================
# MEMORY SETTINGS
# =============================================================================

# Reduce swappiness - prefer RAM over swap
sysctl -w vm.swappiness=1

# Increase file descriptor limit
sysctl -w fs.file-max=2097152

# Increase inotify limits
sysctl -w fs.inotify.max_user_watches=524288
sysctl -w fs.inotify.max_user_instances=512

# Virtual memory settings
sysctl -w vm.dirty_ratio=15
sysctl -w vm.dirty_background_ratio=5
sysctl -w vm.dirty_expire_centisecs=500
sysctl -w vm.dirty_writeback_centisecs=100

# Disable zone reclaim (better for NUMA)
sysctl -w vm.zone_reclaim_mode=0

# Overcommit memory settings
sysctl -w vm.overcommit_memory=1

echo ""
echo "🔄 Applying I/O Optimizations..."

# =============================================================================
# I/O SCHEDULER (for NVMe, use 'none' or 'mq-deadline')
# =============================================================================

# Set I/O scheduler for all NVMe devices
for dev in /sys/block/nvme*/queue/scheduler; do
    if [ -f "$dev" ]; then
        echo "none" > "$dev" 2>/dev/null || echo "mq-deadline" > "$dev" 2>/dev/null || true
    fi
done

# Increase read-ahead for block devices
for dev in /sys/block/*/queue/read_ahead_kb; do
    if [ -f "$dev" ]; then
        echo 256 > "$dev" 2>/dev/null || true
    fi
done

echo ""
echo "✅ Kernel tuning complete!"
echo ""
echo "📋 Summary of applied settings:"
echo "   - net.core.somaxconn = 65535"
echo "   - net.ipv4.tcp_max_syn_backlog = 65535"
echo "   - vm.swappiness = 1"
echo "   - fs.file-max = 2097152"
echo ""
echo "💡 To make these changes persistent, add them to /etc/sysctl.conf"
echo "   or create /etc/sysctl.d/99-paymora.conf"
echo ""
echo "📄 Creating persistent config file..."

cat > /etc/sysctl.d/99-paymora.conf << 'EOF'
# PayMora High-Performance Kernel Settings
# Generated by tune_kernel.sh

# Network Core
net.core.somaxconn = 65535
net.core.netdev_max_backlog = 65535
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
net.core.rmem_default = 1048576
net.core.wmem_default = 1048576
net.core.optmem_max = 65535

# TCP Settings
net.ipv4.tcp_rmem = 4096 1048576 16777216
net.ipv4.tcp_wmem = 4096 1048576 16777216
net.ipv4.tcp_max_syn_backlog = 65535
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 15
net.ipv4.tcp_keepalive_time = 300
net.ipv4.tcp_keepalive_probes = 5
net.ipv4.tcp_keepalive_intvl = 15
net.ipv4.tcp_fastopen = 3
net.ipv4.tcp_slow_start_after_idle = 0
net.ipv4.tcp_window_scaling = 1
net.ipv4.tcp_timestamps = 1
net.ipv4.tcp_sack = 1
net.ipv4.tcp_max_orphans = 262144
net.ipv4.tcp_max_tw_buckets = 2000000
net.ipv4.ip_local_port_range = 1024 65535

# Memory
vm.swappiness = 1
fs.file-max = 2097152
fs.inotify.max_user_watches = 524288
fs.inotify.max_user_instances = 512
vm.dirty_ratio = 15
vm.dirty_background_ratio = 5
vm.dirty_expire_centisecs = 500
vm.dirty_writeback_centisecs = 100
vm.zone_reclaim_mode = 0
vm.overcommit_memory = 1
EOF

echo "✅ Persistent config created at /etc/sysctl.d/99-paymora.conf"
echo ""
echo "🔄 To apply immediately: sysctl --system"
