// Package safehttp fetches web pages that a user names, without letting the
// request reach the server's own network.
//
// A user can give any address, also one that points at the machine that
// runs Mealie or at a device next to it. The client resolves the host,
// refuses addresses that are not public, and connects to exactly the
// address that it checked. Redirects go through the same check.
package safehttp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/html/charset"
)

var (
	// ErrBlocked means the address is not one the server may connect to.
	ErrBlocked = errors.New("safehttp: the address is not allowed")
	// ErrBadURL means the text is not an http or https address.
	ErrBadURL = errors.New("safehttp: not an http or https address")
	// ErrTooLarge means the answer is larger than the caller accepts.
	ErrTooLarge = errors.New("safehttp: the answer is too large")
)

// StatusError is an answer with a status that is not a success.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("safehttp: status %d", e.Code) }

const (
	// DefaultTimeout is the time one request can take, with its redirects and its body.
	DefaultTimeout = 20 * time.Second
	maxRedirects   = 5
	// userAgent is a browser's, because many recipe sites refuse other clients.
	userAgent = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// blocked lists the address ranges that are not on the public internet.
var blocked = prefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/32", "2001:db8::/32",
	"2002::/16", "fc00::/7", "fe80::/10", "ff00::/8",
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func in(list []netip.Prefix, ip netip.Addr) bool {
	for _, p := range list {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// IsPublic reports whether ip is an address on the public internet.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	return ip.IsValid() && !in(blocked, ip)
}

// hostList is a list of exact host names and address ranges.
type hostList struct {
	hosts map[string]bool
	nets  []netip.Prefix
}

// parseHostList reads entries such as "nas.lan", "192.168.1.20" and "10.0.0.0/8".
func parseHostList(entries []string) (hostList, error) {
	l := hostList{hosts: map[string]bool{}}
	for _, e := range entries {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if p, err := netip.ParsePrefix(e); err == nil {
			l.nets = append(l.nets, p.Masked())
			continue
		}
		if ip, err := netip.ParseAddr(e); err == nil {
			ip = ip.Unmap()
			l.nets = append(l.nets, netip.PrefixFrom(ip, ip.BitLen()))
			continue
		}
		if strings.ContainsAny(e, "/ :") {
			return hostList{}, fmt.Errorf("safehttp: %q is not a host name, an address or a range", e)
		}
		l.hosts[e] = true
	}
	return l, nil
}

func (l hostList) has(host string, ip netip.Addr) bool {
	return l.hosts[strings.ToLower(host)] || in(l.nets, ip.Unmap().WithZone(""))
}

// Config sets what a Client can reach.
type Config struct {
	// AllowHosts are host names, addresses and ranges that the client can
	// reach although they are not public, for example a recipe site on the
	// home network.
	AllowHosts []string
	// DenyHosts are host names, addresses and ranges that the client never reaches.
	DenyHosts []string
	// Timeout is the time one request can take. Zero is DefaultTimeout.
	Timeout time.Duration
	Log     *slog.Logger
}

// Client fetches pages for users. It is safe for concurrent use.
type Client struct {
	http *http.Client
	// post sends data and follows no redirect.
	post     *http.Client
	allow    hostList
	deny     hostList
	log      *slog.Logger
	resolver *net.Resolver
}

// New returns a Client.
func New(cfg Config) (*Client, error) {
	allow, err := parseHostList(cfg.AllowHosts)
	if err != nil {
		return nil, err
	}
	deny, err := parseHostList(cfg.DenyHosts)
	if err != nil {
		return nil, err
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	c := &Client{allow: allow, deny: deny, log: cfg.Log, resolver: net.DefaultResolver}
	transport := &http.Transport{
		// No proxy: a proxy would connect for us, and the check below
		// would then look at the proxy's address and not at the target's.
		Proxy:                 nil,
		DialContext:           c.dial,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: cfg.Timeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
	}
	c.http = &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return fmt.Errorf("safehttp: more than %d redirects", maxRedirects)
			}
			return checkURL(req.URL)
		},
	}
	c.post = &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
		// A redirect of a POST becomes a GET without the body, or sends
		// the body to an address that the person did not write. The
		// answer with the redirect is the result.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return c, nil
}

// check decides whether the client can connect to ip for host.
func (c *Client) check(host string, ip netip.Addr) error {
	if c.deny.has(host, ip) {
		return fmt.Errorf("%w: %s is on the deny list", ErrBlocked, host)
	}
	if !IsPublic(ip) && !c.allow.has(host, ip) {
		return fmt.Errorf("%w: %s is %s, which is not a public address", ErrBlocked, host, ip)
	}
	return nil
}

