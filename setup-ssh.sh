#!/bin/bash

# SSH Server Hardening & Setup for SSH Manager
# Run as root after installing ssh-manager

set -euo pipefail

SSHD_CONFIG="/etc/ssh/sshd_config"
BACKUP_CONFIG="/etc/ssh/sshd_config.backup.$(date +%Y%m%d_%H%M%S)"

echo "🔧 SSH Server Setup for SSH Manager"
echo "====================================="

# Backup original config
cp "$SSHD_CONFIG" "$BACKUP_CONFIG"
echo "✅ Backed up sshd_config to $BACKUP_CONFIG"

# Function to set/update sshd config
set_sshd_config() {
    local key="$1"
    local value="$2"
    
    if grep -q "^#*${key}[[:space:]]" "$SSHD_CONFIG"; then
        sed -i "s/^#*${key}[[:space:]].*/${key} ${value}/" "$SSHD_CONFIG"
    else
        echo "${key} ${value}" >> "$SSHD_CONFIG"
    fi
}

# Hardening settings
echo "🔒 Applying security hardening..."

# Disable root login (recommended)
set_sshd_config "PermitRootLogin" "no"

# Disable password authentication (use SSH keys)
set_sshd_config "PasswordAuthentication" "no"

# Enable PubkeyAuthentication
set_sshd_config "PubkeyAuthentication" "yes"

# Disable empty passwords
set_sshd_config "PermitEmptyPasswords" "no"

# Disable X11 forwarding
set_sshd_config "X11Forwarding" "no"

# Set max auth tries
set_sshd_config "MaxAuthTries" "3"

# Set login grace time
set_sshd_config "LoginGraceTime" "30"

# Set client alive interval
set_sshd_config "ClientAliveInterval" "300"
set_sshd_config "ClientAliveCountMax" "2"

# Disable tunneling
set_sshd_config "PermitTunnel" "no"

# Disable agent forwarding
set_sshd_config "AllowAgentForwarding" "no"

# Set allowed users/groups (optional - uncomment and customize)
# set_sshd_config "AllowUsers" "user1 user2"
# set_sshd_config "AllowGroups" "sshusers"

# Use strong ciphers and MACs
set_sshd_config "Ciphers" "chacha20-poly1305@openssh.com,aes256-gcm@openssh.com,aes128-gcm@openssh.com,aes256-ctr,aes192-ctr,aes128-ctr"
set_sshd_config "MACs" "hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com,umac-128-etm@openssh.com,hmac-sha2-512,hmac-sha2-256"
set_sshd_config "KexAlgorithms" "curve25519-sha256@libssh.org,diffie-hellman-group-exchange-sha256"

# Enable logging
set_sshd_config "SyslogFacility" "AUTH"
set_sshd_config "LogLevel" "VERBOSE"

# Banner
set_sshd_config "Banner" "/etc/ssh/banner"

# Create banner file
cat > /etc/ssh/banner << 'EOF'
***************************************************************************
*                    AUTHORIZED ACCESS ONLY                               *
*                                                                         *
* This system is for authorized users only. All activity is monitored    *
* and logged. Unauthorized access will be prosecuted.                    *
***************************************************************************
EOF

echo "✅ Security hardening applied"

# Create sshusers group
if ! getent group sshusers > /dev/null; then
    groupadd sshusers
    echo "✅ Created sshusers group"
fi

# Configure PAM for ssh-manager (optional - for additional security)
cat > /etc/pam.d/ssh-manager << 'EOF'
# PAM configuration for SSH Manager
auth       required     pam_unix.so
auth       required     pam_tally2.so deny=5 unlock_time=300
account    required     pam_unix.so
session    required     pam_unix.so
password   required     pam_unix.so sha512 shadow nullok try_first_pass use_authtok
EOF

echo "✅ PAM configuration created"

# Setup iptables for traffic accounting (if not already done)
if ! iptables -L SSH_MANAGER_ACCT >/dev/null 2>&1; then
    echo "🔧 Setting up iptables accounting chain..."
    iptables -N SSH_MANAGER_ACCT 2>/dev/null || true
    iptables -F SSH_MANAGER_ACCT
    iptables -I FORWARD -j SSH_MANAGER_ACCT
    iptables -I OUTPUT -j SSH_MANAGER_ACCT
    
    ip6tables -N SSH_MANAGER_ACCT 2>/dev/null || true
    ip6tables -F SSH_MANAGER_ACCT
    ip6tables -I FORWARD -j SSH_MANAGER_ACCT
    ip6tables -I OUTPUT -j SSH_MANAGER_ACCT
    
    # Save rules
    if command -v netfilter-persistent >/dev/null; then
        netfilter-persistent save
    fi
    echo "✅ iptables accounting configured"
fi

# Test SSH config
echo "🧪 Testing SSH configuration..."
if sshd -t; then
    echo "✅ SSH configuration is valid"
else
    echo "❌ SSH configuration test failed! Restoring backup..."
    cp "$BACKUP_CONFIG" "$SSHD_CONFIG"
    exit 1
fi

# Restart SSH service
echo "🔄 Restarting SSH service..."
systemctl restart ssh

# Verify SSH is running
if systemctl is-active --quiet ssh; then
    echo "✅ SSH service restarted successfully"
else
    echo "❌ SSH service failed to start"
    systemctl status ssh --no-pager
    exit 1
fi

echo ""
echo "====================================="
echo "✅ SSH Server Setup Complete!"
echo "====================================="
echo ""
echo "Changes made:"
echo "  - Root login disabled"
echo "  - Password authentication disabled (SSH keys only)"
echo "  - Strong ciphers/MACs/KEX algorithms configured"
echo "  - Connection timeouts and limits set"
echo "  - Login banner configured"
echo "  - iptables accounting chain created"
echo "  - sshusers group created"
echo ""
echo "⚠️  IMPORTANT: Ensure you have SSH key access before disconnecting!"
echo ""
echo "To add a user to sshusers group:"
echo "  usermod -aG sshusers <username>"
echo ""
echo "To allow password auth for specific users (if needed):"
echo "  # Edit /etc/ssh/sshd_config and add:"
echo "  Match User developer"
echo "      PasswordAuthentication yes"
echo ""
echo "Backup saved at: $BACKUP_CONFIG"