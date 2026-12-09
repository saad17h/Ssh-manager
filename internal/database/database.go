package database

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"ssh-manager/internal/models"

	_ "github.com/mattn/go-sqlite3"
)

type Database struct {
	db *sql.DB
}

// New creates a new database connection
func New(dbPath string) (*Database, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}

	db, err := sql.Open("sqlite3", dbPath+"?_foreign_keys=on&_journal_mode=WAL")
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	d := &Database{db: db}
	if err := d.migrate(); err != nil {
		return nil, fmt.Errorf("failed to migrate database: %w", err)
	}

	return d, nil
}

// Close closes the database connection
func (d *Database) Close() error {
	return d.db.Close()
}

// migrate runs database migrations
func (d *Database) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS users (
		username TEXT PRIMARY KEY,
		password_hash TEXT,
		public_key TEXT,
		full_name TEXT NOT NULL,
		email TEXT,
		status TEXT NOT NULL DEFAULT 'active',
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		expires_at DATETIME,
		last_login DATETIME,
		login_count INTEGER NOT NULL DEFAULT 0,
		is_locked INTEGER NOT NULL DEFAULT 0,
		failed_logins INTEGER NOT NULL DEFAULT 0,
		shell TEXT NOT NULL DEFAULT '/bin/bash',
		home_dir TEXT,
		uid INTEGER,
		gid INTEGER
	);

	CREATE TABLE IF NOT EXISTS user_groups (
		username TEXT NOT NULL,
		group_name TEXT NOT NULL,
		PRIMARY KEY (username, group_name),
		FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS traffic_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL,
		rx_bytes INTEGER NOT NULL DEFAULT 0,
		tx_bytes INTEGER NOT NULL DEFAULT 0,
		recorded_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (username) REFERENCES users(username) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_users_status ON users(status);
	CREATE INDEX IF NOT EXISTS idx_users_expires_at ON users(expires_at);
	CREATE INDEX IF NOT EXISTS idx_traffic_logs_username ON traffic_logs(username);
	CREATE INDEX IF NOT EXISTS idx_traffic_logs_recorded_at ON traffic_logs(recorded_at);
	`

	_, err := d.db.Exec(schema)
	return err
}

// CreateUser creates a new user in the database
func (d *Database) CreateUser(user *models.User) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
	INSERT INTO users (username, password_hash, public_key, full_name, email, status, created_at, expires_at, shell, home_dir, uid, gid)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = tx.Exec(query,
		user.Username, user.PasswordHash, user.PublicKey, user.FullName, user.Email,
		user.Status, user.CreatedAt, user.ExpiresAt, user.Shell, user.HomeDir, user.UID, user.GID)
	if err != nil {
		return err
	}

	for _, group := range user.Groups {
		_, err = tx.Exec("INSERT INTO user_groups (username, group_name) VALUES (?, ?)", user.Username, group)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetUser retrieves a user by username
func (d *Database) GetUser(username string) (*models.User, error) {
	user := &models.User{}
	query := `
	SELECT username, password_hash, public_key, full_name, email, status, created_at, expires_at,
	       last_login, login_count, is_locked, failed_logins, shell, home_dir, uid, gid
	FROM users WHERE username = ?
	`
	row := d.db.QueryRow(query, username)
	var expiresAt, lastLogin sql.NullTime
	err := row.Scan(
		&user.Username, &user.PasswordHash, &user.PublicKey, &user.FullName, &user.Email,
		&user.Status, &user.CreatedAt, &expiresAt, &lastLogin, &user.LoginCount,
		&user.IsLocked, &user.FailedLogins, &user.Shell, &user.HomeDir, &user.UID, &user.GID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if expiresAt.Valid {
		user.ExpiresAt = &expiresAt.Time
	}
	if lastLogin.Valid {
		user.LastLogin = &lastLogin.Time
	}

	// Load groups
	groups, err := d.GetUserGroups(username)
	if err != nil {
		return nil, err
	}
	user.Groups = groups

	return user, nil
}

// GetUserGroups retrieves groups for a user
func (d *Database) GetUserGroups(username string) ([]string, error) {
	rows, err := d.db.Query("SELECT group_name FROM user_groups WHERE username = ?", username)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []string
	for rows.Next() {
		var group string
		if err := rows.Scan(&group); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// UpdateUser updates a user in the database
func (d *Database) UpdateUser(user *models.User) error {
	tx, err := d.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `
	UPDATE users SET
		password_hash = COALESCE(?, password_hash),
		public_key = COALESCE(?, public_key),
		full_name = COALESCE(?, full_name),
		email = COALESCE(?, email),
		status = COALESCE(?, status),
		expires_at = ?,
		shell = COALESCE(?, shell),
		is_locked = ?,
		failed_logins = ?
	WHERE username = ?
	`
	_, err = tx.Exec(query,
		user.PasswordHash, user.PublicKey, user.FullName, user.Email,
		user.Status, user.ExpiresAt, user.Shell, user.IsLocked, user.FailedLogins, user.Username)
	if err != nil {
		return err
	}

	// Update groups if provided
	if user.Groups != nil {
		_, err = tx.Exec("DELETE FROM user_groups WHERE username = ?", user.Username)
		if err != nil {
			return err
		}
		for _, group := range user.Groups {
			_, err = tx.Exec("INSERT INTO user_groups (username, group_name) VALUES (?, ?)", user.Username, group)
			if err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// DeleteUser deletes a user from the database
func (d *Database) DeleteUser(username string) error {
	_, err := d.db.Exec("DELETE FROM users WHERE username = ?", username)
	return err
}

// ListUsers retrieves users with filtering and pagination
func (d *Database) ListUsers(filter models.UserListFilter) ([]*models.User, int, error) {
	whereClause := "WHERE 1=1"
	args := []interface{}{}

	if filter.Status != nil {
		whereClause += " AND status = ?"
		args = append(args, *filter.Status)
	}
	if filter.Search != "" {
		whereClause += " AND (username LIKE ? OR full_name LIKE ? OR email LIKE ?)"
		searchTerm := "%" + filter.Search + "%"
		args = append(args, searchTerm, searchTerm, searchTerm)
	}

	// Count total
	countQuery := "SELECT COUNT(*) FROM users " + whereClause
	var total int
	err := d.db.QueryRow(countQuery, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// Build order by
	orderBy := "ORDER BY created_at DESC"
	if filter.SortBy != "" {
		validSortFields := map[string]bool{
			"username": true, "created_at": true, "expires_at": true, "last_login": true,
		}
		if validSortFields[filter.SortBy] {
			order := "ASC"
			if filter.SortOrder == "desc" {
				order = "DESC"
			}
			orderBy = fmt.Sprintf("ORDER BY %s %s", filter.SortBy, order)
		}
	}

	// Pagination
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize

	query := fmt.Sprintf(`
	SELECT username, password_hash, public_key, full_name, email, status, created_at, expires_at,
	       last_login, login_count, is_locked, failed_logins, shell, home_dir, uid, gid
	FROM users %s %s LIMIT ? OFFSET ?
	`, whereClause, orderBy)

	args = append(args, pageSize, offset)
	rows, err := d.db.Query(query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var users []*models.User
	for rows.Next() {
		user := &models.User{}
		var expiresAt, lastLogin sql.NullTime
		err := rows.Scan(
			&user.Username, &user.PasswordHash, &user.PublicKey, &user.FullName, &user.Email,
			&user.Status, &user.CreatedAt, &expiresAt, &lastLogin, &user.LoginCount,
			&user.IsLocked, &user.FailedLogins, &user.Shell, &user.HomeDir, &user.UID, &user.GID)
		if err != nil {
			return nil, 0, err
		}
		if expiresAt.Valid {
			user.ExpiresAt = &expiresAt.Time
		}
		if lastLogin.Valid {
			user.LastLogin = &lastLogin.Time
		}

		groups, err := d.GetUserGroups(user.Username)
		if err != nil {
			return nil, 0, err
		}
		user.Groups = groups

		users = append(users, user)
	}

	return users, total, nil
}

// GetStats retrieves overall statistics
func (d *Database) GetStats() (*models.UserStats, error) {
	stats := &models.UserStats{}

	// Total users
	err := d.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&stats.TotalUsers)
	if err != nil {
		return nil, err
	}

	// Active users
	err = d.db.QueryRow("SELECT COUNT(*) FROM users WHERE status = 'active' AND (expires_at IS NULL OR expires_at > datetime('now')) AND is_locked = 0").Scan(&stats.ActiveUsers)
	if err != nil {
		return nil, err
	}

	// Expired users
	err = d.db.QueryRow("SELECT COUNT(*) FROM users WHERE status = 'expired' OR (expires_at IS NOT NULL AND expires_at <= datetime('now'))").Scan(&stats.ExpiredUsers)
	if err != nil {
		return nil, err
	}

	// Locked users
	err = d.db.QueryRow("SELECT COUNT(*) FROM users WHERE is_locked = 1 OR status = 'locked'").Scan(&stats.LockedUsers)
	if err != nil {
		return nil, err
	}

	// Pending users
	err = d.db.QueryRow("SELECT COUNT(*) FROM users WHERE status = 'pending'").Scan(&stats.PendingUsers)
	if err != nil {
		return nil, err
	}

	return stats, nil
}

// RecordTraffic records traffic data for a user
func (d *Database) RecordTraffic(username string, rxBytes, txBytes uint64) error {
	_, err := d.db.Exec(
		"INSERT INTO traffic_logs (username, rx_bytes, tx_bytes) VALUES (?, ?, ?)",
		username, rxBytes, txBytes)
	return err
}

// GetTrafficStats retrieves traffic statistics for a user
func (d *Database) GetTrafficStats(username string, days int) (*models.TrafficInfo, error) {
	query := `
	SELECT 
		COALESCE(SUM(rx_bytes), 0) as total_rx,
		COALESCE(SUM(tx_bytes), 0) as total_tx
	FROM traffic_logs 
	WHERE username = ? AND recorded_at >= datetime('now', ?)
	`
	var rxBytes, txBytes uint64
	err := d.db.QueryRow(query, username, fmt.Sprintf("-%d days", days)).Scan(&rxBytes, &txBytes)
	if err != nil {
		return nil, err
	}

	return &models.TrafficInfo{
		RxBytes:    rxBytes,
		TxBytes:    txBytes,
		TotalBytes: rxBytes + txBytes,
		RxGB:       models.ToGB(rxBytes),
		TxGB:       models.ToGB(txBytes),
		TotalGB:    models.ToGB(rxBytes + txBytes),
		UpdatedAt:  time.Now(),
	}, nil
}

// CleanOldTrafficLogs removes traffic logs older than retention days
func (d *Database) CleanOldTrafficLogs(days int) error {
	_, err := d.db.Exec("DELETE FROM traffic_logs WHERE recorded_at < datetime('now', ?)", fmt.Sprintf("-%d days", days))
	return err
}