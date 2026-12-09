#!/bin/bash

# SSH Manager Installation Script for Ubuntu VPS
# Run as root: curl -fsSL https://raw.githubusercontent.com/yourusername/ssh-manager/main/install.sh | bash

set -euo pipefail

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

# Configuration
REPO_URL="https://github.com/yourusername/ssh-manager"
BINARY_NAME="ssh-manager"
INSTALL_DIR="/usr/local/bin"
CONFIG_DIR="/etc/ssh-manager"
DATA_DIR="/var/lib/ssh-manager"
LOG_DIR="/var/log/ssh-manager"
SERVICE_NAME="ssh-manager"

# Functions
log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This script must be run as root"
        exit 1
    fi
}

check_ubuntu() {
    if [[ ! -f /etc/os-release ]]; then
        log_warning "Cannot detect OS, assuming Ubuntu"
        return
    fi
    
    . /etc/os-release
    if [[ "$ID" != "ubuntu" ]]; then
        log_warning "This script is designed for Ubuntu. Detected: $ID"
        read -p "Continue anyway? (y/N): " -n 1 -r
        echo
        if [[ ! $REPLY =~ ^[Yy]$ ]]; then
            exit 1
        fi
    fi
}

install_dependencies() {
    log_info "Installing dependencies..."
    apt-get update
    apt-get install -y \
        iptables \
        ip6tables \
        sqlite3 \
        vnstat \
        curl \
        wget \
        gnupg \
        lsb-release \
        ca-certificates
    
    # Enable and start vnstat
    systemctl enable vnstat
    systemctl start vnstat
}

download_binary() {
    log_info "Downloading SSH Manager..."
    
    # Detect architecture
    ARCH=$(uname -m)
    case $ARCH in
        x86_64) ARCH="amd64" ;;
        aarch64) ARCH="arm64" ;;
        *) log_error "Unsupported architecture: $ARCH"; exit 1 ;;
    esac
    
    # Get latest release
    LATEST_URL="${REPO_URL}/releases/latest/download/${BINARY_NAME}-linux-${ARCH}.tar.gz"
    
    log_info "Downloading from: $LATEST_URL"
    if ! curl -fsSL "$LATEST_URL" -o "/tmp/${BINARY_NAME}.tar.gz"; then
        log_error "Failed to download binary. Building from source instead..."
        build_from_source
        return
    fi
    
    tar -xzf "/tmp/${BINARY_NAME}.tar.gz" -C /tmp/
    mv "/tmp/${BINARY_NAME}" "${INSTALL_DIR}/${BINARY_NAME}"
    chmod 755 "${INSTALL_DIR}/${BINARY_NAME}"
    log_success "Binary installed to ${INSTALL_DIR}/${BINARY_NAME}"
}

build_from_source() {
    log_info "Building from source..."
    
    # Install Go
    if ! command -v go &> /dev/null; then
        log_info "Installing Go..."
        GO_VERSION="1.23.0"
        wget -q "https://golang.org/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" -O /tmp/go.tar.gz
        tar -xzf /tmp/go.tar.gz -C /usr/local
        export PATH=$PATH:/usr/local/go/bin
        echo 'export PATH=$PATH:/usr/local/go/bin' >> /etc/profile
    fi
    
    # Clone and build
    cd /tmp
    git clone "$REPO_URL" ssh-manager-src
    cd ssh-manager-src
    make build
    mv ssh-manager "${INSTALL_DIR}/${BINARY_NAME}"
    chmod 755 "${INSTALL_DIR}/${BINARY_NAME}"
    cd /
    rm -rf /tmp/ssh-manager-src
    log_success "Built and installed from source"
}

setup_directories() {
    log_info "Setting up directories..."
    mkdir -p "$CONFIG_DIR" "$DATA_DIR" "$LOG_DIR"
    chmod 755 "$CONFIG_DIR" "$DATA_DIR" "$LOG_DIR"
}

install_config() {
    log_info "Installing configuration..."
    if [[ ! -f "$CONFIG_DIR/config.yaml" ]]; then
        cat > "$CONFIG_DIR/config.yaml" << 'EOF'
# SSH Manager Configuration
app:
  name: "SSH Manager"
  version: "1.0.0"
  data_dir: "/etc/ssh-manager"
  log_level: "info"

ssh:
  config_path: "/etc/ssh/sshd_config"
  authorized_keys_dir: "/home"
  shell: "/bin/bash"
  default_shell: "/bin/bash"
  create_home: true
  skeleton_dir: "/etc/skel"

traffic:
  enabled: true
  method: "iptables"
  interface: "eth0"
  chain_name: "SSH_MANAGER_ACCT"
  retention_days: 30
  update_interval: 60

database:
  path: "/etc/ssh-manager/users.db"

security:
  min_password_length: 8
  require_uppercase: true
  require_lowercase: true
  require_numbers: true
  require_special: false
  ssh_key_only: false
EOF
        log_success "Default configuration created at $CONFIG_DIR/config.yaml"
    else
        log_info "Configuration already exists, skipping"
    fi
}

