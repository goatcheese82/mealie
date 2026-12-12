package main

import "testing"

func TestHealthURL(t *testing.T) {
	cases := map[string]string{
		":9000":         "http://127.0.0.1:9000/api/v1/health",
		"0.0.0.0:8080":  "http://127.0.0.1:8080/api/v1/health",
		"[::]:9000":     "http://127.0.0.1:9000/api/v1/health",
		"10.0.0.5:9000": "http://10.0.0.5:9000/api/v1/health",
	}
	for in, want := range cases {
		got, err := healthURL(in)
		if err != nil || got != want {
			t.Errorf("healthURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := healthURL("9000"); err == nil {
		t.Error("want error for address without colon")
	}
}