// dial resolves the host, checks every address that it has, and connects
// to one of the checked addresses. The connection cannot go to another
// address, also when the name changes its answer between two lookups.
func (c *Client) dial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := c.lookup(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	var last error
	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// Check reports whether the client may open the address. It resolves the
// host name and examines its addresses, and it connects to nothing. Use it
// before another program opens the address. That program resolves the name
// again, so Check is weaker than Get: it does not see a name that changes
// its answer, and it does not see redirects.
func (c *Client) Check(ctx context.Context, rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	if err := checkURL(u); err != nil {
		return err
	}
	_, err = c.lookup(ctx, u.Hostname())
	return err
}

// lookup resolves the host and gives its addresses when the client may
// connect to all of them.
func (c *Client) lookup(ctx context.Context, host string) ([]netip.Addr, error) {
	// A denied name is refused before anything asks the network about it.
	if c.deny.hosts[strings.ToLower(host)] {
		c.log.Warn("blocked an outgoing request", "host", host, "reason", "the host is on the deny list")
		return nil, fmt.Errorf("%w: %s is on the deny list", ErrBlocked, host)
	}
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{ip}
	} else if ips, err = c.resolver.LookupNetIP(ctx, "ip", host); err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("safehttp: %s has no address", host)
	}
	// One bad address refuses the host, so a name cannot mix a public
	// address with a private one.
	for _, ip := range ips {
		if err := c.check(host, ip); err != nil {
			c.log.Warn("blocked an outgoing request", "host", host, "address", ip.String(), "reason", err.Error())
			return nil, err
		}
	}
	return ips, nil
}

func checkURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("%w: %s", ErrBadURL, u.Redacted())
	}
	if u.User != nil {
		return fmt.Errorf("%w: an address with a user name is not accepted", ErrBadURL)
	}
	return nil
}

// Response is a fetched page or file.
type Response struct {
	Body []byte
	// URL is the address after redirects.
	URL string
	// ContentType is the Content-Type header.
	ContentType string
}

// UTF8 returns the body as UTF-8 text. It reads the character set from
// the Content-Type header and from the start of an HTML page.
func (r *Response) UTF8() []byte {
	reader, err := charset.NewReader(bytes.NewReader(r.Body), r.ContentType)
	if err != nil {
		return r.Body
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		return r.Body
	}
	return out
}

// Get fetches rawURL. accept is the Accept header. The body can have at
// most maxBytes bytes.
func (c *Client) Get(ctx context.Context, rawURL, accept string, maxBytes int64) (*Response, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	if err := checkURL(u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		// The cause is inside a *url.Error. Keep the errors of this package visible.
		for _, known := range []error{ErrBlocked, ErrBadURL} {
			if errors.Is(err, known) {
				return nil, err
			}
		}
		return nil, fmt.Errorf("safehttp: get %s: %w", u.Redacted(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Code: resp.StatusCode}
	}
	if resp.ContentLength > maxBytes {
		return nil, ErrTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("safehttp: read %s: %w", u.Redacted(), err)
	}
	if int64(len(body)) > maxBytes {
		return nil, ErrTooLarge
	}
	return &Response{Body: body, URL: resp.Request.URL.String(), ContentType: resp.Header.Get("Content-Type")}, nil
}

// PostJSON sends body, which is JSON, to rawURL with a POST. It follows no
// redirect. The error is a *StatusError when the answer is not a 2xx, and
// ErrBlocked or ErrBadURL when the client must not connect to the address.
// The body of the answer is not kept.
func (c *Client) PostJSON(ctx context.Context, rawURL string, body []byte) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	if err := checkURL(u); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBadURL, err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "*/*")
	resp, err := c.post.Do(req)
	if err != nil {
		for _, known := range []error{ErrBlocked, ErrBadURL} {
			if errors.Is(err, known) {
				return err
			}
		}
		return fmt.Errorf("safehttp: post %s: %w", u.Redacted(), err)
	}
	defer resp.Body.Close()
	// Read a little of the answer, so the connection can be used again.
	_, _ = io.CopyN(io.Discard, resp.Body, 64<<10)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &StatusError{Code: resp.StatusCode}
	}
	return nil
}

// HTTPClient returns the HTTP client of the guard, for a library that
// makes its own requests. Every connection of it goes through the guard,
// and so does every redirect.
func (c *Client) HTTPClient() *http.Client { return c.http }

// DialContext connects to an address through the guard, for a library
// that speaks another protocol than HTTP. It resolves the host, checks
// every address that it has, and connects to one of the checked ones.
func (c *Client) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return c.dial(ctx, network, address)
}
