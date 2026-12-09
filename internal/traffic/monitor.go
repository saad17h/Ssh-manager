package traffic

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"ssh-manager/internal/config"
	"ssh-manager/internal/database"
	"ssh-manager/internal/models"
	"ssh-manager/internal/ssh"
)

type Monitor struct {
	cfg      *config.Config
	db       *database.Database
	sshMgr   *ssh.Manager
	mu       sync.Mutex
	running  bool
	stopChan chan struct{}
	wg       sync.WaitGroup
}

// NewMonitor creates a new traffic monitor
func NewMonitor(cfg *config.Config, db *database.Database, sshMgr *ssh.Manager) *Monitor {
	return &Monitor{
		cfg:      cfg,
		db:       db,
		sshMgr:   sshMgr,
		stopChan: make(chan struct{}),
	}
}

// Start starts the traffic monitoring
func (m *Monitor) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return nil
	}

	if !m.cfg.Traffic.Enabled {
		return nil
	}

	// Initialize iptables chain if using iptables method
	if m.cfg.Traffic.Method == "iptables" {
		if err := m.initIptablesChain(); err != nil {
			return fmt.Errorf("failed to initialize iptables: %w", err)
		}
	}

	m.running = true
	m.wg.Add(1)
	go m.monitorLoop()

	return nil
}

// Stop stops the traffic monitoring
func (m *Monitor) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return nil
	}

	close(m.stopChan)
	m.wg.Wait()
	m.running = false

	// Cleanup iptables chain
	if m.cfg.Traffic.Method == "iptables" {
		m.cleanupIptablesChain()
	}

	return nil
}

// initIptablesChain creates the accounting chain and rules
func (m *Monitor) initIptablesChain() error {
	chainName := m.cfg.Traffic.ChainName

	// Create chain if not exists
	exec.Command("iptables", "-N", chainName).Run()
	exec.Command("ip6tables", "-N", chainName).Run()

	// Flush existing rules
	exec.Command("iptables", "-F", chainName).Run()
	exec.Command("ip6tables", "-F", chainName).Run()

	// Add chain to FORWARD and OUTPUT for accounting
	exec.Command("iptables", "-I", "FORWARD", "-j", chainName).Run()
	exec.Command("iptables", "-I", "OUTPUT", "-j", chainName).Run()
	exec.Command("ip6tables", "-I", "FORWARD", "-j", chainName).Run()
	exec.Command("ip6tables", "-I", "OUTPUT", "-j", chainName).Run()

	// Add rules for existing users
	users, err := m.sshMgr.ListSystemUsers()
	if err == nil {
		for _, user := range users {
			m.addUserIptablesRule(user.Username)
		}
	}

	return nil
}

// cleanupIptablesChain removes the accounting chain
func (m *Monitor) cleanupIptablesChain() {
	chainName := m.cfg.Traffic.ChainName

	// Remove from FORWARD and OUTPUT
	exec.Command("iptables", "-D", "FORWARD", "-j", chainName).Run()
	exec.Command("iptables", "-D", "OUTPUT", "-j", chainName).Run()
	exec.Command("ip6tables", "-D", "FORWARD", "-j", chainName).Run()
	exec.Command("ip6tables", "-D", "OUTPUT", "-j", chainName).Run()

	// Flush and delete chain
	exec.Command("iptables", "-F", chainName).Run()
	exec.Command("iptables", "-X", chainName).Run()
	exec.Command("ip6tables", "-F", chainName).Run()
	exec.Command("ip6tables", "-X", chainName).Run()
}

// addUserIptablesRule adds iptables rule for a user
func (m *Monitor) addUserIptablesRule(username string) {
	chainName := m.cfg.Traffic.ChainName
	uid := getUID(username)
	if uid == 0 {
		return
	}

	// Add rule to match packets from this user
	exec.Command("iptables", "-A", chainName, "-m", "owner", "--uid-owner", strconv.Itoa(uid), "-j", "RETURN").Run()
	exec.Command("ip6tables", "-A", chainName, "-m", "owner", "--uid-owner", strconv.Itoa(uid), "-j", "RETURN").Run()
}

// removeUserIptablesRule removes iptables rule for a user
func (m *Monitor) removeUserIptablesRule(username string) {
	chainName := m.cfg.Traffic.ChainName
	uid := getUID(username)
	if uid == 0 {
		return
	}

	exec.Command("iptables", "-D", chainName, "-m", "owner", "--uid-owner", strconv.Itoa(uid), "-j", "RETURN").Run()
	exec.Command("ip6tables", "-D", chainName, "-m", "owner", "--uid-owner", strconv.Itoa(uid), "-j", "RETURN").Run()
}

