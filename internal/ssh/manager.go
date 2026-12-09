package ssh

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"ssh-manager/internal/config"
	"ssh-manager/internal/models"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

type Manager struct {
	cfg *config.Config
}

// NewManager creates a new SSH manager
func NewManager(cfg *config.Config) *Manager {
	return &Manager{cfg: cfg}
}

// CreateUser creates a new system user with SSH access
func (m *Manager) CreateUser(req *models.UserCreateRequest) (*models.User, error) {
	// Validate request
	if err := m.validateCreateRequest(req); err != nil {
		return nil, err
	}

	// Generate UID/GID
	uid, gid, err := m.getNextUID()
	if err != nil {
		return nil, fmt.Errorf("failed to get next UID: %w", err)
	}

	homeDir := filepath.Join("/home", req.Username)
	
	// Create user account
	if err := m.createSystemUser(req.Username, req.Password, homeDir, req.Shell, uid, gid); err != nil {
		return nil, fmt.Errorf("failed to create system user: %w", err)
	}

	// Set up SSH authorized keys
	if req.PublicKey != "" {
		if err := m.setupAuthorizedKeys(req.Username, req.PublicKey, homeDir); err != nil {
			return nil, fmt.Errorf("failed to setup authorized keys: %w", err)
		}
	}

	// Add to additional groups
	for _, group := range req.Groups {
		if err := m.addUserToGroup(req.Username, group); err != nil {
			return nil, fmt.Errorf("failed to add user to group %s: %w", group, err)
		}
	}

	// Set expiry if provided
	if req.ExpiresAt != nil {
		if err := m.setUserExpiry(req.Username, *req.ExpiresAt); err != nil {
			return nil, fmt.Errorf("failed to set user expiry: %w", err)
		}
	}

	// Generate password hash for storage
	var passwordHash string
	if req.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, fmt.Errorf("failed to hash password: %w", err)
		}
		passwordHash = string(hash)
	}

	// Create user model
	user := &models.User{
		Username:     req.Username,
		PasswordHash: passwordHash,
		PublicKey:    req.PublicKey,
		FullName:     req.FullName,
		Email:        req.Email,
		Status:       req.Status,
		CreatedAt:    time.Now(),
		ExpiresAt:    req.ExpiresAt,
		Shell:        req.Shell,
		HomeDir:      homeDir,
		UID:          uid,
		GID:          gid,
		Groups:       req.Groups,
	}

	if user.Status == "" {
		user.Status = models.StatusActive
	}
	if user.Shell == "" {
		user.Shell = m.cfg.SSH.DefaultShell
	}

	return user, nil
}

// DeleteUser deletes a system user and their data
func (m *Manager) DeleteUser(username string, removeHome bool) error {
	// Check if user exists
	if !m.userExists(username) {
		return fmt.Errorf("user %s does not exist", username)
	}

	// Kill user processes
	m.killUserProcesses(username)

	// Remove user from system
	args := []string{"userdel"}
	if removeHome {
		args = append(args, "-r")
	}
	args = append(args, username)
	
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	// Remove iptables rules for this user
	m.removeUserTrafficRules(username)

	return nil
}

// UpdateUser updates an existing user
func (m *Manager) UpdateUser(username string, req *models.UserUpdateRequest) error {
	if !m.userExists(username) {
		return fmt.Errorf("user %s does not exist", username)
	}

	// Update password
	if req.Password != nil && *req.Password != "" {
		if err := m.setUserPassword(username, *req.Password); err != nil {
			return fmt.Errorf("failed to update password: %w", err)
		}
	}

	// Update public key
	if req.PublicKey != nil {
		homeDir := filepath.Join("/home", username)
		if err := m.setupAuthorizedKeys(username, *req.PublicKey, homeDir); err != nil {
			return fmt.Errorf("failed to update public key: %w", err)
		}
	}

	// Update shell
	if req.Shell != nil {
		cmd := exec.Command("usermod", "-s", *req.Shell, username)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("failed to update shell: %w", err)
		}
	}

	// Update expiry
	if req.ExpiresAt != nil {
		if err := m.setUserExpiry(username, *req.ExpiresAt); err != nil {
			return fmt.Errorf("failed to update expiry: %w", err)
		}
	}

	// Update groups
	if req.Groups != nil {
		// Get current groups
		currentGroups, _ := m.getUserGroups(username)
		// Remove from groups not in new list
		for _, group := range currentGroups {
			found := false
			for _, newGroup := range req.Groups {
				if group == newGroup {
					found = true
					break
				}
			}
			if !found {
				m.removeUserFromGroup(username, group)
			}
		}
		// Add new groups
		for _, group := range req.Groups {
			found := false
			for _, currentGroup := range currentGroups {
				if group == currentGroup {
					found = true
					break
				}
			}
			if !found {
				m.addUserToGroup(username, group)
			}
		}
	}

	// Lock/unlock
	if req.Lock != nil && *req.Lock {
		m.lockUser(username)
	}
	if req.Unlock != nil && *req.Unlock {
		m.unlockUser(username)
	}

	return nil
}

