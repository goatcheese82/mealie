package auth

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// OIDCConfig is the connection to an OpenID Connect provider, such as
// Authentik, Authelia, Keycloak or Google.
type OIDCConfig struct {
	// Issuer is the address of the provider, with or without
	// /.well-known/openid-configuration.
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is the callback of this server that the provider knows.
	RedirectURL string
	// Signup makes accounts for people who have none.
	Signup bool
	// RequireVerifiedEmail refuses an email that the provider did not verify.
	RequireVerifiedEmail bool
	// UserGroup and AdminGroup are the groups of the provider who may sign
	// in and who are admins. Empty UserGroup lets everybody sign in. Empty
	// AdminGroup leaves the admin permission to the admin pages.
	UserGroup, AdminGroup string
	// UserClaim is matched with the email or username of an account.
	UserClaim, NameClaim, GroupsClaim string
	Scopes                            []string
	// CACertFile is a PEM file with the certificates of a private CA.
	CACertFile string
}

// The ways in which an OpenID Connect sign-in fails, for the sign-in page.
var (
	// ErrOIDCState means that the sign-in did not start here, ran out, or was used.
	ErrOIDCState = errors.New("auth: the sign-in is not known or ran out")
	// ErrOIDCProvider means that the provider did not answer as it should.
	ErrOIDCProvider = errors.New("auth: the provider did not answer")
	// ErrOIDCClaims means that the provider left out a claim that the server needs, or the email is not verified.
	ErrOIDCClaims = errors.New("auth: the provider did not send the claims that the server needs")
	// ErrOIDCDenied means that the person is not in a group that may sign in.
	ErrOIDCDenied = errors.New("auth: the person is not in the group that may sign in")
)

// signInTTL is how long a sign-in at the provider can take.
const signInTTL = 10 * time.Minute

// OIDC signs people in with an OpenID Connect provider.
type OIDC struct {
	cfg    OIDCConfig
	client *http.Client
	auth   *Service

	mu       sync.Mutex
	provider *oidc.Provider
}

