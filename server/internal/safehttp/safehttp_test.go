package safehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestIsPublic(t *testing.T) {
	for addr, want := range map[string]bool{
		"93.184.216.34":          true,
		"2606:2800:220:1::1":     true,
		"127.0.0.1":              false,
		"10.1.2.3":               false,
		"172.16.0.1":             false,
		"172.32.0.1":             true,
		"192.168.1.1":            false,
		"169.254.169.254":        false, // cloud metadata
		"100.64.0.1":             false, // carrier-grade NAT
		"0.0.0.0":                false,
		"224.0.0.1":              false,
		"255.255.255.255":        false,
		"::1":                    false,
		"::":                     false,
		"fe80::1":                false,
		"fd00::1":                false,
		"::ffff:127.0.0.1":       false, // IPv4 inside IPv6
		"::ffff:93.184.216.34":   true,
		"64:ff9b::7f00:1":        false, // NAT64 of 127.0.0.1
		"2002:7f00:1::":          false, // 6to4 of 127.0.0.1
		"fe80::1%eth0":           false,
		"2001:db8::1":            false,
		"198.51.100.7":           false,
		"1.1.1.1":                true,
		"2001:4860:4860::8888":   true,
		"192.0.0.1":              false,
		"203.0.113.9":            false,
		"198.18.0.1":             false,
		"240.0.0.1":              false,
		"ff02::1":                false,
		"100::1":                 false,
		"2001::1":                false, // Teredo
		"64:ff9b:1::1":           false,
		"192.88.99.1":            false,
		"172.31.255.255":         false,
		"100.127.255.255":        false,
		"100.128.0.0":            true,
		"11.0.0.1":               true,
		"::ffff:10.0.0.1":        false,
		"::ffff:169.254.169.254": false,
	} {
		if got := IsPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", addr, got, want)
		}
	}
	if IsPublic(netip.Addr{}) {
		t.Error("the zero address is not public")
	}
}

