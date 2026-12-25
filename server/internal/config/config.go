// Package config loads the server configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
	// The names of the time zones, for an image that has no zone files.
	_ "time/tzdata"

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

	// TimeZone is the IANA name of the time zone of the people who use the
	// server, for example America/New_York. The day of a meal plan ends at
	// midnight in this zone.
	TimeZone string `env:"TZ" envDefault:"UTC"`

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
	// NotifierServices are the Shoutrrr services that notifiers can use,
	// separated by commas, such as "ntfy,discord". Empty allows every one.
	NotifierServices []string `env:"NOTIFIER_SERVICES" envSeparator:","`

	// The language model. The AI imports are off when AIModel is empty.
	// AIBaseURL is the address of an API in the form of OpenAI's chat
	// completions, for example http://ollama:11434/v1.
	AIBaseURL string `env:"AI_BASE_URL" envDefault:"https://api.openai.com/v1"`
	// AIAPIKey is the key of the provider. A local server needs none.
	AIAPIKey string `env:"AI_API_KEY"`
	// AIModel is the model that makes recipes from text.
	AIModel string `env:"AI_MODEL"`
	// AIImageModel is the model that reads photos. It can be the same as
	// AIModel. The import of photos is off when it is empty.
	AIImageModel string `env:"AI_IMAGE_MODEL"`
	// AIImageBaseURL and AIImageAPIKey are for an image model at another
	// provider. Empty means the same as for AIModel.
	AIImageBaseURL string `env:"AI_IMAGE_BASE_URL"`
	AIImageAPIKey  string `env:"AI_IMAGE_API_KEY"`
	// AIAudioModel is the model that writes down the speech of a video,
	// for example whisper-1. Without it, a video needs subtitles.
	AIAudioModel string `env:"AI_AUDIO_MODEL"`
	// AIAudioBaseURL and AIAudioAPIKey are for a speech model at another
	// provider. Empty means the same as for AIModel.
	AIAudioBaseURL string `env:"AI_AUDIO_BASE_URL"`
	AIAudioAPIKey  string `env:"AI_AUDIO_API_KEY"`
	// AITimeoutSeconds is the limit of one request to a model.
	AITimeoutSeconds int `env:"AI_TIMEOUT_SECONDS" envDefault:"300"`
	// YTDLPCookiesFile is a cookie file in the Netscape format that yt-dlp
	// uses for video sites that want a login.
	YTDLPCookiesFile string `env:"YTDLP_COOKIES_FILE"`

	// Microsoft To Do. MSTodoClientID and MSTodoClientSecret are of an app
	// registration in Microsoft Entra, which lets a household keep a
	// shopping list and a list of Microsoft To Do the same. The feature is
	// off when MSTodoClientID is empty.
	MSTodoClientID     string `env:"MSTODO_CLIENT_ID"`
	MSTodoClientSecret string `env:"MSTODO_CLIENT_SECRET"`
	// MSTodoTenant says which accounts can sign in: common for all
	// accounts, consumers for personal accounts only, or the id of the
	// directory of an organization.
	MSTodoTenant string `env:"MSTODO_TENANT" envDefault:"common"`

	// DefaultGroup and DefaultHousehold name the household that people
	// join when LDAP, OpenID Connect or a reverse proxy makes their account.
	// Empty means the oldest group and its oldest household.
	DefaultGroup     string `env:"DEFAULT_GROUP"`
	DefaultHousehold string `env:"DEFAULT_HOUSEHOLD"`

	// LDAP checks passwords with a directory.
	LDAPEnabled       bool   `env:"LDAP_AUTH_ENABLED"`
	LDAPServerURL     string `env:"LDAP_SERVER_URL"`
	LDAPTLSInsecure   bool   `env:"LDAP_TLS_INSECURE"`
	LDAPTLSCACertFile string `env:"LDAP_TLS_CACERTFILE"`
	LDAPStartTLS      bool   `env:"LDAP_ENABLE_STARTTLS"`
	LDAPBaseDN        string `env:"LDAP_BASE_DN"`
	LDAPQueryBind     string `env:"LDAP_QUERY_BIND"`
	LDAPQueryPassword string `env:"LDAP_QUERY_PASSWORD"`
	LDAPUserFilter    string `env:"LDAP_USER_FILTER"`
	LDAPAdminFilter   string `env:"LDAP_ADMIN_FILTER"`
	LDAPIDAttribute   string `env:"LDAP_ID_ATTRIBUTE" envDefault:"uid"`
	LDAPMailAttribute string `env:"LDAP_MAIL_ATTRIBUTE" envDefault:"mail"`
	LDAPNameAttribute string `env:"LDAP_NAME_ATTRIBUTE" envDefault:"name"`

	// OpenID Connect signs people in with a provider such as Authentik.
	OIDCEnabled          bool     `env:"OIDC_AUTH_ENABLED"`
	OIDCConfigurationURL string   `env:"OIDC_CONFIGURATION_URL"`
	OIDCClientID         string   `env:"OIDC_CLIENT_ID"`
	OIDCClientSecret     string   `env:"OIDC_CLIENT_SECRET"`
	OIDCProviderName     string   `env:"OIDC_PROVIDER_NAME" envDefault:"OAuth"`
	OIDCSignup           bool     `env:"OIDC_SIGNUP_ENABLED" envDefault:"true"`
	OIDCRequireVerified  bool     `env:"OIDC_REQUIRES_EMAIL_VERIFICATION" envDefault:"true"`
	OIDCUserGroup        string   `env:"OIDC_USER_GROUP"`
	OIDCAdminGroup       string   `env:"OIDC_ADMIN_GROUP"`
	OIDCAutoRedirect     bool     `env:"OIDC_AUTO_REDIRECT"`
	OIDCUserClaim        string   `env:"OIDC_USER_CLAIM" envDefault:"email"`
	OIDCNameClaim        string   `env:"OIDC_NAME_CLAIM" envDefault:"name"`
	OIDCGroupsClaim      string   `env:"OIDC_GROUPS_CLAIM" envDefault:"groups"`
	OIDCScopes           []string `env:"OIDC_SCOPES_OVERRIDE" envSeparator:" "`
	OIDCTLSCACertFile    string   `env:"OIDC_TLS_CACERTFILE"`

	// A reverse proxy names the person in a header.
	ProxyEnabled      bool   `env:"REVERSE_PROXY_AUTH_ENABLED"`
	ProxyHeader       string `env:"REVERSE_PROXY_AUTH_HEADER" envDefault:"X-Forwarded-User"`
	ProxySignup       bool   `env:"REVERSE_PROXY_AUTH_SIGNUP_ENABLED"`
	ProxySecret       string `env:"REVERSE_PROXY_AUTH_SECRET"`
	ProxySecretHeader string `env:"REVERSE_PROXY_AUTH_SECRET_HEADER" envDefault:"X-Mealie-Reverse-Proxy-Secret"`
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
	if cfg.AITimeoutSeconds < 1 || cfg.AITimeoutSeconds > 3600 {
		return Config{}, fmt.Errorf("AI_TIMEOUT_SECONDS must be between 1 and 3600, got %d", cfg.AITimeoutSeconds)
	}
	if _, err := cfg.Location(); err != nil {
		return Config{}, err
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("LOG_FORMAT must be text or json, got %q", cfg.LogFormat)
	}
	if err := cfg.checkSignIn(); err != nil {
		return Config{}, err
	}
	cfg.MSTodoClientID, cfg.MSTodoTenant = strings.TrimSpace(cfg.MSTodoClientID), strings.TrimSpace(cfg.MSTodoTenant)
	if cfg.MSTodoClientID != "" && strings.TrimSpace(cfg.MSTodoClientSecret) == "" {
		return Config{}, fmt.Errorf("MSTODO_CLIENT_ID needs MSTODO_CLIENT_SECRET, the client secret of the app registration")
	}
	if strings.ContainsAny(cfg.MSTodoTenant, "/?# ") {
		return Config{}, fmt.Errorf("MSTODO_TENANT must be common, consumers, organizations or the id of a directory, got %q", cfg.MSTodoTenant)
	}
	return cfg, nil
}