install_service() {
    log_info "Installing systemd service..."
    cat > "/etc/systemd/system/${SERVICE_NAME}.service" << 'EOF'
[Unit]
Description=SSH Manager - User Management and Traffic Monitoring
Documentation=https://github.com/yourusername/ssh-manager
After=network.target ssh.service
Wants=ssh.service

[Service]
Type=simple
User=root
Group=root
ExecStart=/usr/local/bin/ssh-manager
Restart=on-failure
RestartSec=5
StandardOutput=journal
StandardError=journal
SyslogIdentifier=ssh-manager

NoNewPrivileges=false
CapabilityBoundingSet=CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_SYS_ADMIN CAP_NET_ADMIN CAP_SETUID CAP_SETGID
AmbientCapabilities=CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_SYS_ADMIN CAP_NET_ADMIN CAP_SETUID CAP_SETGID

LimitNOFILE=65536
LimitNPROC=4096

Environment=SSH_MANAGER_CONFIG=/etc/ssh-manager/config.yaml

[Install]
WantedBy=multi-user.target
EOF

    systemctl daemon-reload
    log_success "Systemd service installed"
}

setup_iptables() {
    log_info "Setting up iptables persistent rules..."
    
    # Install iptables-persistent if not present
    if ! command -v netfilter-persistent &> /dev/null; then
        DEBIAN_FRONTEND=noninteractive apt-get install -y iptables-persistent
    fi
    
    # Create iptables rules for traffic accounting
    cat > /etc/iptables/ssh-manager.rules << 'EOF'
*filter
:SSH_MANAGER_ACCT - [0:0]
-A FORWARD -j SSH_MANAGER_ACCT
-A OUTPUT -j SSH_MANAGER_ACCT
COMMIT
EOF
    
    # Apply rules
    iptables-restore < /etc/iptables/ssh-manager.rules 2>/dev/null || true
    ip6tables-restore < /etc/iptables/ssh-manager.rules 2>/dev/null || true
    
    # Save rules
    netfilter-persistent save
    log_success "iptables rules configured"
}

enable_service() {
    log_info "Enabling and starting SSH Manager service..."
    systemctl enable "$SERVICE_NAME"
    systemctl start "$SERVICE_NAME"
    
    # Wait a moment for startup
    sleep 2
    
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_success "SSH Manager service is running"
    else
        log_error "Service failed to start"
        systemctl status "$SERVICE_NAME" --no-pager
        exit 1
    fi
}

verify_installation() {
    log_info "Verifying installation..."
    
    # Check binary
    if [[ -x "$INSTALL_DIR/$BINARY_NAME" ]]; then
        log_success "Binary: OK"
        "$INSTALL_DIR/$BINARY_NAME" --version
    else
        log_error "Binary not found"
        exit 1
    fi
    
    # Check config
    if [[ -f "$CONFIG_DIR/config.yaml" ]]; then
        log_success "Config: OK"
    else
        log_error "Config not found"
        exit 1
    fi
    
    # Check service
    if systemctl is-enabled --quiet "$SERVICE_NAME"; then
        log_success "Service enabled: OK"
    else
        log_warning "Service not enabled"
    fi
    
    # Test CLI
    if "$INSTALL_DIR/$BINARY_NAME" cli list &>/dev/null; then
        log_success "CLI: OK"
    else
        log_warning "CLI test failed (may need users to exist first)"
    fi
}

print_summary() {
    echo
    echo -e "${GREEN}========================================${NC}"
    echo -e "${GREEN}  SSH Manager Installation Complete!   ${NC}"
    echo -e "${GREEN}========================================${NC}"
    echo
    echo -e "Binary:     ${BLUE}$INSTALL_DIR/$BINARY_NAME${NC}"
    echo -e "Config:     ${BLUE}$CONFIG_DIR/config.yaml${NC}"
    echo -e "Data:       ${BLUE}$DATA_DIR${NC}"
    echo -e "Logs:       ${BLUE}$LOG_DIR${NC}"
    echo -e "Service:    ${BLUE}$SERVICE_NAME${NC}"
    echo
    echo -e "${YELLOW}Quick Start:${NC}"
    echo -e "  # Start TUI (interactive mode)"
    echo -e "  $BINARY_NAME"
    echo
    echo -e "  # List users via CLI"
    echo -e "  $BINARY_NAME cli list"
    echo
    echo -e "  # Create a new user"
    echo -e "  $BINARY_NAME cli create john --full-name \"John Doe\" --password \"securepass123\""
    echo
    echo -e "  # Show traffic"
    echo -e "  $BINARY_NAME cli traffic"
    echo
    echo -e "  # Manage service"
    echo -e "  systemctl status $SERVICE_NAME"
    echo -e "  systemctl restart $SERVICE_NAME"
    echo -e "  journalctl -u $SERVICE_NAME -f"
    echo
    echo -e "${YELLOW}Web Dashboard:${NC}"
    echo -e "  SSH Manager runs as a TUI/CLI tool. For web access, consider"
    echo -e "  running it via SSH or using a terminal sharing tool like tmate."
    echo
}

# Main installation flow
main() {
    echo -e "${BLUE}"
    echo "  ____  _     _ _           _     "
    echo " |  _ \(_)___| | | ___  ___| |__  "
    echo " | | | | / __| | |/ _ \/ __| '_ \ "
    echo " | |_| | \__ \ | |  __/ (__| | | |"
    echo " |____/|_|___/_|_|\___|\___|_| |_|"
    echo -e "${NC}"
    echo "SSH Manager Installation Script"
    echo "Repository: $REPO_URL"
    echo
    
    check_root
    check_ubuntu
    
    log_info "Starting installation..."
    
    install_dependencies
    download_binary
    setup_directories
    install_config
    install_service
    setup_iptables
    enable_service
    verify_installation
    
    print_summary
}

# Run main
main "$@"