// monitorLoop runs the monitoring loop
func (m *Monitor) monitorLoop() {
	defer m.wg.Done()

	ticker := time.NewTicker(time.Duration(m.cfg.Traffic.UpdateInterval) * time.Second)
	defer ticker.Stop()

	// Initial collection
	m.collectTraffic()

	for {
		select {
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.collectTraffic()
		}
	}
}

// collectTraffic collects traffic data for all users
func (m *Monitor) collectTraffic() {
	if m.cfg.Traffic.Method == "iptables" {
		m.collectIptablesTraffic()
	} else if m.cfg.Traffic.Method == "vnstat" {
		m.collectVnstatTraffic()
	}
}

// collectIptablesTraffic collects traffic from iptables counters
func (m *Monitor) collectIptablesTraffic() {
	chainName := m.cfg.Traffic.ChainName

	// Get iptables counters
	cmd := exec.Command("iptables", "-L", chainName, "-v", "-n", "-x")
	output, err := cmd.Output()
	if err != nil {
		return
	}

	// Parse output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.Contains(line, "owner") && strings.Contains(line, "RETURN") {
			// Parse: pkts bytes target prot opt in out source destination
			fields := strings.Fields(line)
			if len(fields) >= 10 {
				// Extract UID from the match
				// Format: owner UID match <uid> RETURN
				for i, field := range fields {
					if field == "UID" && i+1 < len(fields) {
						uidStr := fields[i+1]
						uid, err := strconv.Atoi(uidStr)
						if err != nil {
							continue
						}

						// Get username from UID
						username := getUsernameFromUID(uid)
						if username == "" {
							continue
						}

						// Parse packet and byte counts
						packets, _ := strconv.ParseUint(fields[0], 10, 64)
						bytes, _ := strconv.ParseUint(fields[1], 10, 64)

						// Get previous values from database
						prevTraffic, _ := m.db.GetTrafficStats(username, 1)
						var prevBytes uint64
						if prevTraffic != nil {
							prevBytes = prevTraffic.TotalBytes
						}

						// Calculate delta (simplified - in production, track per-user counters)
						// This is a basic implementation; for accurate per-user tracking,
						// you'd need separate chains or use nfacct/NFQUEUE
						if bytes > prevBytes {
							delta := bytes - prevBytes
							// Split roughly 50/50 for RX/TX (approximation)
							m.db.RecordTraffic(username, delta/2, delta/2)
						}
						break
					}
				}
			}
		}
	}
}

// collectVnstatTraffic collects traffic from vnstat
func (m *Monitor) collectVnstatTraffic() {
	// vnstat gives per-interface stats, not per-user
	// This would need additional correlation with active SSH sessions
	cmd := exec.Command("vnstat", "-i", m.cfg.Traffic.Interface, "--json")
	output, err := cmd.Output()
	if err != nil {
		return
	}
	// Parse vnstat JSON output and distribute among active users
	// This is a simplified placeholder
	_ = output
}

// GetUserTraffic gets current traffic for a user
func (m *Monitor) GetUserTraffic(username string) (*models.TrafficInfo, error) {
	return m.db.GetTrafficStats(username, m.cfg.Traffic.RetentionDays)
}

// GetAllTraffic gets traffic for all users
func (m *Monitor) GetAllTraffic() (map[string]*models.TrafficInfo, error) {
	users, err := m.sshMgr.ListSystemUsers()
	if err != nil {
		return nil, err
	}

	trafficMap := make(map[string]*models.TrafficInfo)
	for _, user := range users {
		traffic, err := m.GetUserTraffic(user.Username)
		if err == nil && traffic != nil {
			trafficMap[user.Username] = traffic
		}
	}

	return trafficMap, nil
}

// RefreshUserRules refreshes iptables rules for a user (call after user create/delete)
func (m *Monitor) RefreshUserRules(username string, add bool) {
	if m.cfg.Traffic.Method != "iptables" {
		return
	}

	if add {
		m.addUserIptablesRule(username)
	} else {
		m.removeUserIptablesRule(username)
	}
}

// CleanupOldData removes old traffic data
func (m *Monitor) CleanupOldData() error {
	return m.db.CleanOldTrafficLogs(m.cfg.Traffic.RetentionDays)
}

func getUID(username string) int {
	cmd := exec.Command("id", "-u", username)
	output, _ := cmd.Output()
	uid, _ := strconv.Atoi(strings.TrimSpace(string(output)))
	return uid
}

func getUsernameFromUID(uid int) string {
	cmd := exec.Command("getent", "passwd", strconv.Itoa(uid))
	output, err := cmd.Output()
	if err != nil {
		return ""
	}
	fields := strings.Split(strings.TrimSpace(string(output)), ":")
	if len(fields) > 0 {
		return fields[0]
	}
	return ""
}