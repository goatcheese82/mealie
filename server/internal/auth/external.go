package auth

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// The sign-in methods of an account.
const (
	MethodPassword = "password"
	MethodLDAP     = "ldap"
	MethodOIDC     = "oidc"
	MethodProxy    = "proxy"
)

var (
	// ErrNoAccount means that another system signed a person in, the
	// person has no account, and that system may not make accounts.
	ErrNoAccount = errors.New("auth: no account, and new accounts are off")
	// ErrNoHousehold means that new accounts have no household to join:
	// DEFAULT_GROUP or DEFAULT_HOUSEHOLD names none.
	ErrNoHousehold = errors.New("auth: no household for new accounts")
	// ErrBadAccount means that the other system gave no usable email.
	ErrBadAccount = errors.New("auth: the account of the other system has no valid email")
)

// ExternalAccount is a person as another sign-in system names them.
type ExternalAccount struct {
	// Method is ldap, oidc or proxy.
	Method string
	// Login is matched with the username or the email of an account.
	Login string
	// Username is the wish for the username of a new account.
	Username string
	// Email is matched too, and is the email of a new account.
	Email    string
	FullName string
	// Admin is nil when the other system does not decide who is an admin.
	Admin *bool
}

// findExternal finds the account by the login, then by the email.
func findExternal(ctx context.Context, q *store.Queries, a ExternalAccount) (store.User, error) {
	u, err := q.GetUserByLogin(ctx, strings.TrimSpace(a.Login))
	if errors.Is(err, pgx.ErrNoRows) && a.Email != "" && !strings.EqualFold(a.Email, a.Login) {
		u, err = q.GetUserByLogin(ctx, a.Email)
	}
	return u, err
}

var notUsername = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// usernameFrom makes a valid username from a wish and an email.
func usernameFrom(wish, email string) string {
	clean := func(s string) string {
		s = strings.Trim(notUsername.ReplaceAllString(s, "-"), "-.")
		if len(s) > 60 {
			s = s[:60]
		}
		return s
	}
	if u := clean(wish); len(u) >= 2 {
		return u
	}
	local, _, _ := strings.Cut(email, "@")
	if u := clean(local); len(u) >= 2 {
		return u
	}
	return "user"
}

// ExternalUser returns the account of a person whom another system signed
// in. Without one, it makes an account in the household for new accounts
// when create is true. When the other system decides who is an admin, the
// account follows it.
func (s *Service) ExternalUser(ctx context.Context, a ExternalAccount, create bool) (store.User, error) {
	// Most sign-ins find the account as it is, without the lock.
	if u, err := findExternal(ctx, s.q, a); err == nil && (a.Admin == nil || u.IsAdmin == *a.Admin) {
		return u, nil
	} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return store.User{}, err
	}
	var u store.User
	err := s.inTx(ctx, func(q *store.Queries) error {
		// One new account at a time, so that two requests of the same
		// person make one account.
		if err := q.LockSetup(ctx); err != nil {
			return err
		}
		var err error
		u, err = findExternal(ctx, q, a)
		if err == nil {
			if a.Admin != nil && u.IsAdmin != *a.Admin {
				u, err = q.SetUserAdmin(ctx, store.SetUserAdminParams{ID: u.ID, IsAdmin: *a.Admin})
			}
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !create {
			return ErrNoAccount
		}
		addr, err := mail.ParseAddress(strings.TrimSpace(a.Email))
		if err != nil || addr.Address != strings.TrimSpace(a.Email) {
			return ErrBadAccount
		}
		home, err := q.SignupHousehold(ctx, store.SignupHouseholdParams{GroupName: s.cfg.SignupGroup, HouseholdName: s.cfg.SignupHousehold})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoHousehold
		}
		if err != nil {
			return err
		}
		base := usernameFrom(a.Username, addr.Address)
		name := base
		for i := 2; ; i++ {
			_, err := q.GetUserByLogin(ctx, name)
			if errors.Is(err, pgx.ErrNoRows) {
				break
			}
			if err != nil {
				return err
			}
			if i > 99 {
				return ErrUsernameTaken
			}
			name = base + strconv.Itoa(i)
		}
		fullName := strings.TrimSpace(a.FullName)
		if len(fullName) > 128 {
			fullName = fullName[:128]
		}
		u, err = q.CreateExternalUser(ctx, store.CreateExternalUserParams{
			GroupID: home.GroupID, HouseholdID: home.HouseholdID, Email: addr.Address, Username: name,
			FullName: fullName, AuthMethod: a.Method, IsAdmin: a.Admin != nil && *a.Admin,
		})
		if err != nil {
			return MapUnique(err)
		}
		s.log.InfoContext(ctx, "made an account for a person from another sign-in system", "user_id", u.ID, "method", a.Method)
		return nil
	})
	return u, err
}

// SignInExternal starts a session for a person whom another system signed in.
func (s *Service) SignInExternal(ctx context.Context, a ExternalAccount, create bool, userAgent string) (string, store.User, error) {
	u, err := s.ExternalUser(ctx, a, create)
	if err != nil {
		return "", store.User{}, err
	}
	if u.FailedLogins > 0 || u.LockedAt != nil {
		if err := s.q.ResetFailedLogins(ctx, u.ID); err != nil {
			return "", store.User{}, err
		}
	}
	token, err := s.newSession(ctx, s.q, u.ID, userAgent)
	return token, u, err
}