// NewOIDC returns the sign-in with the provider. It reads the CA file now,
// and asks the provider for its configuration at the first sign-in, so the
// server starts when the provider is down.
func (s *Service) NewOIDC(cfg OIDCConfig) (*OIDC, error) {
	cfg.Issuer = strings.TrimSuffix(strings.TrimSuffix(cfg.Issuer, "/.well-known/openid-configuration"), "/")
	if cfg.UserClaim == "" {
		cfg.UserClaim = "email"
	}
	if cfg.NameClaim == "" {
		cfg.NameClaim = "name"
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{oidc.ScopeOpenID, "profile", "email"}
		if cfg.UserGroup != "" || cfg.AdminGroup != "" {
			cfg.Scopes = append(cfg.Scopes, "groups")
		}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.CACertFile != "" {
		pem, err := os.ReadFile(cfg.CACertFile)
		if err != nil {
			return nil, fmt.Errorf("auth: OIDC_TLS_CACERTFILE: %w", err)
		}
		pool, _ := x509.SystemCertPool()
		if pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("auth: OIDC_TLS_CACERTFILE has no certificates")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &OIDC{cfg: cfg, client: &http.Client{Transport: tr, Timeout: 15 * time.Second}, auth: s}, nil
}

func (o *OIDC) ctx(ctx context.Context) context.Context { return oidc.ClientContext(ctx, o.client) }

// connect asks the provider for its configuration once.
func (o *OIDC) connect(ctx context.Context) (*oidc.Provider, oauth2.Config, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.provider == nil {
		p, err := oidc.NewProvider(o.ctx(ctx), o.cfg.Issuer)
		if err != nil {
			return nil, oauth2.Config{}, fmt.Errorf("%w: %v", ErrOIDCProvider, err)
		}
		o.provider = p
	}
	return o.provider, oauth2.Config{
		ClientID: o.cfg.ClientID, ClientSecret: o.cfg.ClientSecret, RedirectURL: o.cfg.RedirectURL,
		Endpoint: o.provider.Endpoint(), Scopes: o.cfg.Scopes,
	}, nil
}

// Start begins a sign-in. It returns the address of the provider and the
// state for the cookie of the browser. redirect is the page after it.
func (o *OIDC) Start(ctx context.Context, redirect string) (url, state string, err error) {
	_, oc, err := o.connect(ctx)
	if err != nil {
		return "", "", err
	}
	state, nonce, verifier := NewToken(), NewToken(), oauth2.GenerateVerifier()
	q := o.auth.q
	if err := q.DeleteExpiredOIDCSignIns(ctx); err != nil {
		return "", "", err
	}
	if err := q.CreateOIDCSignIn(ctx, store.CreateOIDCSignInParams{
		StateHash: HashToken(state), Nonce: nonce, Verifier: verifier, RedirectTo: redirect, ExpiresAt: o.auth.now().Add(signInTTL),
	}); err != nil {
		return "", "", err
	}
	return oc.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), state, nil
}

// Finish checks the answer of the provider and returns the person and the
// page to go to. cookie is the state that the browser kept.
func (o *OIDC) Finish(ctx context.Context, cookie, state, code string) (ExternalAccount, string, error) {
	if state == "" || subtle.ConstantTimeCompare([]byte(cookie), []byte(state)) != 1 {
		return ExternalAccount{}, "", ErrOIDCState
	}
	row, err := o.auth.q.TakeOIDCSignIn(ctx, HashToken(state))
	if errors.Is(err, pgx.ErrNoRows) {
		return ExternalAccount{}, "", ErrOIDCState
	}
	if err != nil {
		return ExternalAccount{}, "", err
	}
	p, oc, err := o.connect(ctx)
	if err != nil {
		return ExternalAccount{}, row.RedirectTo, err
	}
	tok, err := oc.Exchange(o.ctx(ctx), code, oauth2.VerifierOption(row.Verifier))
	if err != nil {
		return ExternalAccount{}, row.RedirectTo, fmt.Errorf("%w: token: %v", ErrOIDCProvider, err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return ExternalAccount{}, row.RedirectTo, fmt.Errorf("%w: no id_token", ErrOIDCProvider)
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: o.cfg.ClientID}).Verify(o.ctx(ctx), raw)
	if err != nil {
		return ExternalAccount{}, row.RedirectTo, fmt.Errorf("%w: id_token: %v", ErrOIDCProvider, err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(row.Nonce)) != 1 {
		return ExternalAccount{}, row.RedirectTo, fmt.Errorf("%w: the nonce does not match", ErrOIDCProvider)
	}
	claims := map[string]any{}
	if err := idt.Claims(&claims); err != nil {
		return ExternalAccount{}, row.RedirectTo, fmt.Errorf("%w: claims: %v", ErrOIDCProvider, err)
	}
	// Some providers send the email or the groups only from the user info endpoint.
	if o.missing(claims) && p.UserInfoEndpoint() != "" {
		if info, err := p.UserInfo(o.ctx(ctx), oauth2.StaticTokenSource(tok)); err == nil && info.Subject == idt.Subject {
			extra := map[string]any{}
			if info.Claims(&extra) == nil {
				for k, v := range extra {
					if _, ok := claims[k]; !ok {
						claims[k] = v
					}
				}
			}
		}
	}
	a, err := o.account(claims)
	return a, row.RedirectTo, err
}

func (o *OIDC) needsGroups() bool { return o.cfg.UserGroup != "" || o.cfg.AdminGroup != "" }

func (o *OIDC) missing(claims map[string]any) bool {
	need := []string{"email", o.cfg.UserClaim}
	if o.needsGroups() && o.cfg.GroupsClaim != "" {
		need = append(need, o.cfg.GroupsClaim)
	}
	for _, k := range need {
		if text(claims[k]) == "" && claims[k] == nil {
			return true
		}
	}
	return false
}

func text(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func truthy(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return strings.EqualFold(b, "true")
	}
	return false
}

func claimList(v any) []string {
	switch g := v.(type) {
	case string:
		return []string{g}
	case []any:
		out := []string{}
		for _, x := range g {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return []string{}
}

// account reads the person from the claims.
func (o *OIDC) account(claims map[string]any) (ExternalAccount, error) {
	login, email := text(claims[o.cfg.UserClaim]), text(claims["email"])
	if login == "" || email == "" {
		return ExternalAccount{}, ErrOIDCClaims
	}
	if o.cfg.RequireVerifiedEmail && !truthy(claims["email_verified"]) {
		return ExternalAccount{}, ErrOIDCClaims
	}
	a := ExternalAccount{Method: MethodOIDC, Login: login, Email: email, FullName: text(claims[o.cfg.NameClaim])}
	for _, k := range []string{"preferred_username", "username", o.cfg.UserClaim} {
		if a.Username = text(claims[k]); a.Username != "" {
			break
		}
	}
	if o.needsGroups() {
		groups := claimList(claims[o.cfg.GroupsClaim])
		admin := o.cfg.AdminGroup != "" && slices.Contains(groups, o.cfg.AdminGroup)
		if o.cfg.UserGroup != "" && !admin && !slices.Contains(groups, o.cfg.UserGroup) {
			return ExternalAccount{}, ErrOIDCDenied
		}
		if o.cfg.AdminGroup != "" {
			a.Admin = &admin
		}
	}
	return a, nil
}

// Signup reports whether a sign-in makes accounts.
func (o *OIDC) Signup() bool { return o.cfg.Signup }
