package models

import (
	"time"
)

// User represents an SSH user account
type User struct {
	Username     string     `json:"username" db:"username"`
	PasswordHash string     `json:"-" db:"password_hash"`
	PublicKey    string     `json:"public_key,omitempty" db:"public_key"`
	FullName     string     `json:"full_name" db:"full_name"`
	Email        string     `json:"email" db:"email"`
	Status       UserStatus `json:"status" db:"status"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	LastLogin    *time.Time `json:"last_login,omitempty" db:"last_login"`
	LoginCount   int        `json:"login_count" db:"login_count"`
	IsLocked     bool       `json:"is_locked" db:"is_locked"`
	FailedLogins int        `json:"failed_logins" db:"failed_logins"`
	Shell        string     `json:"shell" db:"shell"`
	HomeDir      string     `json:"home_dir" db:"home_dir"`
	UID          int        `json:"uid" db:"uid"`
	GID          int        `json:"gid" db:"gid"`
	Groups       []string   `json:"groups" db:"-"`
	Traffic      TrafficInfo `json:"traffic" db:"-"`
}

// UserStatus represents the status of a user account
type UserStatus string

const (
	StatusActive   UserStatus = "active"
	StatusExpired  UserStatus = "expired"
	StatusLocked   UserStatus = "locked"
	StatusDisabled UserStatus = "disabled"
	StatusPending  UserStatus = "pending"
)

// TrafficInfo holds traffic statistics for a user
type TrafficInfo struct {
	RxBytes   uint64 `json:"rx_bytes"`
	TxBytes   uint64 `json:"tx_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
	RxGB      float64 `json:"rx_gb"`
	TxGB      float64 `json:"tx_gb"`
	TotalGB   float64 `json:"total_gb"`
	UpdatedAt time.Time `json:"updated_at"`
}

// UserCreateRequest represents the request to create a new user
type UserCreateRequest struct {
	Username   string      `json:"username" validate:"required,alphanum,min=3,max=32"`
	Password   string      `json:"password,omitempty" validate:"omitempty,min=8"`
	PublicKey  string      `json:"public_key,omitempty" validate:"omitempty,ssh_public_key"`
	FullName   string      `json:"full_name" validate:"required,min=1,max=100"`
	Email      string      `json:"email" validate:"omitempty,email"`
	ExpiresAt  *time.Time  `json:"expires_at,omitempty"`
	Shell      string      `json:"shell,omitempty"`
	Groups     []string    `json:"groups,omitempty"`
	Status     UserStatus  `json:"status,omitempty"`
}

// UserUpdateRequest represents the request to update a user
type UserUpdateRequest struct {
	Password   *string     `json:"password,omitempty" validate:"omitempty,min=8"`
	PublicKey  *string     `json:"public_key,omitempty" validate:"omitempty,ssh_public_key"`
	FullName   *string     `json:"full_name,omitempty" validate:"omitempty,min=1,max=100"`
	Email      *string     `json:"email,omitempty" validate:"omitempty,email"`
	ExpiresAt  *time.Time  `json:"expires_at,omitempty"`
	Shell      *string     `json:"shell,omitempty"`
	Groups     []string    `json:"groups,omitempty"`
	Status     *UserStatus `json:"status,omitempty"`
	Lock       *bool       `json:"lock,omitempty"`
	Unlock     *bool       `json:"unlock,omitempty"`
}

// UserListFilter represents filters for listing users
type UserListFilter struct {
	Status     *UserStatus `json:"status,omitempty"`
	Search     string      `json:"search,omitempty"`
	SortBy     string      `json:"sort_by,omitempty"`     // username, created_at, expires_at, traffic
	SortOrder  string      `json:"sort_order,omitempty"`  // asc, desc
	Page       int         `json:"page,omitempty"`
	PageSize   int         `json:"page_size,omitempty"`
}

// UserStats represents overall statistics
type UserStats struct {
	TotalUsers     int `json:"total_users"`
	ActiveUsers    int `json:"active_users"`
	ExpiredUsers   int `json:"expired_users"`
	LockedUsers    int `json:"locked_users"`
	PendingUsers   int `json:"pending_users"`
	TotalTrafficGB float64 `json:"total_traffic_gb"`
}

// IsExpired checks if the user account has expired
func (u *User) IsExpired() bool {
	if u.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*u.ExpiresAt)
}

// IsActive checks if the user is active (not expired, not locked, not disabled)
func (u *User) IsActive() bool {
	return u.Status == StatusActive && !u.IsExpired() && !u.IsLocked
}

// DaysUntilExpiry returns the number of days until the account expires
func (u *User) DaysUntilExpiry() int {
	if u.ExpiresAt == nil {
		return -1 // No expiry
	}
	days := int(time.Until(*u.ExpiresAt).Hours() / 24)
	if days < 0 {
		return 0
	}
	return days
}

// FormatTraffic returns human-readable traffic strings
func (t *TrafficInfo) FormatTraffic() (rx, tx, total string) {
	rx = FormatBytes(t.RxBytes)
	tx = FormatBytes(t.TxBytes)
	total = FormatBytes(t.TotalBytes)
	return
}

// FormatBytes converts bytes to human readable format
func FormatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return "0 B"
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return string(rune('K'+exp)) + "B"
}

// ToGB converts bytes to GB
func ToGB(bytes uint64) float64 {
	return float64(bytes) / (1024 * 1024 * 1024)
}