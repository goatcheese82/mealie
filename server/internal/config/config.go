// Package config loads the server configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/caarlos0/env/v11"
)

// Config holds all runtime settings. Every field maps to one environment variable.
type Config struct {
	// Address is the host:port the HTTP server listens on.
	Address string `env:"MEALIE_ADDRESS" envDefault:":9000"`
	// BaseURL is the public URL of the instance, used in links and emails.
	BaseURL string `env:"MEALIE_BASE_URL" envDefault:"http://localhost:9000"`
	// DatabaseURL is a PostgreSQL connection string.
	DatabaseURL string `env:"MEALIE_DATABASE_URL" envDefault:"postgres://mealie:mealie@localhost:5432/mealie?sslmode=disable"`
	// DataDir holds uploaded images, assets and backups.
	DataDir string `env:"MEALIE_DATA_DIR" envDefault:"./data"`
	// LogLevel is one of debug, info, warn, error.
	LogLevel string `env:"MEALIE_LOG_LEVEL" envDefault:"info"`
	// LogFormat is text or json.
	LogFormat string `env:"MEALIE_LOG_FORMAT" envDefault:"text"`
}

// Load reads the configuration from the environment.
func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if _, err := cfg.SlogLevel(); err != nil {
		return Config{}, err
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("MEALIE_LOG_FORMAT must be text or json, got %q", cfg.LogFormat)
	}
	return cfg, nil
}

// SlogLevel converts LogLevel to a slog.Level.
func (c Config) SlogLevel() (slog.Level, error) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return 0, fmt.Errorf("MEALIE_LOG_LEVEL: %w", err)
	}
	return lvl, nil
}
