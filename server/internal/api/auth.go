package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/integrations"
)

// SessionCookie is the name of the browser session cookie.
const SessionCookie = "mealie_session"

type principalKey struct{}

// authenticate resolves the session cookie or bearer token, if any, and puts
// the principal in the request context. Operations decide whether they need one.
func (h *handlers) authenticate(ctx huma.Context, next func(huma.Context)) {
	if h.Auth == nil {
		next(ctx)
		return
	}
	var (
		p   auth.Principal
		err error
		ok  bool
	)
	if bearer, found := strings.CutPrefix(ctx.Header("Authorization"), "Bearer "); found {
		p, err = h.Auth.AuthenticateAPIToken(ctx.Context(), strings.TrimSpace(bearer))
		ok = err == nil
	} else if name := h.proxyUser(ctx); name != "" {
		p, err = h.Auth.ProxyPrincipal(ctx.Context(), h.Proxy, name)
		ok = err == nil
		if errors.Is(err, auth.ErrNoAccount) || errors.Is(err, auth.ErrBadAccount) || errors.Is(err, auth.ErrNoHousehold) {
			h.Log.WarnContext(ctx.Context(), "the proxy named a person who cannot sign in", "error", err)
			err = auth.ErrUnauthenticated
		}
	} else if c, cerr := huma.ReadCookie(ctx, SessionCookie); cerr == nil && c.Value != "" {
		p, err = h.Auth.AuthenticateSession(ctx.Context(), c.Value)
		ok = err == nil
	}
	if err != nil && !errors.Is(err, auth.ErrUnauthenticated) {
		h.Log.ErrorContext(ctx.Context(), "authenticate", "error", err)
		_ = huma.WriteErr(h.api, ctx, http.StatusInternalServerError, "Something went wrong.")
		return
	}
	if ok {
		ctx = huma.WithValue(ctx, principalKey{}, p)
	}
	next(ctx)
}

// proxyUser returns the person that a trusted reverse proxy names, or "".
func (h *handlers) proxyUser(ctx huma.Context) string {
	if h.Proxy == nil {
		return ""
	}
	name := ctx.Header(h.Proxy.Header)
	if name == "" {
		return ""
	}
	if !h.Proxy.Trusted(ctx.Header(h.Proxy.SecretHeader)) {
		h.Log.WarnContext(ctx.Context(), "a request names a person in the proxy header without the secret of the proxy", "header", h.Proxy.Header)
		return ""
	}
	return name
}

// principal returns the signed-in user or a 401 error.
func principal(ctx context.Context) (auth.Principal, error) {
	p, ok := ctx.Value(principalKey{}).(auth.Principal)
	if !ok {
		return auth.Principal{}, huma.Error401Unauthorized("Sign in to continue.")
	}
	return p, nil
}

var signedIn = []map[string][]string{{"session": {}}, {"token": {}}}

func (h *handlers) sessionCookie(token string, maxAge time.Duration) http.Cookie {
	return http.Cookie{
		Name:     SessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   h.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	}
}

// Request and response bodies.

type credentials struct {
	Login    string `json:"login" minLength:"1" maxLength:"254" doc:"Email or username"`
	Password string `json:"password" minLength:"1" maxLength:"256"`
}

// NewAccountIn is the account part of setup and register requests.
type NewAccountIn struct {
	Email    string `json:"email" format:"email" maxLength:"254"`
	Username string `json:"username" pattern:"^[A-Za-z0-9._-]{2,64}$" doc:"2 to 64 letters, digits, dots, hyphens or underscores"`
	FullName string `json:"fullName,omitempty" maxLength:"128"`
	Password string `json:"password" minLength:"8" maxLength:"72"`
}

func (a NewAccountIn) toAuth() auth.NewAccount {
	return auth.NewAccount{Email: strings.TrimSpace(a.Email), Username: a.Username, FullName: strings.TrimSpace(a.FullName), Password: a.Password}
}

type sessionOutput struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      UserOut
}

type setupStatusOutput struct {
	Body struct {
		SetupNeeded  bool          `json:"setupNeeded" doc:"True until the first admin exists"`
		AllowSignup  bool          `json:"allowSignup" doc:"True when people can sign up without an invite"`
		EmailEnabled bool          `json:"emailEnabled" doc:"True when the server can send email"`
		OIDC         OIDCStatusOut `json:"oidc" doc:"The sign-in with an OpenID Connect provider"`
		LDAP         bool          `json:"ldap" doc:"True when an LDAP directory checks passwords. People sign in with the name and password of the directory."`
		Proxy        bool          `json:"proxy" doc:"True when a reverse proxy signs people in. Signing out of the app does not sign out of the proxy."`
	}
}

