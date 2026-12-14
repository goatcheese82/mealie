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
