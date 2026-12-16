package integrations

import (
	"errors"
	"strings"
	"testing"
)

func TestServiceOf(t *testing.T) {
	for in, want := range map[string]string{
		"ntfy://ntfy.sh/kitchen":           "ntfy",
		"ntfys://ntfy.sh/kitchen":          "ntfys",
		" Discord://token@id":              "discord",
		"generic+https://example.com/hook": "generic",
		"nonsense":                         "",
		"":                                 "",
		"https://example.com":              "https",
	} {
		if got := ServiceOf(in); got != want {
			t.Errorf("ServiceOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetail(t *testing.T) {
	const address = "telegram://110201543:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw@telegram?chats=@kitchen"
	err := errors.New("failed to send: POST https://api.telegram.org/bot110201543:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw/sendMessage\n  401 Unauthorized, address " + address)
	got := detail(err, address)
	for _, secret := range []string{"110201543", "AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw", "kitchen", address} {
		if strings.Contains(got, secret) {
			t.Errorf("%q has %q", got, secret)
		}
	}
	if !strings.Contains(got, "401 Unauthorized") || !strings.Contains(got, "(address)") || strings.Contains(got, "\n") {
		t.Errorf("detail: %q", got)
	}
	long := detail(errors.New(strings.Repeat("é", 500)), address)
	if n := len([]rune(long)); n != 301 {
		t.Errorf("long detail has %d runes", n)
	}
}

func TestRedactKeepsWords(t *testing.T) {
	const address = "generic://hooks.example.com:8443/fail?token=abc"
	got := redact("generic: failed to send to "+address+": 500, hooks.example.com:8443/fail?token=abc", address)
	if got != "generic: failed to send to (address): 500, ***:***/***?***=***" {
		t.Errorf("redact: %q", got)
	}
	got = redact("POST https://hooks.example.com:8443/fail failed", address)
	if strings.Contains(got, "hooks.example.com") || strings.Contains(got, "8443") || !strings.HasSuffix(got, "/*** failed") {
		t.Errorf("redact: %q", got)
	}
}

func TestAllowServices(t *testing.T) {
	all, err := allowServices(nil)
	if err != nil || len(all) != len(AllServices()) {
		t.Errorf("none: %v %v", all, err)
	}
	some, err := allowServices([]string{" Ntfy", "discord", "", "ntfy"})
	if err != nil || strings.Join(some, ",") != "discord,ntfy" {
		t.Errorf("some: %v %v", some, err)
	}
	for _, bad := range []string{"logger", "apprise", "json"} {
		if _, err := allowServices([]string{bad}); err == nil {
			t.Errorf("%s is allowed", bad)
		}
	}
	s := &Service{services: some}
	if _, err := s.sender("gotify://example.com/token", nil); err == nil || !strings.Contains(err.Error(), "does not send to the service gotify") {
		t.Errorf("gotify: %v", err)
	}
	if _, err := s.sender("nonsense", nil); err == nil || !strings.Contains(err.Error(), "name of a service") {
		t.Errorf("nonsense: %v", err)
	}
}

func TestServicesLeaveOutTheLog(t *testing.T) {
	s := AllServices()
	if len(s) < 20 {
		t.Errorf("services: %v", s)
	}
	for _, name := range s {
		if name == "logger" {
			t.Error("logger is a service")
		}
	}
}
