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
	// Port is the TCP port the HTTP server listens on.
	Port int `env:"PORT" envDefault:"9000"`
	// BaseURL is the public URL of the instance, used in links and emails.
	BaseURL string `env:"BASE_URL" envDefault:"http://localhost:9000"`
	// DatabaseURL is a PostgreSQL connection string.
	DatabaseURL string `env:"DATABASE_URL" envDefault:"postgresql://mealie:mealie@localhost:5432/mealie?sslmode=disable"`
	// DataDir holds uploaded images, assets and backups.
	DataDir string `env:"DATA_DIR" envDefault:"./data"`
	// LogLevel is one of debug, info, warn, error.
	LogLevel string `env:"LOG_LEVEL" envDefault:"info"`
	// LogFormat is text or json.
	LogFormat string `env:"LOG_FORMAT" envDefault:"text"`

	// AllowSignup lets people create an account and a new group without an invite.
	AllowSignup bool `env:"ALLOW_SIGNUP" envDefault:"false"`
	// SessionDays is how long a browser session lasts after its last use.
	SessionDays int `env:"SESSION_DAYS" envDefault:"30"`
	// MaxLoginAttempts is the number of failed logins that locks an account.
	MaxLoginAttempts int `env:"MAX_LOGIN_ATTEMPTS" envDefault:"5"`
	// LockoutHours is how long a locked account stays locked.
	LockoutHours int `env:"LOCKOUT_HOURS" envDefault:"24"`

	// SMTP settings. Email is off when SMTPHost is empty.
	SMTPHost     string `env:"SMTP_HOST"`
	SMTPPort     int    `env:"SMTP_PORT" envDefault:"587"`
	SMTPUser     string `env:"SMTP_USER"`
	SMTPPassword string `env:"SMTP_PASSWORD"`
	SMTPFrom     string `env:"SMTP_FROM" envDefault:"mealie@localhost"`
	// SMTPSecurity is starttls, tls or none.
	SMTPSecurity string `env:"SMTP_SECURITY" envDefault:"starttls"`

	// HTTPAllowHosts are host names, addresses and address ranges that the
	// server can fetch recipes from although they are not on the public
	// internet, separated by commas. Example: "recipes.lan,192.168.1.0/24".
	HTTPAllowHosts []string `env:"HTTP_ALLOW_HOSTS" envSeparator:","`
	// HTTPDenyHosts are host names, addresses and address ranges that the
	// server never fetches from, separated by commas.
	HTTPDenyHosts []string `env:"HTTP_DENY_HOSTS" envSeparator:","`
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
	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("PORT must be between 1 and 65535, got %d", cfg.Port)
	}
	if cfg.SessionDays < 1 || cfg.MaxLoginAttempts < 1 || cfg.LockoutHours < 0 {
		return Config{}, fmt.Errorf("SESSION_DAYS and MAX_LOGIN_ATTEMPTS must be at least 1, LOCKOUT_HOURS at least 0")
	}
	switch cfg.SMTPSecurity {
	case "starttls", "tls", "none":
	default:
		return Config{}, fmt.Errorf("SMTP_SECURITY must be starttls, tls or none, got %q", cfg.SMTPSecurity)
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("LOG_FORMAT must be text or json, got %q", cfg.LogFormat)
	}
	return cfg, nil
}

// Address returns the listen address for the HTTP server.
func (c Config) Address() string { return fmt.Sprintf(":%d", c.Port) }

// SecureCookies reports whether cookies need the Secure flag.
func (c Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// SlogLevel converts LogLevel to a slog.Level.
func (c Config) SlogLevel() (slog.Level, error) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return 0, fmt.Errorf("LOG_LEVEL: %w", err)
	}
	return lvl, nil
}
