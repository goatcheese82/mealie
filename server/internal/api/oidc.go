package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/auth"
)

// SignInInfo says which sign-in methods the sign-in page offers.
type SignInInfo struct {
	// OIDCName is the name of the OpenID Connect provider on the button.
	OIDCName string
	// OIDCAutoRedirect sends the sign-in page to the provider at once.
	OIDCAutoRedirect bool
	// LDAP is true when an LDAP directory checks passwords.
	LDAP bool
	// Proxy is true when a reverse proxy signs people in.
	Proxy bool
}

// OIDCStatusOut is the OpenID Connect sign-in, for the sign-in page.
type OIDCStatusOut struct {
	Enabled      bool   `json:"enabled"`
	ProviderName string `json:"providerName" doc:"The name of the provider for the button"`
	AutoRedirect bool   `json:"autoRedirect" doc:"True when the sign-in page goes to the provider at once"`
}

// oidcCookie keeps the state of a sign-in at the provider.
const oidcCookie = "mealie_oidc"

const oidcPath = "/api/v1/auth/oidc"

// safeRedirect returns a path of this server, or "/".
func safeRedirect(to string) string {
	if !strings.HasPrefix(to, "/") || strings.HasPrefix(to, "//") || strings.HasPrefix(to, "/\\") || strings.ContainsAny(to, "\r\n") {
		return "/"
	}
	if u, err := url.Parse(to); err != nil || u.Host != "" || u.Scheme != "" {
		return "/"
	}
	return to
}

// oidcProblem is the code that the sign-in page shows for a failed sign-in.
func oidcProblem(err error) string {
	switch {
	case errors.Is(err, auth.ErrOIDCState):
		return "oidc_state"
	case errors.Is(err, auth.ErrOIDCClaims), errors.Is(err, auth.ErrBadAccount):
		return "oidc_claims"
	case errors.Is(err, auth.ErrOIDCDenied):
		return "oidc_denied"
	case errors.Is(err, auth.ErrNoAccount):
		return "oidc_no_account"
	case errors.Is(err, auth.ErrNoHousehold):
		return "oidc_no_household"
	}
	return "oidc_failed"
}

func (h *handlers) oidcCookie(value string, maxAge int) http.Cookie {
	return http.Cookie{
		Name: oidcCookie, Value: value, Path: oidcPath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}

func (h *handlers) registerOIDC(a huma.API) {
	tags := []string{"Auth"}

	type startInput struct {
		Redirect string `query:"redirect" maxLength:"2048" doc:"The page of the app after the sign-in, a path such as /recipes"`
	}
	type redirectOutput struct {
		Status    int
		Location  string        `header:"Location"`
		SetCookie []http.Cookie `header:"Set-Cookie"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "oidc-start", Method: http.MethodGet, Path: oidcPath + "/start",
		Summary: "Sign in with OpenID Connect", Description: "Sends the browser to the provider. After the sign-in there, the provider sends it to the callback. 404 when OpenID Connect is off.",
		Tags: tags, DefaultStatus: http.StatusFound, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, in *startInput) (*redirectOutput, error) {
		if h.OIDC == nil {
			return nil, huma.Error404NotFound("OpenID Connect sign-in is off.")
		}
		to, state, err := h.OIDC.Start(ctx, safeRedirect(in.Redirect))
		if err != nil {
			h.Log.WarnContext(ctx, "OpenID Connect sign-in did not start", "error", err)
			return &redirectOutput{Status: http.StatusFound, Location: "/login?error=oidc_failed"}, nil
		}
		return &redirectOutput{
			Status: http.StatusFound, Location: to,
			SetCookie: []http.Cookie{h.oidcCookie(state, 600)},
		}, nil
	})

	type callbackInput struct {
		UserAgent string `header:"User-Agent"`
		State     string `query:"state" maxLength:"256"`
		Code      string `query:"code" maxLength:"4096"`
		Error     string `query:"error" maxLength:"256" doc:"The error of the provider, for example access_denied"`
		Cookie    string `cookie:"mealie_oidc"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "oidc-callback", Method: http.MethodGet, Path: oidcPath + "/callback",
		Summary:     "The answer of the OpenID Connect provider",
		Description: "The provider sends the browser here. The server checks the answer, finds or makes the account, sets the session cookie and sends the browser to the page of the sign-in. When it fails, the browser goes to /login?error= with oidc_state, oidc_failed, oidc_claims, oidc_denied, oidc_no_account or oidc_no_household.",
		Tags:        tags, DefaultStatus: http.StatusFound, Errors: []int{http.StatusNotFound},
	}, func(ctx context.Context, in *callbackInput) (*redirectOutput, error) {
		if h.OIDC == nil {
			return nil, huma.Error404NotFound("OpenID Connect sign-in is off.")
		}
		clear := h.oidcCookie("", -1)
		fail := func(err error) (*redirectOutput, error) {
			code := oidcProblem(err)
			if code == "oidc_failed" || code == "oidc_no_household" {
				h.Log.ErrorContext(ctx, "OpenID Connect sign-in failed", "error", err)
			} else {
				h.Log.InfoContext(ctx, "OpenID Connect sign-in refused", "reason", code, "error", err)
			}
			return &redirectOutput{Status: http.StatusFound, Location: "/login?error=" + code, SetCookie: []http.Cookie{clear}}, nil
		}
		if in.Error != "" {
			return fail(errors.New("the provider answered " + in.Error))
		}
		account, redirect, err := h.OIDC.Finish(ctx, in.Cookie, in.State, in.Code)
		if err != nil {
			return fail(err)
		}
		token, _, err := h.Auth.SignInExternal(ctx, account, h.OIDC.Signup(), in.UserAgent)
		if err != nil {
			return fail(err)
		}
		return &redirectOutput{
			Status: http.StatusFound, Location: safeRedirect(redirect),
			SetCookie: []http.Cookie{clear, h.sessionCookie(token, h.Auth.SessionTTL())},
		}, nil
	})
}
