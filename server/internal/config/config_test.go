package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address() != ":9000" {
		t.Errorf("Address = %q, want :9000", cfg.Address())
	}
}

func TestLoadTrimsBaseURL(t *testing.T) {
	t.Setenv("BASE_URL", "https://food.example.com/")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://food.example.com" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoadRejectsBadLevel(t *testing.T) {
	t.Setenv("LOG_LEVEL", "loud")
	if _, err := Load(); err == nil {
		t.Fatal("want error for bad log level")
	}
}

func TestLoadRejectsBadFormat(t *testing.T) {
	t.Setenv("LOG_FORMAT", "xml")
	if _, err := Load(); err == nil {
		t.Fatal("want error for bad log format")
	}
}

func TestLoadPort(t *testing.T) {
	t.Setenv("PORT", "8086")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address() != ":8086" {
		t.Errorf("Address = %q", cfg.Address())
	}
}

func TestLoadRejectsBadPort(t *testing.T) {
	t.Setenv("PORT", "70000")
	if _, err := Load(); err == nil {
		t.Fatal("want error for port out of range")
	}
}

func TestLoadTimeZone(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if zone, err := cfg.Location(); err != nil || zone.String() != "UTC" {
		t.Errorf("without TZ: %v, %v", zone, err)
	}
	// The names come with the program, so an image without zone files has them.
	t.Setenv("TZ", "America/New_York")
	if cfg, err = Load(); err != nil {
		t.Fatal(err)
	}
	if zone, err := cfg.Location(); err != nil || zone.String() != "America/New_York" {
		t.Errorf("with TZ: %v, %v", zone, err)
	}
	t.Setenv("TZ", "Mars/Olympus")
	if _, err := Load(); err == nil {
		t.Error("want an error for a zone that is not there")
	}
}

func TestLoadSignIn(t *testing.T) {
	for name, tc := range map[string]struct {
		env map[string]string
		ok  bool
	}{
		"ldap":              {map[string]string{"LDAP_AUTH_ENABLED": "true", "LDAP_SERVER_URL": "ldap://ldap.lan", "LDAP_BASE_DN": "dc=lan"}, true},
		"ldap without url":  {map[string]string{"LDAP_AUTH_ENABLED": "true", "LDAP_BASE_DN": "dc=lan"}, false},
		"ldap without dn":   {map[string]string{"LDAP_AUTH_ENABLED": "true", "LDAP_SERVER_URL": "ldap://ldap.lan"}, false},
		"ldaps starttls":    {map[string]string{"LDAP_AUTH_ENABLED": "true", "LDAP_SERVER_URL": "ldaps://ldap.lan", "LDAP_BASE_DN": "dc=lan", "LDAP_ENABLE_STARTTLS": "true"}, false},
		"oidc":              {map[string]string{"OIDC_AUTH_ENABLED": "true", "OIDC_CONFIGURATION_URL": "https://auth.lan/application/o/mealie/", "OIDC_CLIENT_ID": "mealie"}, true},
		"oidc without id":   {map[string]string{"OIDC_AUTH_ENABLED": "true", "OIDC_CONFIGURATION_URL": "https://auth.lan"}, false},
		"oidc groups claim": {map[string]string{"OIDC_AUTH_ENABLED": "true", "OIDC_CONFIGURATION_URL": "https://auth.lan", "OIDC_CLIENT_ID": "m", "OIDC_ADMIN_GROUP": "admins", "OIDC_GROUPS_CLAIM": " "}, false},
		"proxy":             {map[string]string{"REVERSE_PROXY_AUTH_ENABLED": "true", "REVERSE_PROXY_AUTH_SECRET": "a-long-shared-secret"}, true},
		"proxy short":       {map[string]string{"REVERSE_PROXY_AUTH_ENABLED": "true", "REVERSE_PROXY_AUTH_SECRET": "short"}, false},
		"off":               {map[string]string{"REVERSE_PROXY_AUTH_SECRET": "x"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if _, err := Load(); (err == nil) != tc.ok {
				t.Errorf("Load: %v, want ok %v", err, tc.ok)
			}
		})
	}
}
