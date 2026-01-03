#!/bin/bash
# =============================================================================
# PayMora NUMA-Aware Process Binding Script
# Optimizes CPU and memory locality for multi-socket servers
# =============================================================================
#
# Usage: ./numa_bind.sh <command>
# Example: ./numa_bind.sh ./paymora-server
#
# For multi-instance deployments, run each instance on a different NUMA node:
#   NUMA_NODE=0 ./numa_bind.sh ./paymora-server -port 8080
#   NUMA_NODE=1 ./numa_bind.sh ./paymora-server -port 8081
# =============================================================================

set -e

# Default NUMA node (can be overridden with NUMA_NODE env var)
NUMA_NODE=${NUMA_NODE:-0}

# Check if numactl is available
if ! command -v numactl &> /dev/null; then
    echo "⚠️  numactl not found. Running without NUMA optimization."
    echo "   Install with: apt-get install numactl (Debian/Ubuntu)"
    echo "                 yum install numactl (RHEL/CentOS)"
    exec "$@"
fi

# Check if NUMA is available on this system
if [ ! -d /sys/devices/system/node/node0 ]; then
    echo "⚠️  This system does not have NUMA topology. Running without NUMA binding."
    exec "$@"
fi

# Count NUMA nodes
NUM_NODES=$(ls -d /sys/devices/system/node/node* 2>/dev/null | wc -l)

if [ "$NUM_NODES" -le 1 ]; then
    echo "ℹ️  Single NUMA node detected. Running without NUMA binding."
    exec "$@"
fi

# Validate NUMA node
if [ "$NUMA_NODE" -ge "$NUM_NODES" ]; then
    echo "❌ Error: NUMA node $NUMA_NODE does not exist. Available nodes: 0-$((NUM_NODES-1))"
    exit 1
fi

echo "🔧 PayMora NUMA Binding"
echo "======================"
echo "   NUMA nodes available: $NUM_NODES"
echo "   Binding to node: $NUMA_NODE"
echo ""

# Get CPU list for this NUMA node
CPUS=$(numactl --hardware | grep "node $NUMA_NODE cpus:" | cut -d: -f2 | tr -s ' ')
echo "   CPUs on node $NUMA_NODE: $CPUS"

# Get memory on this node
MEM=$(numactl --hardware | grep "node $NUMA_NODE size:" | cut -d: -f2)
echo "   Memory on node $NUMA_NODE: $MEM"
echo ""

# Run with NUMA binding
echo "🚀 Starting process with NUMA binding..."
echo "   Command: $@"
echo ""

# Options:
# --cpunodebind: Bind to CPUs on this NUMA node
# --membind: Allocate memory only from this NUMA node
# --localalloc: Prefer local memory allocation (alternative to --membind)

exec numactl --cpunodebind=$NUMA_NODE --membind=$NUMA_NODE "$@"
