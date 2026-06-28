package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config represents the root of the driftsense.yaml configuration.
type Config struct {
	Global        GlobalConfig       `yaml:"global"`
	Targets       []TargetConfig     `yaml:"targets"`
	Notifications NotificationConfig `yaml:"notifications"`
}

// GlobalConfig contains global settings.
type GlobalConfig struct {
	CacheDir      string   `yaml:"cache_dir"`
	OutputFormats []string `yaml:"output_formats"`
	ReportDir     string   `yaml:"report_dir"`
}

// TargetConfig represents a single Terraform workspace/directory to scan.
type TargetConfig struct {
	Name      string `yaml:"name"`
	Directory string `yaml:"directory"`
}

// NotificationConfig contains notification settings.
type NotificationConfig struct {
	Email EmailConfig `yaml:"email"`
}

// EmailConfig contains SMTP settings.
type EmailConfig struct {
	Enabled      bool     `yaml:"enabled"`
	SMTPServer   string   `yaml:"smtp_server"`
	SMTPPort     int      `yaml:"smtp_port"`
	FromAddress  string   `yaml:"from_address"`
	ToAddresses  []string `yaml:"to_addresses"`
}

// DefaultConfig returns a configuration with sensible defaults.
func DefaultConfig() *Config {
	home, _ := os.UserHomeDir()
	return &Config{
		Global: GlobalConfig{
			CacheDir:      filepath.Join(home, ".driftsense", "cache"),
			OutputFormats: []string{"console", "markdown"},
			ReportDir:     "./reports",
		},
		Targets: []TargetConfig{},
	}
}

// LoadConfig parses a YAML configuration file.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	// Expand ~ in cache dir if present
	if strings.HasPrefix(cfg.Global.CacheDir, "~") {
		home, _ := os.UserHomeDir()
		cfg.Global.CacheDir = filepath.Join(home, cfg.Global.CacheDir[1:])
	}

	return cfg, nil
}