func TestParseHostList(t *testing.T) {
	l, err := parseHostList([]string{" NAS.lan ", "", "192.168.1.20", "10.0.0.0/8", "fd00::/8"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		host, ip string
		want     bool
	}{
		{"nas.lan", "8.8.8.8", true},
		{"Nas.LAN", "8.8.8.8", true},
		{"other.lan", "192.168.1.20", true},
		{"other.lan", "192.168.1.21", false},
		{"other.lan", "10.9.9.9", true},
		{"other.lan", "::ffff:10.9.9.9", true},
		{"other.lan", "fd12::1", true},
		{"other.lan", "8.8.8.8", false},
	} {
		if got := l.has(c.host, netip.MustParseAddr(c.ip)); got != c.want {
			t.Errorf("has(%s, %s) = %v, want %v", c.host, c.ip, got, c.want)
		}
	}
	for _, bad := range []string{"http://nas.lan", "nas.lan:8080", "10.0.0.0/99", "a b"} {
		if _, err := parseHostList([]string{bad}); err == nil {
			t.Errorf("parseHostList(%q) must fail", bad)
		}
	}
}

func newClient(t *testing.T, cfg Config) *Client {
	t.Helper()
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestGet(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/page", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.UserAgent(), "Mozilla") || r.Header.Get("Accept") != "text/html" {
			http.Error(w, "headers", http.StatusTeapot)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		_, _ = w.Write([]byte("<html><body>cr\xe8me</body></html>"))
	})
	mux.HandleFunc("/meta", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html><head><meta charset=\"windows-1252\"></head><body>caf\xe9</body></html>"))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/page", http.StatusFound) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/to-private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	})
	mux.HandleFunc("/to-file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "file:///etc/passwd")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(make([]byte, 2000)) })
	mux.HandleFunc("/big-stream", func(w http.ResponseWriter, _ *http.Request) {
		// No Content-Length, so only the read can find the size.
		w.(http.Flusher).Flush()
		_, _ = w.Write(make([]byte, 2000))
	})
	mux.HandleFunc("/missing", http.NotFound)
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := context.Background()

	t.Run("a local address is refused", func(t *testing.T) {
		c := newClient(t, Config{})
		_, err := c.Get(ctx, srv.URL+"/page", "text/html", 1000)
		if !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v, want ErrBlocked", err)
		}
		for _, target := range []string{"http://localhost:1/", "http://[::1]:1/", "http://169.254.169.254/", "http://0.0.0.0:1/", "http://10.0.0.1/", "http://[::ffff:127.0.0.1]:1/"} {
			if _, err := c.Get(ctx, target, "text/html", 1000); !errors.Is(err, ErrBlocked) {
				t.Errorf("%s: err = %v, want ErrBlocked", target, err)
			}
		}
	})

	t.Run("bad addresses", func(t *testing.T) {
		c := newClient(t, Config{})
		for _, target := range []string{"", "soup", "ftp://example.com/x", "file:///etc/passwd", "http://", "https://user:secret@example.com/", "http://exa mple.com/"} {
			if _, err := c.Get(ctx, target, "text/html", 1000); !errors.Is(err, ErrBadURL) {
				t.Errorf("%q: err = %v, want ErrBadURL", target, err)
			}
		}
		// The password of a refused address is not in the error text.
		_, err := c.Get(ctx, "https://user:secret@example.com/", "text/html", 1000)
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("err = %v", err)
		}
	})

	allowed := newClient(t, Config{AllowHosts: []string{"127.0.0.1"}})

	t.Run("an allowed address", func(t *testing.T) {
		r, err := allowed.Get(ctx, srv.URL+"/page", "text/html", 1000)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(r.UTF8()); got != "<html><body>crème</body></html>" {
			t.Fatalf("body = %q", got)
		}
		if r.URL != srv.URL+"/page" {
			t.Fatalf("url = %q", r.URL)
		}
		r, err = allowed.Get(ctx, srv.URL+"/meta", "text/html", 1000)
		if err != nil || !strings.Contains(string(r.UTF8()), "café") {
			t.Fatalf("meta charset: %v %q", err, r.UTF8())
		}
	})

	t.Run("redirects", func(t *testing.T) {
		r, err := allowed.Get(ctx, srv.URL+"/redirect", "text/html", 1000)
		if err != nil || r.URL != srv.URL+"/page" {
			t.Fatalf("redirect: %v %+v", err, r)
		}
		if _, err := allowed.Get(ctx, srv.URL+"/loop", "text/html", 1000); err == nil || !strings.Contains(err.Error(), "redirects") {
			t.Fatalf("loop: %v", err)
		}
		// A redirect cannot leave the allowed addresses.
		if _, err := allowed.Get(ctx, srv.URL+"/to-private", "text/html", 1000); !errors.Is(err, ErrBlocked) {
			t.Fatalf("to-private: %v", err)
		}
		if _, err := allowed.Get(ctx, srv.URL+"/to-file", "text/html", 1000); !errors.Is(err, ErrBadURL) {
			t.Fatalf("to-file: %v", err)
		}
	})

	t.Run("limits", func(t *testing.T) {
		for _, path := range []string{"/big", "/big-stream"} {
			if _, err := allowed.Get(ctx, srv.URL+path, "text/html", 1999); !errors.Is(err, ErrTooLarge) {
				t.Fatalf("%s: err = %v, want ErrTooLarge", path, err)
			}
			if r, err := allowed.Get(ctx, srv.URL+path, "text/html", 2000); err != nil || len(r.Body) != 2000 {
				t.Fatalf("%s at the limit: %v", path, err)
			}
		}
		var status *StatusError
		if _, err := allowed.Get(ctx, srv.URL+"/missing", "text/html", 1000); !errors.As(err, &status) || status.Code != 404 {
			t.Fatalf("missing: %v", err)
		}
		fast := newClient(t, Config{AllowHosts: []string{"127.0.0.0/8"}, Timeout: 200 * time.Millisecond})
		start := time.Now()
		if _, err := fast.Get(ctx, srv.URL+"/slow", "text/html", 1000); err == nil || time.Since(start) > 3*time.Second {
			t.Fatalf("slow: err = %v after %v", err, time.Since(start))
		}
	})

	t.Run("deny wins over allow", func(t *testing.T) {
		c := newClient(t, Config{AllowHosts: []string{"127.0.0.1"}, DenyHosts: []string{"127.0.0.0/8"}})
		if _, err := c.Get(ctx, srv.URL+"/page", "text/html", 1000); !errors.Is(err, ErrBlocked) {
			t.Fatalf("err = %v, want ErrBlocked", err)
		}
		u, _ := url.Parse(srv.URL)
		byName := newClient(t, Config{AllowHosts: []string{"localhost"}, DenyHosts: []string{"LOCALHOST"}})
		if _, err := byName.Get(ctx, fmt.Sprintf("http://localhost:%s/page", u.Port()), "text/html", 1000); !errors.Is(err, ErrBlocked) {
			t.Fatalf("by name: err = %v, want ErrBlocked", err)
		}
	})

	t.Run("a denied name is refused without a lookup", func(t *testing.T) {
		c := newClient(t, Config{DenyHosts: []string{"Denied.Example"}})
		start := time.Now()
		if _, err := c.Get(ctx, "http://denied.example/page", "text/html", 1000); !errors.Is(err, ErrBlocked) || time.Since(start) > time.Second {
			t.Fatalf("err = %v after %v, want ErrBlocked at once", err, time.Since(start))
		}
	})

	t.Run("a host name can be allowed", func(t *testing.T) {
		u, _ := url.Parse(srv.URL)
		c := newClient(t, Config{AllowHosts: []string{"localhost"}})
		r, err := c.Get(ctx, fmt.Sprintf("http://localhost:%s/page", u.Port()), "text/html", 1000)
		if err != nil {
			// localhost can resolve to ::1 only, where the test server does not listen.
			t.Skipf("localhost did not reach the test server: %v", err)
		}
		if len(r.Body) == 0 {
			t.Fatal("empty body")
		}
		// The name is allowed, the address is not.
		if _, err := c.Get(ctx, srv.URL+"/page", "text/html", 1000); !errors.Is(err, ErrBlocked) {
			t.Fatalf("by address: err = %v, want ErrBlocked", err)
		}
	})
}

