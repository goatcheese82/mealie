package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

// Directory checks the password of a person with another system.
type Directory interface {
	// Authenticate returns the person when the password is right, and
	// ErrInvalidCredentials when the person or the password is wrong.
	Authenticate(ctx context.Context, login, password string) (ExternalAccount, error)
}

// ErrDirectory means that the directory did not answer or refused the
// search account. The person can try again later.
var ErrDirectory = errors.New("auth: the LDAP server did not answer")

// LDAPConfig is the connection to an LDAP directory.
type LDAPConfig struct {
	// URL is ldap://host:389 or ldaps://host:636.
	URL string
	// StartTLS upgrades an ldap:// connection to TLS.
	StartTLS bool
	// Insecure skips the check of the certificate of the server.
	Insecure bool
	// CACertFile is a PEM file with the certificates that sign the
	// certificate of the server, for a private CA.
	CACertFile string
	BaseDN     string
	// BindDN and BindPassword are the account that searches for people.
	// Empty means an anonymous search.
	BindDN, BindPassword string
	// UserFilter limits who can sign in, for example
	// (memberOf=cn=mealie,ou=groups,dc=example,dc=org). Empty lets every
	// person under BaseDN sign in.
	UserFilter string
	// AdminFilter finds the admins among the people. Empty leaves the
	// admin permission to the admin pages.
	AdminFilter                               string
	IDAttribute, MailAttribute, NameAttribute string
	Timeout                                   time.Duration
}

type ldapDirectory struct {
	cfg LDAPConfig
	tls *tls.Config
}

// NewLDAP returns a Directory for the LDAP server. It reads the CA file now.
func NewLDAP(cfg LDAPConfig) (Directory, error) {
	host := ""
	if i := strings.Index(cfg.URL, "://"); i >= 0 {
		host = cfg.URL[i+3:]
		host, _, _ = strings.Cut(host, "/")
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
	}
	tc := &tls.Config{ServerName: host, InsecureSkipVerify: cfg.Insecure, MinVersion: tls.VersionTLS12} //nolint:gosec // only when LDAP_TLS_INSECURE is set
	if cfg.CACertFile != "" {
		pem, err := os.ReadFile(cfg.CACertFile)
		if err != nil {
			return nil, fmt.Errorf("auth: LDAP_TLS_CACERTFILE: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("auth: LDAP_TLS_CACERTFILE has no certificates")
		}
		tc.RootCAs = pool
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.IDAttribute == "" {
		cfg.IDAttribute = "uid"
	}
	if cfg.MailAttribute == "" {
		cfg.MailAttribute = "mail"
	}
	if cfg.NameAttribute == "" {
		cfg.NameAttribute = "name"
	}
	return &ldapDirectory{cfg: cfg, tls: tc}, nil
}

func (d *ldapDirectory) connect() (*ldap.Conn, error) {
	conn, err := ldap.DialURL(d.cfg.URL, ldap.DialWithTLSConfig(d.tls), ldap.DialWithDialer(&net.Dialer{Timeout: d.cfg.Timeout}))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDirectory, err)
	}
	conn.SetTimeout(d.cfg.Timeout)
	if d.cfg.StartTLS {
		if err := conn.StartTLS(d.tls); err != nil {
			conn.Close()
			return nil, fmt.Errorf("%w: StartTLS: %v", ErrDirectory, err)
		}
	}
	return conn, nil
}

func (d *ldapDirectory) bindSearch(conn *ldap.Conn) error {
	if d.cfg.BindDN == "" {
		return nil
	}
	if err := conn.Bind(d.cfg.BindDN, d.cfg.BindPassword); err != nil {
		return fmt.Errorf("%w: the search account (LDAP_QUERY_BIND) cannot sign in: %v", ErrDirectory, err)
	}
	return nil
}

// filter wraps a filter of the settings in parentheses when it has none.
func filter(f string) string {
	f = strings.TrimSpace(f)
	if f == "" || strings.HasPrefix(f, "(") {
		return f
	}
	return "(" + f + ")"
}

func (d *ldapDirectory) Authenticate(ctx context.Context, login, password string) (ExternalAccount, error) {
	login = strings.TrimSpace(login)
	// An empty password is an anonymous bind, which most servers accept.
	if login == "" || password == "" {
		return ExternalAccount{}, ErrInvalidCredentials
	}
	conn, err := d.connect()
	if err != nil {
		return ExternalAccount{}, err
	}
	defer conn.Close()
	if err := d.bindSearch(conn); err != nil {
		return ExternalAccount{}, err
	}
	c := d.cfg
	who := ldap.EscapeFilter(login)
	q := fmt.Sprintf("(&(|(%s=%s)(%s=%s))%s)", c.IDAttribute, who, c.MailAttribute, who, filter(c.UserFilter))
	res, err := conn.Search(ldap.NewSearchRequest(c.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, int(c.Timeout.Seconds()), false,
		q, []string{c.IDAttribute, c.MailAttribute, c.NameAttribute}, nil))
	if err != nil && !ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded) {
		return ExternalAccount{}, fmt.Errorf("%w: search: %v", ErrDirectory, err)
	}
	if res == nil || len(res.Entries) != 1 {
		// Nobody, or two people with this name: neither can sign in.
		return ExternalAccount{}, ErrInvalidCredentials
	}
	entry := res.Entries[0]
	if err := conn.Bind(entry.DN, password); err != nil {
		if ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials) {
			return ExternalAccount{}, ErrInvalidCredentials
		}
		return ExternalAccount{}, fmt.Errorf("%w: bind: %v", ErrDirectory, err)
	}
	a := ExternalAccount{
		Method: MethodLDAP, Login: entry.GetAttributeValue(c.IDAttribute),
		Username: entry.GetAttributeValue(c.IDAttribute), Email: entry.GetAttributeValue(c.MailAttribute),
		FullName: entry.GetAttributeValue(c.NameAttribute),
	}
	if a.Login == "" {
		a.Login = login
	}
	if c.AdminFilter != "" {
		if err := d.bindSearch(conn); err != nil {
			return ExternalAccount{}, err
		}
		res, err := conn.Search(ldap.NewSearchRequest(entry.DN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, int(c.Timeout.Seconds()), false,
			filter(c.AdminFilter), []string{"1.1"}, nil))
		if err != nil && !ldap.IsErrorWithCode(err, ldap.LDAPResultNoSuchObject) {
			return ExternalAccount{}, fmt.Errorf("%w: admin search: %v", ErrDirectory, err)
		}
		admin := res != nil && len(res.Entries) == 1
		a.Admin = &admin
	}
	_ = ctx
	return a, nil
}
