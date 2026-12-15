package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/mail"
	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP status codes.
var (
	ErrInvalidCredentials = errors.New("invalid login or password")
	ErrLocked             = errors.New("account is locked")
	ErrUnauthenticated    = errors.New("not signed in")
	ErrSetupDone          = errors.New("setup is already complete")
	ErrInvalidInvite      = errors.New("invite is invalid, used up or expired")
	ErrSignupClosed       = errors.New("signup needs an invite")
	ErrInvalidReset       = errors.New("reset link is invalid, used or expired")
	ErrEmailTaken         = errors.New("email is already in use")
	ErrUsernameTaken      = errors.New("username is already in use")
	ErrNameTaken          = errors.New("name is already in use")
	ErrNotFound           = errors.New("not found")
	ErrInviteEmail        = errors.New("this invite is for a different email address")
)

// Config holds the auth settings.
type Config struct {
	BaseURL          string
	SessionTTL       time.Duration
	MaxLoginAttempts int
	LockoutDuration  time.Duration
	AllowSignup      bool
	InviteTTL        time.Duration
	ResetTTL         time.Duration
	// SignupGroup and SignupHousehold name the household that people who
	// sign in with LDAP, OpenID Connect or a proxy join. Empty means the
	// oldest group and its oldest household.
	SignupGroup, SignupHousehold string
	// LDAP checks passwords with a directory. Nil when LDAP is off.
	LDAP Directory
}

// Service implements the identity use cases.
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
	mail mail.Sender
	cfg  Config
	log  *slog.Logger
	now  func() time.Time
}

// NewService returns a Service.
func NewService(pool *pgxpool.Pool, sender mail.Sender, cfg Config, log *slog.Logger) *Service {
	return &Service{pool: pool, q: store.New(pool), mail: sender, cfg: cfg, log: log, now: time.Now}
}

// Principal is the signed-in user of a request.
type Principal struct {
	User store.User
	// SessionID is set for browser sessions. It is nil for API tokens.
	SessionID *uuid.UUID
}

func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// SetupNeeded reports whether the instance has no users yet.
func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	n, err := s.q.CountUsers(ctx)
	return n == 0, err
}

// NewAccount holds the fields of a new user.
type NewAccount struct {
	Email    string
	Username string
	FullName string
	Password string
}

// Setup creates the first group, household and admin. It fails once any user exists.
func (s *Service) Setup(ctx context.Context, groupName, householdName string, a NewAccount) (store.User, error) {
	hash, err := HashPassword(a.Password)
	if err != nil {
		return store.User{}, err
	}
	var u store.User
	err = s.inTx(ctx, func(q *store.Queries) error {
		if err := q.LockSetup(ctx); err != nil {
			return err
		}
		n, err := q.CountUsers(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrSetupDone
		}
		g, h, err := createGroupAndHousehold(ctx, q, groupName, householdName)
		if err != nil {
			return err
		}
		u, err = q.CreateUser(ctx, store.CreateUserParams{
			GroupID: g.ID, HouseholdID: h.ID,
			Email: a.Email, Username: a.Username, FullName: a.FullName, PasswordHash: &hash,
			IsAdmin: true, CanManageGroup: true, CanManageHousehold: true, CanInvite: true, CanOrganize: true,
		})
		return MapUnique(err)
	})
	return u, err
}

func createGroupAndHousehold(ctx context.Context, q *store.Queries, groupName, householdName string) (store.Group, store.Household, error) {
	groupName, householdName = strings.TrimSpace(groupName), strings.TrimSpace(householdName)
	g, err := q.CreateGroup(ctx, store.CreateGroupParams{Name: groupName, Slug: slug.Make(groupName, "group")})
	if err != nil {
		return store.Group{}, store.Household{}, MapUnique(err)
	}
	h, err := q.CreateHousehold(ctx, store.CreateHouseholdParams{GroupID: g.ID, Name: householdName, Slug: slug.Make(householdName, "household")})
	if err != nil {
		return store.Group{}, store.Household{}, MapUnique(err)
	}
	return g, h, nil
}