// GetUserInfo retrieves detailed information about a user
func (m *Manager) GetUserInfo(username string) (*models.User, error) {
	if !m.userExists(username) {
		return nil, fmt.Errorf("user %s does not exist", username)
	}

	// Get user info from /etc/passwd
	file, err := os.Open("/etc/passwd")
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) >= 7 && parts[0] == username {
			uid, _ := strconv.Atoi(parts[2])
			gid, _ := strconv.Atoi(parts[3])
			homeDir := parts[5]
			shell := parts[6]

			// Get expiry from /etc/shadow
			expiresAt := m.getUserExpiryFromShadow(username)
			
			// Get groups
			groups, _ := m.getUserGroups(username)

			// Get status
			status := m.getUserStatus(username, expiresAt)

			// Get last login
			lastLogin := m.getLastLogin(username)

			return &models.User{
				Username:  username,
				FullName:  parts[4],
				Shell:     shell,
				HomeDir:   homeDir,
				UID:       uid,
				GID:       gid,
				Groups:    groups,
				Status:    status,
				ExpiresAt: expiresAt,
				LastLogin: lastLogin,
			}, nil
		}
	}

	return nil, fmt.Errorf("user %s not found in /etc/passwd", username)
}

// ListSystemUsers lists all system users with SSH access
func (m *Manager) ListSystemUsers() ([]*models.User, error) {
	file, err := os.Open("/etc/passwd")
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var users []*models.User
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) >= 7 {
			username := parts[0]
			// Skip system users (UID < 1000) except root
			uid, _ := strconv.Atoi(parts[2])
			if uid < 1000 && username != "root" {
				continue
			}
			// Check if user has a valid shell
			shell := parts[6]
			if !m.isValidShell(shell) {
				continue
			}

			homeDir := parts[5]
			gid, _ := strconv.Atoi(parts[3])
			fullName := parts[4]

			expiresAt := m.getUserExpiryFromShadow(username)
			groups, _ := m.getUserGroups(username)
			status := m.getUserStatus(username, expiresAt)
			lastLogin := m.getLastLogin(username)

			users = append(users, &models.User{
				Username:  username,
				FullName:  fullName,
				Shell:     shell,
				HomeDir:   homeDir,
				UID:       uid,
				GID:       gid,
				Groups:    groups,
				Status:    status,
				ExpiresAt: expiresAt,
				LastLogin: lastLogin,
			})
		}
	}

	return users, nil
}

// Helper functions

func (m *Manager) validateCreateRequest(req *models.UserCreateRequest) error {
	if req.Username == "" {
		return fmt.Errorf("username is required")
	}
	if len(req.Username) > 32 {
		return fmt.Errorf("username too long (max 32 characters)")
	}
	if !isValidUsername(req.Username) {
		return fmt.Errorf("invalid username format")
	}
	if m.userExists(req.Username) {
		return fmt.Errorf("user %s already exists", req.Username)
	}
	if req.FullName == "" {
		return fmt.Errorf("full name is required")
	}
	if req.Password == "" && req.PublicKey == "" {
		return fmt.Errorf("either password or public key is required")
	}
	if req.Password != "" && len(req.Password) < m.cfg.Security.MinPasswordLength {
		return fmt.Errorf("password too short (min %d characters)", m.cfg.Security.MinPasswordLength)
	}
	if req.PublicKey != "" {
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.PublicKey)); err != nil {
			return fmt.Errorf("invalid public key format")
		}
	}
	return nil
}

