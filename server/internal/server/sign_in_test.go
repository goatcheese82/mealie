package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/goatcheese82/mealie/server/internal/api"
	"github.com/goatcheese82/mealie/server/internal/auth"
)

// fakeIdP is an OpenID Connect provider for the tests. It signs in the
// person of claims at once, without a page.
type fakeIdP struct {
	t      *testing.T
	srv    *httptest.Server
	signer jose.Signer
	key    *rsa.PrivateKey

	mu     sync.Mutex
	claims map[string]any
	codes  map[string]pendingCode
}

type pendingCode struct{ nonce, challenge, redirect string }

const testClientID = "mealie-test"

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "k1"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeIdP{t: t, signer: signer, key: key, codes: map[string]pendingCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		base := p.srv.URL
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer": base, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token",
			"jwks_uri": base + "/jwks", "userinfo_endpoint": base + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"}, "response_types_supported": []string{"code"},
			"subject_types_supported": []string{"public"},
		})
	})
	mux.HandleFunc("/jwks", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &p.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != testClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" ||
			!strings.Contains(q.Get("scope"), "openid") {
			http.Error(w, "bad request: "+r.URL.RawQuery, http.StatusBadRequest)
			return
		}
		code := auth.NewToken()
		p.mu.Lock()
		p.codes[code] = pendingCode{nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirect: q.Get("redirect_uri")}
		p.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		p.mu.Lock()
		pc, ok := p.codes[r.PostForm.Get("code")]
		delete(p.codes, r.PostForm.Get("code"))
		claims := map[string]any{}
		for k, v := range p.claims {
			claims[k] = v
		}
		p.mu.Unlock()
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(sum[:]) != pc.challenge || r.PostForm.Get("redirect_uri") != pc.redirect {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		now := time.Now()
		claims["iss"], claims["aud"], claims["iat"], claims["exp"], claims["nonce"] = p.srv.URL, testClientID, now.Unix(), now.Add(time.Hour).Unix(), pc.nonce
		raw, _ := json.Marshal(claims)
		sig, err := p.signer.Sign(raw)
		if err != nil {
			t.Error(err)
			return
		}
		idt, _ := sig.CompactSerialize()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 3600, "id_token": idt})
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakeIdP) next(claims map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.claims = claims
}

// oidcSignIn runs a sign-in in a new browser and returns the page that the
// server sends it to, with the browser.
func oidcSignIn(t *testing.T, e *env, redirect string) (string, *client) {
	t.Helper()
	c := newClient(t, e.url)
	c.http.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		// Stop at the pages of the app, which the test server does not have.
		if strings.HasPrefix(req.URL.String(), e.url) && !strings.HasPrefix(req.URL.Path, "/api/") {
			return http.ErrUseLastResponse
		}
		return nil
	}
	res, err := c.http.Get(e.url + "/api/v1/auth/oidc/start?redirect=" + url.QueryEscape(redirect))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("sign-in: status %d", res.StatusCode)
	}
	return res.Header.Get("Location"), c
}

