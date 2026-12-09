package config

import (
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

type Config struct {
	App      AppConfig      `mapstructure:"app"`
	SSH      SSHConfig      `mapstructure:"ssh"`
	Traffic  TrafficConfig  `mapstructure:"traffic"`
	Database DatabaseConfig `mapstructure:"database"`
	Security SecurityConfig `mapstructure:"security"`
}

type AppConfig struct {
	Name      string `mapstructure:"name"`
	Version   string `mapstructure:"version"`
	DataDir   string `mapstructure:"data_dir"`
	LogLevel  string `mapstructure:"log_level"`
}

type SSHConfig struct {
	ConfigPath        string `mapstructure:"config_path"`
	AuthorizedKeysDir string `mapstructure:"authorized_keys_dir"`
	Shell             string `mapstructure:"shell"`
	DefaultShell      string `mapstructure:"default_shell"`
	CreateHome        bool   `mapstructure:"create_home"`
	SkeletonDir       string `mapstructure:"skeleton_dir"`
}

type TrafficConfig struct {
	Enabled         bool   `mapstructure:"enabled"`
	Method          string `mapstructure:"method"`
	Interface       string `mapstructure:"interface"`
	ChainName       string `mapstructure:"chain_name"`
	RetentionDays   int    `mapstructure:"retention_days"`
	UpdateInterval  int    `mapstructure:"update_interval"`
}

type DatabaseConfig struct {
	Path string `mapstructure:"path"`
}

type SecurityConfig struct {
	MinPasswordLength int  `mapstructure:"min_password_length"`
	RequireUppercase  bool `mapstructure:"require_uppercase"`
	RequireLowercase  bool `mapstructure:"require_lowercase"`
	RequireNumbers    bool `mapstructure:"require_numbers"`
	RequireSpecial    bool `mapstructure:"require_special"`
	SSHKeyOnly        bool `mapstructure:"ssh_key_only"`
}

var cfg *Config

// Load loads the configuration from file and environment variables
func Load(configPath string) (*Config, error) {
	v := viper.New()
	
	// Set defaults
	setDefaults(v)
	
	// Config file
	if configPath != "" {
		v.SetConfigFile(configPath)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath("/etc/ssh-manager")
		v.AddConfigPath("$HOME/.ssh-manager")
		v.AddConfigPath(".")
	}
	
	// Environment variables
	v.SetEnvPrefix("SSH_MANAGER")
	v.AutomaticEnv()
	
	// Read config file
	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
		// Config file not found, use defaults
	}
	
	cfg = &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, err
	}
	
	// Ensure data directory exists
	if err := os.MkdirAll(cfg.App.DataDir, 0755); err != nil {
		return nil, err
	}
	
	return cfg, nil
}

// Get returns the loaded configuration
func Get() *Config {
	return cfg
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
	homeDir, _ := os.UserHomeDir()
	
	v.SetDefault("app.name", "SSH Manager")
	v.SetDefault("app.version", "1.0.0")
	v.SetDefault("app.data_dir", "/etc/ssh-manager")
	v.SetDefault("app.log_level", "info")
	
	v.SetDefault("ssh.config_path", "/etc/ssh/sshd_config")
	v.SetDefault("ssh.authorized_keys_dir", "/home")
	v.SetDefault("ssh.shell", "/bin/bash")
	v.SetDefault("ssh.default_shell", "/bin/bash")
	v.SetDefault("ssh.create_home", true)
	v.SetDefault("ssh.skeleton_dir", "/etc/skel")
	
	v.SetDefault("traffic.enabled", true)
	v.SetDefault("traffic.method", "iptables")
	v.SetDefault("traffic.interface", "eth0")
	v.SetDefault("traffic.chain_name", "SSH_MANAGER_ACCT")
	v.SetDefault("traffic.retention_days", 30)
	v.SetDefault("traffic.update_interval", 60)
	
	v.SetDefault("database.path", filepath.Join("/etc/ssh-manager", "users.db"))
	
	v.SetDefault("security.min_password_length", 8)
	v.SetDefault("security.require_uppercase", true)
	v.SetDefault("security.require_lowercase", true)
	v.SetDefault("security.require_numbers", true)
	v.SetDefault("security.require_special", false)
	v.SetDefault("security.ssh_key_only", false)
}