// checkSignIn checks the settings of LDAP, OpenID Connect and the proxy.
func (c Config) checkSignIn() error {
	if c.LDAPEnabled {
		if !strings.HasPrefix(c.LDAPServerURL, "ldap://") && !strings.HasPrefix(c.LDAPServerURL, "ldaps://") {
			return fmt.Errorf("LDAP_SERVER_URL must start with ldap:// or ldaps://, got %q", c.LDAPServerURL)
		}
		if strings.TrimSpace(c.LDAPBaseDN) == "" {
			return fmt.Errorf("LDAP_AUTH_ENABLED needs LDAP_BASE_DN")
		}
		if c.LDAPStartTLS && strings.HasPrefix(c.LDAPServerURL, "ldaps://") {
			return fmt.Errorf("LDAP_ENABLE_STARTTLS is for ldap:// addresses; ldaps:// is TLS already")
		}
	}
	if c.OIDCEnabled {
		if !strings.HasPrefix(c.OIDCConfigurationURL, "https://") && !strings.HasPrefix(c.OIDCConfigurationURL, "http://") {
			return fmt.Errorf("OIDC_CONFIGURATION_URL must be the address of the provider, got %q", c.OIDCConfigurationURL)
		}
		if strings.TrimSpace(c.OIDCClientID) == "" {
			return fmt.Errorf("OIDC_AUTH_ENABLED needs OIDC_CLIENT_ID")
		}
		if (c.OIDCUserGroup != "" || c.OIDCAdminGroup != "") && strings.TrimSpace(c.OIDCGroupsClaim) == "" {
			return fmt.Errorf("OIDC_USER_GROUP and OIDC_ADMIN_GROUP need OIDC_GROUPS_CLAIM")
		}
	}
	if c.ProxyEnabled {
		if strings.TrimSpace(c.ProxyHeader) == "" || strings.TrimSpace(c.ProxySecretHeader) == "" {
			return fmt.Errorf("REVERSE_PROXY_AUTH_HEADER and REVERSE_PROXY_AUTH_SECRET_HEADER must not be empty")
		}
		// Without a secret, any request that reaches the server without
		// the proxy could name any person.
		if len(c.ProxySecret) < 16 {
			return fmt.Errorf("REVERSE_PROXY_AUTH_ENABLED needs REVERSE_PROXY_AUTH_SECRET of at least 16 characters, which the proxy sends in %s", c.ProxySecretHeader)
		}
	}
	return nil
}

