# SSH Manager - Quick Start Guide

## 🚀 Quick Installation on Your Ubuntu VPS

### Option 1: One-Line Install (Recommended)

Run this on your VPS as root:

```bash
curl -fsSL https://raw.githubusercontent.com/yourusername/ssh-manager/main/install.sh | bash
```

### Option 2: Manual Build & Install

**On your development machine:**
```bash
# Clone the repository
git clone https://github.com/yourusername/ssh-manager
cd ssh-manager

# Build for Linux (cross-compile)
make build-linux

# The binaries will be in ./release/ or as ssh-manager-linux-amd64, ssh-manager-linux-arm64
```

**On your VPS (as root):**
```bash
# Copy binary
cp ssh-manager-linux-amd64 /usr/local/bin/ssh-manager
chmod 755 /usr/local/bin/ssh-manager

# Setup directories
mkdir -p /etc/ssh-manager /var/lib/ssh-manager /var/log/ssh-manager

# Copy config
cp config.yaml /etc/ssh-manager/config.yaml

# Install systemd service
cp deploy/ssh-manager.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now ssh-manager
```

### Option 3: Docker

```bash
# Build
docker build -t ssh-manager .

# Run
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

## 🎯 Usage

### Start the TUI (Interactive Mode)
```bash
ssh-manager
```

### CLI Commands
```bash
# List all users
ssh-manager cli list

# Create user with password
ssh-manager cli create john --full-name "John Doe" --password "securepass123"

# Create user with SSH key
ssh-manager cli create jane --full-name "Jane Smith" --public-key "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA..."

# Create user with expiry date
ssh-manager cli create bob --full-name "Bob Wilson" --expiry 2025-12-31

# Edit user (change password, extend expiry, etc.)
ssh-manager cli edit john --password "newpass123" --expiry 2026-06-30

# Lock/Unlock user
ssh-manager cli edit john --lock
ssh-manager cli edit john --unlock

# Delete user
ssh-manager cli delete john

# Show traffic statistics
ssh-manager cli traffic          # All users
ssh-manager cli traffic john     # Specific user
ssh-manager cli traffic --days 7 # Last 7 days
```

## 🎮 TUI Keyboard Shortcuts

| Key | Action |
|-----|--------|
| `↑/k`, `↓/j` | Navigate user list |
| `Enter` | View user details |
| `n` | Create new user |
| `e` | Edit selected user |
| `d` | Delete user (with confirmation) |
| `L` | Lock account |
| `U` | Unlock account |
| `x` | Extend expiry date |
| `r` | Refresh list |
| `/` | Search/filter users |
| `?` | Show help |
| `q` | Quit |

## 📊 Traffic Monitoring

SSH Manager uses **iptables owner module** for accurate per-user bandwidth tracking:

- **RX (Download)** and **TX (Upload)** tracked separately
- Updates every 60 seconds (configurable)
- 30 days retention (configurable)
- Works with IPv4 and IPv6

View traffic in TUI by selecting a user and pressing Enter, or via CLI:
```bash
ssh-manager cli traffic --days 7
```

## ⚙️ Configuration

Edit `/etc/ssh-manager/config.yaml`:

```yaml
traffic:
  enabled: true
  method: "iptables"     # or "vnstat"
  interface: "eth0"      # Network interface
  retention_days: 30     # Data retention
  update_interval: 60    # Update interval (seconds)

security:
  min_password_length: 8
  require_uppercase: true
  require_lowercase: true
  require_numbers: true
  ssh_key_only: false    # Set true to disable password auth
```

## 🔧 Systemd Management

```bash
# Check status
systemctl status ssh-manager

# View logs
journalctl -u ssh-manager -f

# Restart
systemctl restart ssh-manager

# Stop
systemctl stop ssh-manager
```

## 📁 File Locations

| Path | Description |
|------|-------------|
| `/usr/local/bin/ssh-manager` | Binary |
| `/etc/ssh-manager/config.yaml` | Configuration |
| `/etc/ssh-manager/users.db` | SQLite database |
| `/var/log/ssh-manager/` | Logs (via journalctl) |
| `/etc/systemd/system/ssh-manager.service` | Systemd unit |

## 🔐 Security Notes

- Runs as root (required for user management, iptables, reading `/etc/shadow`)
- Uses Linux capabilities for least privilege
- Passwords hashed with bcrypt
- SSH keys validated before storage
- Iptables rules isolated in dedicated `SSH_MANAGER_ACCT` chain

## 🆘 Troubleshooting

**Service won't start:**
```bash
journalctl -u ssh-manager -n 50 --no-pager
```

**Traffic not showing:**
```bash
# Check iptables chain
iptables -L SSH_MANAGER_ACCT -v -n

# Verify vnstat
vnstat -i eth0
```

**Permission denied:**
- Ensure running as root
- Check capabilities: `getcap /usr/local/bin/ssh-manager`

## 📝 Example Workflow

```bash
# 1. Start manager
ssh-manager

# 2. In TUI: Press 'n' to create user
#    Username: developer
#    Full Name: Dev User
#    Password: (or leave blank for SSH key only)
#    Public Key: ssh-ed25519 AAAA... (paste key)
#    Expiry: 2025-12-31
#    Press Enter to submit

# 3. User can now SSH:
ssh developer@your-vps-ip

# 4. Monitor traffic in TUI (select user, press Enter)

# 5. Extend expiry when needed (press 'x' on user)

# 6. Lock account if needed (press 'L')
```

## 📞 Support

- **Issues**: GitHub Issues
- **Documentation**: See `README.md`
- **Config Reference**: `config.yaml` comments

---

**Built with Go + Bubble Tea** 🍵