// Register creates a user from an invite, or with a new group and household
// when open signup is on and inviteToken is empty.
func (s *Service) Register(ctx context.Context, inviteToken string, a NewAccount) (store.User, error) {
	hash, err := HashPassword(a.Password)
	if err != nil {
		return store.User{}, err
	}
	var u store.User
	err = s.inTx(ctx, func(q *store.Queries) error {
		params := store.CreateUserParams{Email: a.Email, Username: a.Username, FullName: a.FullName, PasswordHash: &hash}
		if inviteToken == "" {
			if !s.cfg.AllowSignup {
				return ErrSignupClosed
			}
			name := a.FullName
			if name == "" {
				name = a.Username
			}
			g, h, err := createGroupAndHousehold(ctx, q, name+" "+uuid.NewString()[:8], "Home")
			if err != nil {
				return err
			}
			params.GroupID, params.HouseholdID = g.ID, h.ID
			params.CanManageGroup, params.CanManageHousehold, params.CanInvite, params.CanOrganize = true, true, true, true
		} else {
			inv, err := q.UseInvite(ctx, HashToken(inviteToken))
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidInvite
			}
			if err != nil {
				return err
			}
			if inv.Email != nil && !strings.EqualFold(*inv.Email, a.Email) {
				return ErrInviteEmail
			}
			params.GroupID, params.HouseholdID = inv.GroupID, inv.HouseholdID
		}
		u, err = q.CreateUser(ctx, params)
		return MapUnique(err)
	})
	return u, err
}

// Login checks the credentials and starts a session. It returns the session token.
// With LDAP on, the directory checks the password of a person without an
// account and of an account that came from LDAP, and a new person gets an
// account.
func (s *Service) Login(ctx context.Context, login, password, userAgent string) (string, store.User, error) {
	u, err := s.q.GetUserByLogin(ctx, strings.TrimSpace(login))
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", store.User{}, err
	}
	if s.cfg.LDAP != nil && (!found || u.AuthMethod == MethodLDAP) {
		return s.loginLDAP(ctx, login, password, userAgent, u, found)
	}
	if !found {
		burnPasswordCheck(password)
		return "", store.User{}, ErrInvalidCredentials
	}
	if err := s.checkLock(ctx, u); err != nil {
		burnPasswordCheck(password)
		return "", store.User{}, err
	}

	if u.PasswordHash == nil || !CheckPassword(*u.PasswordHash, password) {
		if u.PasswordHash == nil {
			burnPasswordCheck(password)
		}
		return "", store.User{}, s.failedLogin(ctx, u)
	}

	if u.FailedLogins > 0 {
		if err := s.q.ResetFailedLogins(ctx, u.ID); err != nil {
			return "", store.User{}, err
		}
	}
	token, err := s.newSession(ctx, s.q, u.ID, userAgent)
	return token, u, err
}

// checkLock returns ErrLocked while the account is locked, and opens a
// lock that has run out.
func (s *Service) checkLock(ctx context.Context, u store.User) error {
	if u.LockedAt == nil {
		return nil
	}
	if s.now().Before(u.LockedAt.Add(s.cfg.LockoutDuration)) {
		return ErrLocked
	}
	return s.q.ResetFailedLogins(ctx, u.ID)
}

// failedLogin counts a wrong password and returns the error for it.
func (s *Service) failedLogin(ctx context.Context, u store.User) error {
	res, err := s.q.RecordFailedLogin(ctx, store.RecordFailedLoginParams{ID: u.ID, MaxAttempts: int32(s.cfg.MaxLoginAttempts)})
	if err != nil {
		return err
	}
	if res.LockedAt != nil {
		s.log.Warn("account locked after failed logins", "user_id", u.ID, "attempts", res.FailedLogins)
		return ErrLocked
	}
	return ErrInvalidCredentials
}

