# SSH Manager

A comprehensive SSH user management tool for Ubuntu VPS with traffic monitoring, written in Go with a beautiful TUI interface.

## Features

- 🔐 **User Management**: Create, edit, delete SSH users
- 📊 **Traffic Monitoring**: Per-user bandwidth tracking (RX/TX) via iptables accounting
- ⏰ **Expiry Management**: Set and extend account expiration dates
- 🔒 **Account Control**: Lock/unlock users, password/SSH key authentication
- 📈 **Statistics**: Real-time dashboard with user stats and traffic overview
- 🖥️ **TUI Interface**: Beautiful terminal UI built with Bubble Tea
- ⚡ **CLI Mode**: Full command-line interface for automation
- 🐳 **Docker Support**: Containerized deployment
- 🔧 **Systemd Integration**: Runs as a system service

## Screenshots

```
┌─────────────────────────────────────────────────────────────────┐
│ 🔐 SSH Manager - User List                                      │
│ Total: 5  Active: 3  Expired: 1  Locked: 1  Traffic: 45.23 GB  │
├────────┬──────────────┬────────┬────────────┬──────────┬────────┤
│ USER   │ FULL NAME    │ STATUS │ EXPIRES    │ TRAFFIC  │ LAST   │
├────────┼──────────────┼────────┼────────────┼──────────┼────────┤
│ alice  │ Alice Smith  │ ACTIVE │ 2025-12-31 │ 12.5 GB  │ 2h ago │
│ bob    │ Bob Johnson  │ ACTIVE │ Never      │ 8.2 GB   │ 1d ago │
│ charlie│ Charlie Brown│ EXPIRED│ 2024-06-15 │ 0 B      │ Never  │
│ diana  │ Diana Prince │ LOCKED │ 2025-12-31 │ 24.1 GB  │ 3d ago │
│ eve    │ Eve Wilson   │ ACTIVE │ 2025-06-30 │ 0.4 GB   │ 5m ago │
└────────┴──────────────┴────────┴────────────┴──────────┴────────┘
n: New  e: Edit  d: Delete  Enter: Details  L: Lock  U: Unlock  x: Extend
```

## Quick Start

### Installation (Ubuntu VPS)

```bash
# One-line install (run as root)
curl -fsSL https://raw.githubusercontent.com/yourusername/ssh-manager/main/install.sh | bash
```

### Manual Installation

```bash
# Download binary
wget https://github.com/yourusername/ssh-manager/releases/latest/download/ssh-manager-linux-amd64.tar.gz
tar -xzf ssh-manager-linux-amd64.tar.gz
sudo mv ssh-manager /usr/local/bin/

# Create config directory
sudo mkdir -p /etc/ssh-manager
sudo cp config.yaml /etc/ssh-manager/

# Run
sudo ssh-manager
```

### Docker Deployment

```bash
# Using docker-compose
docker-compose up -d

# Or manually
docker build -t ssh-manager .
docker run -d \
  --name ssh-manager \
  --network host \
  --privileged \
  -v /etc/ssh:/etc/ssh:ro \
  -v /etc/shadow:/etc/shadow:ro \
  -v /home:/home \
  -v /var/lib/ssh-manager:/var/lib/ssh-manager \
  ssh-manager
```

## Usage

### TUI Mode (Interactive)

```bash
ssh-manager
```

**Keyboard Shortcuts:**
| Key | Action |
|-----|--------|
| `↑/k`, `↓/j` | Navigate users |
| `Enter` | View user details |
| `n` | Create new user |
| `e` | Edit selected user |
| `d` | Delete user |
| `L` | Lock account |
| `U` | Unlock account |
| `x` | Extend expiry |
| `r` | Refresh list |
| `/` | Search/filter |
| `?` | Help |
| `q` | Quit |

### CLI Mode (Automation)

```bash
# List all users
ssh-manager cli list

# Create user with password
ssh-manager cli create john --full-name "John Doe" --password "securepass123"

# Create user with SSH key
ssh-manager cli create jane --full-name "Jane Smith" --public-key "ssh-ed25519 AAAA..."

# Create user with expiry
ssh-manager cli create bob --full-name "Bob Wilson" --expiry 2025-12-31

# Edit user
ssh-manager cli edit john --password "newpass123" --expiry 2026-01-01

# Lock/unlock user
ssh-manager cli edit john --lock
ssh-manager cli edit john --unlock

# Delete user
ssh-manager cli delete john

# Show traffic (all users)
ssh-manager cli traffic

# Show traffic for specific user
ssh-manager cli traffic john

# Show traffic for last 7 days
ssh-manager cli traffic --days 7
```

### Traffic Monitoring

SSH Manager uses **iptables owner module** for accurate per-user traffic accounting:

- Tracks both RX (download) and TX (upload) per user
- Updates every 60 seconds (configurable)
- Retains 30 days of history (configurable)
- Works with both IPv4 and IPv6

```bash
# View traffic in TUI - select user and press Enter
# Or via CLI:
ssh-manager cli traffic --days 7
```

## Configuration

Edit `/etc/ssh-manager/config.yaml`:

```yaml
app:
  data_dir: "/etc/ssh-manager"
  log_level: "info"

ssh:
  config_path: "/etc/ssh/sshd_config"
  default_shell: "/bin/bash"

traffic:
  enabled: true
  method: "iptables"  # or "vnstat"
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
  ssh_key_only: false
```

## Systemd Service

```bash
# Enable and start
sudo systemctl enable --now ssh-manager

# Check status
sudo systemctl status ssh-manager

# View logs
sudo journalctl -u ssh-manager -f

# Restart
sudo systemctl restart ssh-manager
```

## Building from Source

### Prerequisites

- Go 1.23+
- SQLite3 development headers
- Linux (for iptables integration)

```bash
# Clone
git clone https://github.com/yourusername/ssh-manager
cd ssh-manager

# Build
make build

# Or with specific version info
make build VERSION=1.0.0

# Cross-compile for Linux
make build-linux

# Run tests
make test

# Lint
make lint
```

## Architecture

```
ssh-manager/
├── cmd/ssh-manager/          # Main entry point
├── internal/
│   ├── config/               # Configuration management
│   ├── database/             # SQLite database layer
│   ├── models/               # Data models
│   ├── ssh/                  # SSH user management
│   ├── traffic/              # Traffic monitoring (iptables/vnstat)
│   └── tui/                  # Terminal UI (Bubble Tea)
├── deploy/                   # Systemd service files
├── Dockerfile                # Container image
├── docker-compose.yml        # Compose deployment
├── install.sh                # Installation script
└── Makefile                  # Build automation
```

## Security Considerations

- Runs as root (required for user management, iptables, reading `/etc/shadow`)
- Uses Linux capabilities instead of full root where possible
- Passwords hashed with bcrypt
- SSH keys validated before storage
- Iptables rules isolated in dedicated chain
- Database stored in `/etc/ssh-manager/` with restricted permissions

## Requirements

- Ubuntu 20.04+ / Debian 11+
- Linux kernel with iptables owner module
- systemd (for service management)
- 64-bit architecture (amd64/arm64)

## License

MIT License - see LICENSE file for details.

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Run tests and linting
5. Submit a pull request

## Support

- Issues: [GitHub Issues](https://github.com/yourusername/ssh-manager/issues)
- Discussions: [GitHub Discussions](https://github.com/yourusername/ssh-manager/discussions)