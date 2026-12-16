package auth

import (
	"context"
	"crypto/subtle"
	"strings"
)

// ProxyConfig is the sign-in by a reverse proxy, such as Authelia or
// Authentik in front of the server, that names the person in a header.
type ProxyConfig struct {
	// Header names the person: a username or an email.
	Header string
	// Secret must come in SecretHeader with every request, so that a
	// request that does not pass the proxy cannot name a person.
	Secret, SecretHeader string
	// Signup makes accounts for people who have none.
	Signup bool
}

// Trusted reports whether the secret header of a request is the secret.
func (c *ProxyConfig) Trusted(secret string) bool {
	return c.Secret != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(c.Secret)) == 1
}

// ProxyPrincipal returns the person whom the proxy names. It has no session.
func (s *Service) ProxyPrincipal(ctx context.Context, cfg *ProxyConfig, name string) (Principal, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 254 {
		return Principal{}, ErrUnauthenticated
	}
	a := ExternalAccount{Method: MethodProxy, Login: name, Username: name}
	if local, _, ok := strings.Cut(name, "@"); ok {
		a.Username, a.Email = local, name
	} else {
		a.Email = usernameFrom(name, "") + "@proxy.invalid"
	}
	u, err := s.ExternalUser(ctx, a, cfg.Signup)
	if err != nil {
		return Principal{}, err
	}
	return Principal{User: u}, nil
}