// or returns value, or fallback when value is empty.
func or(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// AI returns the settings of the language models for the ai package. The
// image model and the speech model use the address and the key of the
// text model when they have none of their own.
func (c Config) AI() (text, image, audio struct{ BaseURL, APIKey, Model string }) {
	text.BaseURL, text.APIKey, text.Model = c.AIBaseURL, c.AIAPIKey, c.AIModel
	image.BaseURL, image.Model = or(c.AIImageBaseURL, c.AIBaseURL), c.AIImageModel
	audio.BaseURL, audio.Model = or(c.AIAudioBaseURL, c.AIBaseURL), c.AIAudioModel
	// A key goes only to the address that it was given for.
	image.APIKey, audio.APIKey = c.AIImageAPIKey, c.AIAudioAPIKey
	if strings.TrimSpace(c.AIImageBaseURL) == "" {
		image.APIKey = or(c.AIImageAPIKey, c.AIAPIKey)
	}
	if strings.TrimSpace(c.AIAudioBaseURL) == "" {
		audio.APIKey = or(c.AIAudioAPIKey, c.AIAPIKey)
	}
	return text, image, audio
}

// Location returns the time zone of TimeZone.
func (c Config) Location() (*time.Location, error) {
	name := strings.TrimSpace(c.TimeZone)
	// "Local" is the zone of the machine, which is TZ again.
	if name == "" || name == "Local" {
		return time.UTC, nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("TZ must be the name of a time zone such as America/New_York, got %q", c.TimeZone)
	}
	return zone, nil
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
