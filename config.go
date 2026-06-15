package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

const (
	configDirName  = ".config/omnibrief"
	configFileName = "config.yaml"

	// DefaultModel is the Gemini model used for summarisation.
	DefaultModel = "gemini-3.1-flash-lite"

	// DefaultMaxBodyBytes caps each scraped HTTP response at 2 MB.
	DefaultMaxBodyBytes int64 = 2 * 1024 * 1024
)

// Config holds all application settings persisted in config.yaml.
type Config struct {
	Endpoints    []string `mapstructure:"endpoints"`
	APIKey       string   `mapstructure:"api_key"`
	Model        string   `mapstructure:"model"`
	MaxBodyBytes int64    `mapstructure:"max_body_bytes"`
}

func defaultEndpoints() []string {
	return []string{
		"https://news.ycombinator.com/rss",
		"https://go.dev/blog/feed.atom",
		"https://arstechnica.com/feed/",
	}
}

func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home dir: %w", err)
	}
	return filepath.Join(home, configDirName, configFileName), nil
}

// LoadConfig reads the YAML config from disk, creating it with defaults if
// the file is absent.  It no longer uses os.Stat before ReadInConfig
// (eliminates TOCTOU race).
func LoadConfig() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.SetDefault("endpoints", defaultEndpoints())
	v.SetDefault("api_key", "")
	v.SetDefault("model", DefaultModel)
	v.SetDefault("max_body_bytes", DefaultMaxBodyBytes)

	if err := v.ReadInConfig(); err != nil {
		// File simply doesn't exist yet — create it with defaults.
		if os.IsNotExist(err) {
			cfg := &Config{
				Endpoints:    defaultEndpoints(),
				Model:        DefaultModel,
				MaxBodyBytes: DefaultMaxBodyBytes,
			}
			if saveErr := SaveConfig(cfg); saveErr != nil {
				// Non-fatal: warn but still return usable defaults.
				fmt.Fprintf(os.Stderr, "warning: could not save default config: %v\n", saveErr)
			}
			return cfg, nil
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	// Sanitise: fill in missing / invalid values so callers can trust the struct.
	if len(cfg.Endpoints) == 0 {
		cfg.Endpoints = defaultEndpoints()
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = DefaultMaxBodyBytes
	}

	return &cfg, nil
}

// SaveConfig writes the full config to disk, creating parent directories as
// needed.  It uses WriteConfigAs which always overwrites, removing the
// ambiguous WriteConfig → SafeWriteConfig fallback that produced dead code.
func SaveConfig(cfg *Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.Set("endpoints", cfg.Endpoints)
	v.Set("api_key", cfg.APIKey)
	v.Set("model", cfg.Model)
	v.Set("max_body_bytes", cfg.MaxBodyBytes)

	// WriteConfigAs always writes to the given path regardless of file existence.
	if err := v.WriteConfigAs(path); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// GetAPIKey returns the API key from the environment (highest priority) or the
// config file.
func GetAPIKey(cfg *Config) string {
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		return key
	}
	if cfg != nil && cfg.APIKey != "" {
		return cfg.APIKey
	}
	return ""
}