func (m *Manager) userExists(username string) bool {
	cmd := exec.Command("id", username)
	return cmd.Run() == nil
}

func (m *Manager) getNextUID() (int, int, error) {
	// Find the highest UID >= 1000
	cmd := exec.Command("awk", "-F:", '$3 >= 1000 {print $3}', "/etc/passwd")
	output, err := cmd.Output()
	if err != nil {
		return 1000, 1000, nil
	}
	
	maxUID := 1000
	for _, line := range strings.Split(string(output), "\n") {
		if uid, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && uid > maxUID {
			maxUID = uid
		}
	}
	return maxUID + 1, maxUID + 1, nil
}

func (m *Manager) createSystemUser(username, password, homeDir, shell string, uid, gid int) error {
	args := []string{"useradd", "-m", "-u", strconv.Itoa(uid), "-g", strconv.Itoa(gid), "-d", homeDir}
	if shell != "" {
		args = append(args, "-s", shell)
	} else {
		args = append(args, "-s", m.cfg.SSH.DefaultShell)
	}
	args = append(args, username)

	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Run(); err != nil {
		return err
	}

	// Set password if provided
	if password != "" {
		return m.setUserPassword(username, password)
	}

	return nil
}

func (m *Manager) setUserPassword(username, password string) error {
	cmd := exec.Command("chpasswd")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("%s:%s", username, password))
	return cmd.Run()
}

func (m *Manager) setupAuthorizedKeys(username, publicKey, homeDir string) error {
	sshDir := filepath.Join(homeDir, ".ssh")
	authKeysFile := filepath.Join(sshDir, "authorized_keys")

	// Create .ssh directory
	if err := os.MkdirAll(sshDir, 0700); err != nil {
		return err
	}

	// Write authorized_keys
	if err := os.WriteFile(authKeysFile, []byte(publicKey+"\n"), 0600); err != nil {
		return err
	}

	// Fix ownership
	uid := getUID(username)
	gid := getGID(username)
	if err := os.Chown(sshDir, uid, gid); err != nil {
		return err
	}
	if err := os.Chown(authKeysFile, uid, gid); err != nil {
		return err
	}

	return nil
}

func (m *Manager) addUserToGroup(username, group string) error {
	// Create group if it doesn't exist
	exec.Command("groupadd", "-f", group).Run()
	
	cmd := exec.Command("usermod", "-aG", group, username)
	return cmd.Run()
}

func (m *Manager) removeUserFromGroup(username, group string) error {
	cmd := exec.Command("gpasswd", "-d", username, group)
	return cmd.Run()
}

func (m *Manager) getUserGroups(username string) ([]string, error) {
	cmd := exec.Command("groups", username)
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	
	parts := strings.Fields(string(output))
	if len(parts) < 2 {
		return []string{}, nil
	}
	
	// Skip username and first group (primary group)
	groups := parts[2:]
	return groups, nil
}

func (m *Manager) setUserExpiry(username string, expiresAt time.Time) error {
	// Format date for chage: YYYY-MM-DD
	dateStr := expiresAt.Format("2006-01-02")
	cmd := exec.Command("chage", "-E", dateStr, username)
	return cmd.Run()
}

func (m *Manager) getUserExpiryFromShadow(username string) *time.Time {
	file, err := os.Open("/etc/shadow")
	if err != nil {
		return nil
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) >= 8 && parts[0] == username {
			// Field 7 is expiry date (days since 1970-01-01)
			if parts[7] != "" {
				days, err := strconv.Atoi(parts[7])
				if err == nil && days > 0 {
					expiry := time.Unix(int64(days)*86400, 0)
					return &expiry
				}
			}
			return nil
		}
	}
	return nil
}

func (m *Manager) getUserStatus(username string, expiresAt *time.Time) models.UserStatus {
	// Check if locked
	if m.isUserLocked(username) {
		return models.StatusLocked
	}

	// Check if expired
	if expiresAt != nil && time.Now().After(*expiresAt) {
		return models.StatusExpired
	}

	// Check if account is disabled (no password and no SSH key)
	if m.isAccountDisabled(username) {
		return models.StatusDisabled
	}

	return models.StatusActive
}