// Check examines an address for a program that opens it itself.
func TestCheck(t *testing.T) {
	ctx := context.Background()
	c := newClient(t, Config{AllowHosts: []string{"10.1.2.3"}, DenyHosts: []string{"denied.test", "1.0.0.1"}})
	for _, target := range []string{"http://localhost:1/", "http://[::1]:1/", "http://169.254.169.254/x", "http://10.0.0.1/", "http://[::ffff:127.0.0.1]/", "http://denied.test/video", "https://1.0.0.1/"} {
		if err := c.Check(ctx, target); !errors.Is(err, ErrBlocked) {
			t.Errorf("%s: err = %v, want ErrBlocked", target, err)
		}
	}
	for _, target := range []string{"", "video", "ftp://example.com/x", "file:///etc/passwd", "https://user:secret@example.com/", "-o/tmp/x"} {
		if err := c.Check(ctx, target); !errors.Is(err, ErrBadURL) {
			t.Errorf("%q: err = %v, want ErrBadURL", target, err)
		}
	}
	// A public address and an address on the allow list pass. Nothing connects to them.
	for _, target := range []string{"https://1.1.1.1/watch?v=1", " http://10.1.2.3:8096/video "} {
		if err := c.Check(ctx, target); err != nil {
			t.Errorf("%s: %v", target, err)
		}
	}
}

func TestPostJSON(t *testing.T) {
	var got []string
	mux := http.NewServeMux()
	mux.HandleFunc("/hook", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.Header.Get("Content-Type")+" "+string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/hook", http.StatusFound) })
	mux.HandleFunc("/keep", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hook", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/broken", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "no", http.StatusInternalServerError) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ctx := context.Background()
	local := newClient(t, Config{AllowHosts: []string{"127.0.0.1"}})

	if err := local.PostJSON(ctx, srv.URL+"/hook", []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != `POST application/json; charset=utf-8 {"a":1}` {
		t.Errorf("request: %q", got)
	}
	// A redirect is the answer. The data does not go to the next address.
	for _, path := range []string{"/redirect", "/keep"} {
		var status *StatusError
		if err := local.PostJSON(ctx, srv.URL+path, []byte(`{}`)); !errors.As(err, &status) || status.Code/100 != 3 {
			t.Errorf("%s: %v", path, err)
		}
	}
	if len(got) != 1 {
		t.Errorf("a redirect was followed: %q", got)
	}
	var status *StatusError
	if err := local.PostJSON(ctx, srv.URL+"/broken", []byte(`{}`)); !errors.As(err, &status) || status.Code != 500 {
		t.Errorf("broken: %v", err)
	}
	if err := newClient(t, Config{}).PostJSON(ctx, srv.URL+"/hook", []byte(`{}`)); !errors.Is(err, ErrBlocked) {
		t.Errorf("a local address: %v", err)
	}
	for _, bad := range []string{"file:///etc/passwd", "ftp://example.com/x", "//example.com", "http://", ""} {
		if err := local.PostJSON(ctx, bad, []byte(`{}`)); !errors.Is(err, ErrBadURL) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if len(got) != 1 {
		t.Errorf("requests: %q", got)
	}
}