func (s *Service) loginLDAP(ctx context.Context, login, password, userAgent string, u store.User, found bool) (string, store.User, error) {
	if found {
		if err := s.checkLock(ctx, u); err != nil {
			return "", store.User{}, err
		}
	}
	a, err := s.cfg.LDAP.Authenticate(ctx, login, password)
	if errors.Is(err, ErrInvalidCredentials) {
		if found {
			return "", store.User{}, s.failedLogin(ctx, u)
		}
		return "", store.User{}, ErrInvalidCredentials
	}
	if err != nil {
		s.log.WarnContext(ctx, "LDAP sign-in failed", "error", err)
		return "", store.User{}, ErrDirectory
	}
	return s.SignInExternal(ctx, a, true, userAgent)
}

func (s *Service) newSession(ctx context.Context, q *store.Queries, userID uuid.UUID, userAgent string) (string, error) {
	token := NewToken()
	if len(userAgent) > 512 {
		userAgent = userAgent[:512]
	}
	_, err := q.CreateSession(ctx, store.CreateSessionParams{
		UserID: userID, TokenHash: HashToken(token), ExpiresAt: s.now().Add(s.cfg.SessionTTL), UserAgent: userAgent,
	})
	return token, err
}

// StartSession creates a session for a user who just registered.
func (s *Service) StartSession(ctx context.Context, userID uuid.UUID, userAgent string) (string, error) {
	return s.newSession(ctx, s.q, userID, userAgent)
}

// AllowSignup reports whether people can sign up without an invite.
func (s *Service) AllowSignup() bool { return s.cfg.AllowSignup }

// SessionTTL is how long a session lasts after its last use.
func (s *Service) SessionTTL() time.Duration { return s.cfg.SessionTTL }

// AuthenticateSession returns the principal for a session cookie value.
// It extends the session when less than half of its lifetime is left.
func (s *Service) AuthenticateSession(ctx context.Context, token string) (Principal, error) {
	row, err := s.q.GetSessionUser(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	if row.SessionExpiresAt.Sub(s.now()) < s.cfg.SessionTTL/2 {
		if err := s.q.TouchSession(ctx, store.TouchSessionParams{ID: row.SessionID, ExpiresAt: s.now().Add(s.cfg.SessionTTL)}); err != nil {
			return Principal{}, err
		}
	}
	id := row.SessionID
	return Principal{User: row.User, SessionID: &id}, nil
}

// AuthenticateAPIToken returns the principal for a bearer token.
func (s *Service) AuthenticateAPIToken(ctx context.Context, token string) (Principal, error) {
	row, err := s.q.GetAPITokenUser(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	if err := s.q.TouchAPIToken(ctx, row.TokenID); err != nil {
		return Principal{}, err
	}
	return Principal{User: row.User}, nil
}

// Logout ends the session with this cookie value.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.DeleteSession(ctx, HashToken(token))
}

// ChangePassword checks the current password, sets the new one and ends the
// user's other sessions.
func (s *Service) ChangePassword(ctx context.Context, p Principal, current, next string) error {
	u, err := s.q.GetUser(ctx, p.User.ID)
	if err != nil {
		return err
	}
	if u.PasswordHash == nil || !CheckPassword(*u.PasswordHash, current) {
		return ErrInvalidCredentials
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *store.Queries) error {
		if err := q.SetPassword(ctx, store.SetPasswordParams{ID: u.ID, PasswordHash: &hash}); err != nil {
			return err
		}
		if p.SessionID != nil {
			return q.DeleteUserSessionsExcept(ctx, store.DeleteUserSessionsExceptParams{UserID: u.ID, ID: *p.SessionID})
		}
		return q.DeleteUserSessions(ctx, u.ID)
	})
}

// UpdateProfile changes the user's name, email and username.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, fullName, email, username string) (store.User, error) {
	u, err := s.q.UpdateProfile(ctx, store.UpdateProfileParams{ID: userID, FullName: fullName, Email: email, Username: username})
	return u, MapUnique(err)
}

// ForgotPassword emails a reset link when the address belongs to a user.
// It does not tell the caller whether the address exists.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	u, err := s.q.GetUserByEmail(ctx, strings.TrimSpace(email))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	link, err := s.CreateResetLink(ctx, u.ID)
	if err != nil {
		return err
	}
	return s.mail.Send(ctx, mail.Message{
		To:      u.Email,
		Subject: "Reset your Mealie password",
		Body: fmt.Sprintf("Hi %s,\n\nOpen this link to choose a new password. It works once and expires in %s.\n\n%s\n\nIf you did not ask for this, you can ignore this email.\n",
			displayName(u), humanDuration(s.cfg.ResetTTL), link),
	})
}