func (h *handlers) registerAuth(a huma.API) {
	tags := []string{"Auth"}

	huma.Register(a, huma.Operation{
		OperationID: "get-setup-status", Method: http.MethodGet, Path: "/api/v1/auth/status",
		Summary: "Instance sign-in status", Tags: tags,
	}, func(ctx context.Context, _ *struct{}) (*setupStatusOutput, error) {
		needed, err := h.Auth.SetupNeeded(ctx)
		if err != nil {
			return nil, h.fail(ctx, "setup status", err)
		}
		out := &setupStatusOutput{}
		out.Body.SetupNeeded = needed
		out.Body.AllowSignup = h.Auth.AllowSignup()
		out.Body.EmailEnabled = h.EmailEnabled
		out.Body.OIDC = OIDCStatusOut{Enabled: h.OIDC != nil, ProviderName: h.SignIn.OIDCName, AutoRedirect: h.OIDC != nil && h.SignIn.OIDCAutoRedirect}
		out.Body.LDAP = h.SignIn.LDAP
		out.Body.Proxy = h.Proxy != nil
		return out, nil
	})

	type setupInput struct {
		UserAgent string `header:"User-Agent"`
		Body      struct {
			GroupName     string       `json:"groupName" minLength:"1" maxLength:"64"`
			HouseholdName string       `json:"householdName" minLength:"1" maxLength:"64"`
			Admin         NewAccountIn `json:"admin"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "setup", Method: http.MethodPost, Path: "/api/v1/auth/setup",
		Summary: "Create the first admin", Description: "Creates the first group, household and admin user, and signs the admin in. Fails once any user exists.",
		Tags: tags, DefaultStatus: http.StatusCreated, Errors: []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *setupInput) (*sessionOutput, error) {
		u, err := h.Auth.Setup(ctx, in.Body.GroupName, in.Body.HouseholdName, in.Body.Admin.toAuth())
		if err != nil {
			return nil, h.fail(ctx, "setup", err)
		}
		return h.startSession(ctx, u.ID, in.UserAgent)
	})

	type loginInput struct {
		UserAgent string `header:"User-Agent"`
		Body      credentials
	}
	huma.Register(a, huma.Operation{
		OperationID: "login", Method: http.MethodPost, Path: "/api/v1/auth/login",
		Summary: "Sign in", Description: "Checks the credentials and sets the session cookie. Too many failed attempts lock the account.",
		Tags: tags, Errors: []int{http.StatusUnauthorized, http.StatusLocked},
	}, func(ctx context.Context, in *loginInput) (*sessionOutput, error) {
		token, u, err := h.Auth.Login(ctx, in.Body.Login, in.Body.Password, in.UserAgent)
		if err != nil {
			return nil, h.fail(ctx, "login", err)
		}
		out, err := h.userOut(ctx, u)
		if err != nil {
			return nil, h.fail(ctx, "login", err)
		}
		return &sessionOutput{SetCookie: h.sessionCookie(token, h.Auth.SessionTTL()), Body: out}, nil
	})

	type logoutInput struct {
		Session string `cookie:"mealie_session"`
	}
	type logoutOutput struct {
		SetCookie http.Cookie `header:"Set-Cookie"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "logout", Method: http.MethodPost, Path: "/api/v1/auth/logout",
		Summary: "Sign out", Tags: tags, DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *logoutInput) (*logoutOutput, error) {
		if in.Session != "" {
			if err := h.Auth.Logout(ctx, in.Session); err != nil {
				return nil, h.fail(ctx, "logout", err)
			}
		}
		c := h.sessionCookie("", 0)
		c.MaxAge = -1
		return &logoutOutput{SetCookie: c}, nil
	})

	type registerInput struct {
		UserAgent string `header:"User-Agent"`
		Body      struct {
			NewAccountIn
			Invite string `json:"invite,omitempty" maxLength:"128" doc:"Invite token from the invite link. Leave out when open signup is on."`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "register", Method: http.MethodPost, Path: "/api/v1/auth/register",
		Summary: "Create an account", Description: "Creates a user in the invite's household, or in a new group when open signup is on, and signs them in.",
		Tags: tags, DefaultStatus: http.StatusCreated, Errors: []int{http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *registerInput) (*sessionOutput, error) {
		u, err := h.Auth.Register(ctx, in.Body.Invite, in.Body.toAuth())
		if err != nil {
			return nil, h.fail(ctx, "register", err)
		}
		if h.Integrations != nil {
			name := u.FullName
			if name == "" {
				name = u.Username
			}
			h.Integrations.Emit(ctx, integrations.Event{
				Type: integrations.UserSignup, GroupID: u.GroupID, HouseholdID: u.HouseholdID, Name: name,
			})
		}
		return h.startSession(ctx, u.ID, in.UserAgent)
	})

	type forgotInput struct {
		Body struct {
			Email string `json:"email" format:"email" maxLength:"254"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "forgot-password", Method: http.MethodPost, Path: "/api/v1/auth/forgot-password",
		Summary: "Email a password reset link", Description: "Always returns 202, so the response does not reveal which emails have accounts.",
		Tags: tags, DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *forgotInput) (*struct{}, error) {
		if err := h.Auth.ForgotPassword(ctx, in.Body.Email); err != nil {
			h.Log.ErrorContext(ctx, "forgot password", "error", err)
		}
		return nil, nil
	})

	type resetInput struct {
		Body struct {
			Token    string `json:"token" minLength:"1" maxLength:"128"`
			Password string `json:"password" minLength:"8" maxLength:"72"`
		}
	}
	huma.Register(a, huma.Operation{
		OperationID: "reset-password", Method: http.MethodPost, Path: "/api/v1/auth/reset-password",
		Summary: "Set a new password from a reset link", Description: "Sets the password and signs the user out everywhere.",
		Tags: tags, DefaultStatus: http.StatusNoContent, Errors: []int{http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *resetInput) (*struct{}, error) {
		if err := h.Auth.ResetPassword(ctx, in.Body.Token, in.Body.Password); err != nil {
			return nil, h.fail(ctx, "reset password", err)
		}
		return nil, nil
	})
}

func (h *handlers) startSession(ctx context.Context, userID uuid.UUID, userAgent string) (*sessionOutput, error) {
	token, err := h.Auth.StartSession(ctx, userID, userAgent)
	if err != nil {
		return nil, h.fail(ctx, "start session", err)
	}
	u, err := h.Store.GetUser(ctx, userID)
	if err != nil {
		return nil, h.fail(ctx, "start session", err)
	}
	out, err := h.userOut(ctx, u)
	if err != nil {
		return nil, h.fail(ctx, "start session", err)
	}
	return &sessionOutput{SetCookie: h.sessionCookie(token, h.Auth.SessionTTL()), Body: out}, nil
}
