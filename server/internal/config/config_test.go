package config

import "testing"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Address != ":9000" {
		t.Errorf("Address = %q, want :9000", cfg.Address)
	}
}

func TestLoadTrimsBaseURL(t *testing.T) {
	t.Setenv("MEALIE_BASE_URL", "https://food.example.com/")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://food.example.com" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
}

func TestLoadRejectsBadLevel(t *testing.T) {
	t.Setenv("MEALIE_LOG_LEVEL", "loud")
	if _, err := Load(); err == nil {
		t.Fatal("want error for bad log level")
	}
}

func TestLoadRejectsBadFormat(t *testing.T) {
	t.Setenv("MEALIE_LOG_FORMAT", "xml")
	if _, err := Load(); err == nil {
		t.Fatal("want error for bad log format")
	}
}