// CreateResetLink makes a one-time password reset link for a user.
func (s *Service) CreateResetLink(ctx context.Context, userID uuid.UUID) (string, error) {
	token := NewToken()
	err := s.q.CreatePasswordReset(ctx, store.CreatePasswordResetParams{
		UserID: userID, TokenHash: HashToken(token), ExpiresAt: s.now().Add(s.cfg.ResetTTL),
	})
	if err != nil {
		return "", err
	}
	return s.cfg.BaseURL + "/reset-password?token=" + token, nil
}

// ResetPassword sets a new password from a reset token and ends all sessions.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(q *store.Queries) error {
		userID, err := q.UsePasswordReset(ctx, HashToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidReset
		}
		if err != nil {
			return err
		}
		if err := q.SetPassword(ctx, store.SetPasswordParams{ID: userID, PasswordHash: &hash}); err != nil {
			return err
		}
		return q.DeleteUserSessions(ctx, userID)
	})
}

// CreateAPIToken makes a named API token and returns its value once.
func (s *Service) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string) (store.CreateAPITokenRow, string, error) {
	token := NewToken()
	row, err := s.q.CreateAPIToken(ctx, store.CreateAPITokenParams{UserID: userID, Name: strings.TrimSpace(name), TokenHash: HashToken(token)})
	return row, token, MapUnique(err)
}

// InviteLink is a new invite with its link.
type InviteLink struct {
	Invite store.CreateInviteRow
	Link   string
	Sent   bool
}

// CreateInvite makes an invite to the principal's household. When email is
// set, only that address can use it, and the link goes to it by email.
func (s *Service) CreateInvite(ctx context.Context, p Principal, usesLeft int, email string) (InviteLink, error) {
	token := NewToken()
	var emailPtr *string
	if email = strings.TrimSpace(email); email != "" {
		emailPtr = &email
	}
	createdBy := p.User.ID
	inv, err := s.q.CreateInvite(ctx, store.CreateInviteParams{
		GroupID: p.User.GroupID, HouseholdID: p.User.HouseholdID, TokenHash: HashToken(token),
		UsesLeft: int32(usesLeft), Email: emailPtr, CreatedBy: &createdBy, ExpiresAt: s.now().Add(s.cfg.InviteTTL),
	})
	if err != nil {
		return InviteLink{}, err
	}
	out := InviteLink{Invite: inv, Link: s.cfg.BaseURL + "/register?invite=" + token}
	if emailPtr != nil && s.mail.Enabled() {
		err := s.mail.Send(ctx, mail.Message{
			To:      email,
			Subject: "You're invited to Mealie",
			Body: fmt.Sprintf("%s invited you to their household on Mealie.\n\nOpen this link to create your account. It expires in %s.\n\n%s\n",
				displayName(p.User), humanDuration(s.cfg.InviteTTL), out.Link),
		})
		if err != nil {
			s.log.Error("send invite email", "error", err)
		} else {
			out.Sent = true
		}
	}
	return out, nil
}

func displayName(u store.User) string {
	if u.FullName != "" {
		return u.FullName
	}
	return u.Username
}

func humanDuration(d time.Duration) string {
	if d >= 48*time.Hour {
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	}
	if d >= 2*time.Hour {
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d minutes", int(d.Minutes()))
}

// MapUnique turns unique-constraint errors into the matching sentinel error.
func MapUnique(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return err
	}
	switch {
	case strings.Contains(pgErr.ConstraintName, "email"):
		return ErrEmailTaken
	case strings.Contains(pgErr.ConstraintName, "username"):
		return ErrUsernameTaken
	case strings.Contains(pgErr.ConstraintName, "name"), strings.Contains(pgErr.ConstraintName, "slug"):
		return ErrNameTaken
	}
	return err
}