func TestOIDC(t *testing.T) {
	idp := newFakeIdP(t)
	e := newEnvConfig(t, envConfig{signIn: func(base string, svc *auth.Service, deps *api.Deps) {
		o, err := svc.NewOIDC(auth.OIDCConfig{
			Issuer: idp.srv.URL + "/.well-known/openid-configuration", ClientID: testClientID, ClientSecret: "secret",
			RedirectURL: base + "/api/v1/auth/oidc/callback", Signup: true, RequireVerifiedEmail: true,
			UserGroup: "mealie", AdminGroup: "mealie-admins", GroupsClaim: "groups",
		})
		if err != nil {
			t.Fatal(err)
		}
		deps.OIDC, deps.SignIn = o, api.SignInInfo{OIDCName: "Authentik"}
	}})
	ben, benMe := e.setup(t, "ben")
	type meOut struct {
		Username, Email, FullName, AuthMethod string
		Household                             struct{ Name string }
		Permissions                           struct{ Admin bool }
	}
	person := func(email string, groups ...string) map[string]any {
		local, _, _ := strings.Cut(email, "@")
		return map[string]any{"sub": "sub-" + local, "email": email, "email_verified": true, "name": strings.ToUpper(local[:1]) + local[1:],
			"preferred_username": local, "groups": groups}
	}

	t.Run("status", func(t *testing.T) {
		var st struct {
			OIDC struct {
				Enabled      bool
				ProviderName string
			}
			LDAP, Proxy bool
		}
		newClient(t, e.url).want(200, "GET", "/api/v1/auth/status", nil, &st)
		if !st.OIDC.Enabled || st.OIDC.ProviderName != "Authentik" || st.LDAP || st.Proxy {
			t.Errorf("status: %+v", st)
		}
	})

	t.Run("a new person", func(t *testing.T) {
		idp.next(person("ann@example.com", "mealie"))
		to, ann := oidcSignIn(t, e, "/recipes?tag=soup")
		if to != "/recipes?tag=soup" {
			t.Fatalf("went to %q", to)
		}
		var me meOut
		ann.want(200, "GET", "/api/v1/me", nil, &me)
		if me.Username != "ann" || me.Email != "ann@example.com" || me.FullName != "Ann" || me.AuthMethod != "oidc" ||
			me.Household.Name != "Smiths" || me.Permissions.Admin {
			t.Errorf("ann: %+v", me)
		}
		// The admin group of the provider makes Ann an admin, and takes it away.
		idp.next(person("ann@example.com", "mealie-admins"))
		_, ann = oidcSignIn(t, e, "/")
		ann.want(200, "GET", "/api/v1/me", nil, &me)
		if !me.Permissions.Admin {
			t.Errorf("ann is no admin: %+v", me)
		}
		idp.next(person("ann@example.com", "mealie"))
		_, ann = oidcSignIn(t, e, "/")
		ann.want(200, "GET", "/api/v1/me", nil, &me)
		if me.Permissions.Admin {
			t.Errorf("ann is still an admin: %+v", me)
		}
	})

	t.Run("an account with a password", func(t *testing.T) {
		idp.next(person("ben@example.com", "mealie-admins"))
		_, c := oidcSignIn(t, e, "/")
		var me meOut
		c.want(200, "GET", "/api/v1/me", nil, &me)
		if me.Username != "ben" || me.AuthMethod != "password" || !me.Permissions.Admin {
			t.Errorf("ben: %+v %s", me, benMe.ID)
		}
		ben.want(200, "GET", "/api/v1/me", nil, nil)
	})

	t.Run("refused", func(t *testing.T) {
		for name, claims := range map[string]map[string]any{
			"oidc_denied": person("carl@example.com", "other"),
			"oidc_claims": func() map[string]any {
				p := person("dave@example.com", "mealie")
				p["email_verified"] = false
				return p
			}(),
		} {
			idp.next(claims)
			to, c := oidcSignIn(t, e, "/")
			if to != "/login?error="+name {
				t.Errorf("%s: went to %q", name, to)
			}
			c.want(401, "GET", "/api/v1/me", nil, nil)
		}
		// An unverified email does not take over Ben's account either.
		p := person("ben@example.com", "mealie-admins")
		p["email_verified"] = "false"
		idp.next(p)
		if to, _ := oidcSignIn(t, e, "/"); to != "/login?error=oidc_claims" {
			t.Errorf("unverified ben: %q", to)
		}
	})

	t.Run("a redirect elsewhere", func(t *testing.T) {
		idp.next(person("ann@example.com", "mealie"))
		for _, bad := range []string{"//evil.example/x", "https://evil.example/", "/\\evil.example"} {
			if to, _ := oidcSignIn(t, e, bad); to != "/" {
				t.Errorf("%q went to %q", bad, to)
			}
			idp.next(person("ann@example.com", "mealie"))
		}
	})

	t.Run("a callback that did not start here", func(t *testing.T) {
		c := newClient(t, e.url)
		c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
		for path, want := range map[string]string{
			"/api/v1/auth/oidc/callback?state=abc&code=def":         "/login?error=oidc_state",
			"/api/v1/auth/oidc/callback?error=access_denied&state=": "/login?error=oidc_failed",
		} {
			res, err := c.http.Get(e.url + path)
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			if res.StatusCode != 302 || res.Header.Get("Location") != want {
				t.Errorf("%s: %d %q", path, res.StatusCode, res.Header.Get("Location"))
			}
		}
	})
}

// proxyGet sends a request with the headers of a proxy.
func proxyGet(t *testing.T, e *env, path string, header map[string]string, out any) int {
	t.Helper()
	req, _ := http.NewRequest("GET", e.url+path, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode == 200 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode
}

func TestProxySignIn(t *testing.T) {
	const secret = "a-secret-of-the-proxy"
	e := newEnvConfig(t, envConfig{signIn: func(_ string, _ *auth.Service, deps *api.Deps) {
		deps.Proxy = &auth.ProxyConfig{Header: "X-Forwarded-User", Secret: secret, SecretHeader: "X-Proxy-Secret", Signup: true}
	}})
	ben, _ := e.setup(t, "ben")
	type meOut struct{ Username, Email, AuthMethod string }

	var me meOut
	if got := proxyGet(t, e, "/api/v1/me", map[string]string{"X-Forwarded-User": "zoe", "X-Proxy-Secret": secret}, &me); got != 200 ||
		me.Username != "zoe" || me.Email != "zoe@proxy.invalid" || me.AuthMethod != "proxy" {
		t.Errorf("zoe: %d %+v", got, me)
	}
	if got := proxyGet(t, e, "/api/v1/me", map[string]string{"X-Forwarded-User": "yan@example.com", "X-Proxy-Secret": secret}, &me); got != 200 ||
		me.Username != "yan" || me.Email != "yan@example.com" {
		t.Errorf("yan: %d %+v", got, me)
	}
	if got := proxyGet(t, e, "/api/v1/me", map[string]string{"X-Forwarded-User": "ben", "X-Proxy-Secret": secret}, &me); got != 200 || me.Username != "ben" || me.AuthMethod != "password" {
		t.Errorf("ben: %d %+v", got, me)
	}
	// Without the secret, the header names nobody.
	for name, h := range map[string]map[string]string{
		"no secret":    {"X-Forwarded-User": "ben"},
		"wrong secret": {"X-Forwarded-User": "ben", "X-Proxy-Secret": "a-secret-of-the-proxx"},
	} {
		if got := proxyGet(t, e, "/api/v1/me", h, nil); got != 401 {
			t.Errorf("%s: %d", name, got)
		}
	}
	// A session cookie still works beside the proxy.
	ben.want(200, "GET", "/api/v1/me", nil, nil)
	var st struct{ Proxy bool }
	ben.want(200, "GET", "/api/v1/auth/status", nil, &st)
	if !st.Proxy {
		t.Error("status: no proxy")
	}
	// Two first requests of one person at once make one account.
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if got := proxyGet(t, e, "/api/v1/me", map[string]string{"X-Forwarded-User": "xia", "X-Proxy-Secret": secret}, nil); got != 200 {
				t.Errorf("xia: %d", got)
			}
		})
	}
	wg.Wait()
}
