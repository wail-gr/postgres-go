#!/bin/bash
# =============================================================================
# PayMora Linux Resource Limits Configuration
# Sets ulimits for high-throughput server operation
# =============================================================================
#
# Run as root: sudo ./tune_limits.sh
#
# IMPORTANT: Requires logout/login or system restart to take effect for
# normal users. For immediate effect, start the application in the same shell.
# =============================================================================

set -e

echo "🔧 PayMora Resource Limits Configuration"
echo "========================================"

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo "❌ Please run as root: sudo $0"
    exit 1
fi

echo ""
echo "📝 Current limits:"
echo "   Open files (soft): $(ulimit -Sn)"
echo "   Open files (hard): $(ulimit -Hn)"
echo "   Max processes (soft): $(ulimit -Su)"
echo "   Max processes (hard): $(ulimit -Hu)"

echo ""
echo "🔧 Configuring system limits..."

# =============================================================================
# Create limits configuration
# =============================================================================

cat > /etc/security/limits.d/99-paymora.conf << 'EOF'
# PayMora High-Performance Limits
# Maximum number of open file descriptors
* soft nofile 1048576
* hard nofile 1048576
root soft nofile 1048576
root hard nofile 1048576

# Maximum number of processes
* soft nproc 65535
* hard nproc 65535
root soft nproc 65535
root hard nproc 65535

# Maximum locked memory (for mlock, important for performance)
* soft memlock unlimited
* hard memlock unlimited
root soft memlock unlimited
root hard memlock unlimited

# Core dump size (disable for production, enable for debugging)
* soft core 0
* hard core 0

# Maximum stack size
* soft stack 65536
* hard stack 65536

# Maximum pending signals
* soft sigpending 65535
* hard sigpending 65535

# Maximum message queue size
* soft msgqueue 819200
* hard msgqueue 819200
EOF

echo "✅ Created /etc/security/limits.d/99-paymora.conf"

# =============================================================================
# Configure PAM to use limits
# =============================================================================

# Ensure pam_limits.so is loaded
if ! grep -q "pam_limits.so" /etc/pam.d/common-session 2>/dev/null; then
    echo "session required pam_limits.so" >> /etc/pam.d/common-session 2>/dev/null || true
fi

if ! grep -q "pam_limits.so" /etc/pam.d/common-session-noninteractive 2>/dev/null; then
    echo "session required pam_limits.so" >> /etc/pam.d/common-session-noninteractive 2>/dev/null || true
fi

# =============================================================================
# Configure systemd limits (for services)
# =============================================================================

mkdir -p /etc/systemd/system.conf.d/

cat > /etc/systemd/system.conf.d/99-paymora.conf << 'EOF'
[Manager]
DefaultLimitNOFILE=1048576
DefaultLimitNPROC=65535
DefaultLimitMEMLOCK=infinity
DefaultLimitCORE=0
EOF

echo "✅ Created /etc/systemd/system.conf.d/99-paymora.conf"

# =============================================================================
# Apply limits to current shell (for immediate testing)
# =============================================================================

echo ""
echo "🔄 Applying limits to current shell..."
ulimit -n 1048576 2>/dev/null || ulimit -n $(ulimit -Hn) 2>/dev/null || true
ulimit -u 65535 2>/dev/null || ulimit -u $(ulimit -Hu) 2>/dev/null || true

echo ""
echo "📋 New limits (current shell):"
echo "   Open files (soft): $(ulimit -Sn)"
echo "   Open files (hard): $(ulimit -Hn)"
echo "   Max processes (soft): $(ulimit -Su)"
echo "   Max processes (hard): $(ulimit -Hu)"

echo ""
echo "✅ Resource limits configuration complete!"
echo ""
echo "⚠️  IMPORTANT:"
echo "   1. Users must logout/login for limits to take effect"
echo "   2. Run 'systemctl daemon-reexec' for systemd services"
echo "   3. Restart services to apply new limits"
echo ""
echo "💡 To verify limits for a user:"
echo "   su - username -c 'ulimit -a'"