func (m *Manager) isUserLocked(username string) bool {
	cmd := exec.Command("passwd", "-S", username)
	output, err := cmd.Output()
	if err != nil {
		return false
	}
	// LK means locked
	return strings.Contains(string(output), " L ")
}

func (m *Manager) isAccountDisabled(username string) bool {
	cmd := exec.Command("passwd", "-S", username)
	output, err := cmd.Output()
	if err != nil {
		return false
	}
	// NP means no password
	fields := strings.Fields(string(output))
	if len(fields) >= 2 {
		return fields[1] == "NP"
	}
	return false
}

func (m *Manager) lockUser(username string) error {
	cmd := exec.Command("usermod", "-L", username)
	return cmd.Run()
}

func (m *Manager) unlockUser(username string) error {
	cmd := exec.Command("usermod", "-U", username)
	return cmd.Run()
}

func (m *Manager) killUserProcesses(username string) {
	exec.Command("pkill", "-u", username).Run()
	exec.Command("pkill", "-9", "-u", username).Run()
}

func (m *Manager) getLastLogin(username string) *time.Time {
	cmd := exec.Command("lastlog", "-u", username)
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	
	lines := strings.Split(string(output), "\n")
	if len(lines) >= 2 {
		fields := strings.Fields(lines[1])
		if len(fields) >= 4 && fields[3] != "**Never**" {
			// Parse lastlog output (format varies)
			// This is a simplified version
			return nil
		}
	}
	return nil
}

func (m *Manager) isValidShell(shell string) bool {
	validShells := []string{
		"/bin/bash", "/bin/sh", "/bin/zsh", "/bin/fish",
		"/usr/bin/bash", "/usr/bin/zsh", "/usr/bin/fish",
	}
	for _, s := range validShells {
		if shell == s {
			return true
		}
	}
	return false
}

func (m *Manager) removeUserTrafficRules(username string) {
	// Remove iptables rules for this user
	chainName := m.cfg.Traffic.ChainName
	exec.Command("iptables", "-D", chainName, "-m", "owner", "--uid-owner", username, "-j", "ACCEPT").Run()
	exec.Command("ip6tables", "-D", chainName, "-m", "owner", "--uid-owner", username, "-j", "ACCEPT").Run()
}

func getUID(username string) int {
	cmd := exec.Command("id", "-u", username)
	output, _ := cmd.Output()
	uid, _ := strconv.Atoi(strings.TrimSpace(string(output)))
	return uid
}

func getGID(username string) int {
	cmd := exec.Command("id", "-g", username)
	output, _ := cmd.Output()
	gid, _ := strconv.Atoi(strings.TrimSpace(string(output)))
	return gid
}

func isValidUsername(username string) bool {
	if len(username) == 0 || len(username) > 32 {
		return false
	}
	// Must start with letter or underscore
	if !((username[0] >= 'a' && username[0] <= 'z') || (username[0] >= 'A' && username[0] <= 'Z') || username[0] == '_') {
		return false
	}
	// Rest can be alphanumeric, dash, underscore
	for i := 1; i < len(username); i++ {
		c := username[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// GeneratePassword generates a secure random password
func GeneratePassword(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*"
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	for i, b := range bytes {
		bytes[i] = charset[b%byte(len(charset))]
	}
	return string(bytes), nil
}

// HashPassword hashes a password using bcrypt
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// CheckPassword checks a password against a hash
func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// GenerateKeyPair generates an SSH key pair
func GenerateKeyPair() (privateKey, publicKey string, err error) {
	privateKeyObj, err := ssh.GenerateKey(rand.Reader, ssh.KeyAlgoED25519)
	if err != nil {
		return "", "", err
	}

	privateKeyBytes := ssh.MarshalPrivateKey(privateKeyObj, "")
	publicKeyBytes := ssh.MarshalAuthorizedKey(privateKeyObj.PublicKey())

	return string(privateKeyBytes), string(publicKeyBytes), nil
}