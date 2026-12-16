package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/testdb"
)

// ldapImage is an OpenLDAP server for the tests.
const ldapImage = "bitnamilegacy/openldap:2.6.10"

// startLDAP starts OpenLDAP with the people of testdata/people.ldif and
// returns its address.
func startLDAP(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping LDAP test in -short mode")
	}
	ctx := context.Background()
	ctr, err := testcontainers.Run(ctx, ldapImage,
		testcontainers.WithEnv(map[string]string{
			"LDAP_ROOT": "dc=example,dc=org", "LDAP_ADMIN_USERNAME": "admin", "LDAP_ADMIN_PASSWORD": "admin-password",
			"LDAP_CUSTOM_LDIF_DIR": "/ldifs",
		}),
		testcontainers.WithFiles(testcontainers.ContainerFile{HostFilePath: "testdata/people.ldif", ContainerFilePath: "/ldifs/people.ldif", FileMode: 0o644}),
		testcontainers.WithExposedPorts("1389/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("1389/tcp").WithStartupTimeout(90*time.Second)),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("start openldap: %v", err)
	}
	host, err := ctr.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := ctr.MappedPort(ctx, "1389/tcp")
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("ldap://%s:%s", host, port.Port())
	// The port opens before the people are loaded.
	d, _ := NewLDAP(LDAPConfig{URL: url, BaseDN: "dc=example,dc=org", BindDN: "uid=reader,dc=example,dc=org", BindPassword: "reader-password"})
	for i := 0; ; i++ {
		if _, err := d.Authenticate(ctx, "bob", "bob-password"); err == nil {
			break
		} else if i > 60 {
			t.Fatalf("openldap is not ready: %v", err)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return url
}

func TestLDAP(t *testing.T) {
	url := startLDAP(t)
	ctx := context.Background()
	cfg := LDAPConfig{
		URL: url, BaseDN: "ou=people,dc=example,dc=org",
		BindDN: "uid=reader,dc=example,dc=org", BindPassword: "reader-password",
		UserFilter: "(!(employeeType=blocked))", AdminFilter: "employeeType=admin", NameAttribute: "cn",
	}
	d, err := NewLDAP(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("directory", func(t *testing.T) {
		a, err := d.Authenticate(ctx, "ann", "ann-password")
		if err != nil {
			t.Fatal(err)
		}
		if a.Method != MethodLDAP || a.Login != "ann" || a.Email != "ann@example.org" || a.FullName != "Ann Smith" || a.Admin == nil || !*a.Admin {
			t.Errorf("ann: %+v", a)
		}
		a, err = d.Authenticate(ctx, "bob@example.org", "bob-password")
		if err != nil || a.Login != "bob" || a.Admin == nil || *a.Admin {
			t.Errorf("bob by mail: %+v %v", a, err)
		}
		for name, try := range map[string][2]string{
			"wrong password": {"ann", "bob-password"},
			"empty password": {"ann", ""},
			"nobody":         {"zed", "zed-password"},
			"blocked":        {"eve", "eve-password"},
			"a filter":       {"*", "ann-password"},
			"outside":        {"reader", "reader-password"},
		} {
			if _, err := d.Authenticate(ctx, try[0], try[1]); !errors.Is(err, ErrInvalidCredentials) {
				t.Errorf("%s: %v", name, err)
			}
		}
		bad, _ := NewLDAP(LDAPConfig{URL: url, BaseDN: cfg.BaseDN, BindDN: cfg.BindDN, BindPassword: "wrong"})
		if _, err := bad.Authenticate(ctx, "ann", "ann-password"); !errors.Is(err, ErrDirectory) {
			t.Errorf("wrong search password: %v", err)
		}
		gone, _ := NewLDAP(LDAPConfig{URL: "ldap://127.0.0.1:1", BaseDN: cfg.BaseDN, Timeout: time.Second})
		if _, err := gone.Authenticate(ctx, "ann", "ann-password"); !errors.Is(err, ErrDirectory) {
			t.Errorf("no server: %v", err)
		}
	})

	t.Run("sign in", func(t *testing.T) {
		pool := testdb.New(t)
		log := slog.New(slog.DiscardHandler)
		if err := database.Migrate(ctx, pool, log); err != nil {
			t.Fatal(err)
		}
		s := NewService(pool, nil, Config{SessionTTL: time.Hour, MaxLoginAttempts: 2, LockoutDuration: time.Hour, LDAP: d, SignupHousehold: "Kitchen"}, log)
		if _, err := s.Setup(ctx, "Home", "Smiths", NewAccount{Email: "ben@example.com", Username: "ben", Password: "ben-password"}); err != nil {
			t.Fatal(err)
		}
		// No household has the name of SignupHousehold yet.
		if _, _, err := s.Login(ctx, "ann", "ann-password", "test"); !errors.Is(err, ErrNoHousehold) {
			t.Fatalf("no household: %v", err)
		}
		s.cfg.SignupHousehold = ""
		token, u, err := s.Login(ctx, "ann", "ann-password", "test")
		if err != nil || token == "" {
			t.Fatal(err)
		}
		if u.Username != "ann" || u.Email != "ann@example.org" || u.FullName != "Ann Smith" || u.AuthMethod != MethodLDAP || !u.IsAdmin || !u.CanManageGroup {
			t.Errorf("ann: %+v", u)
		}
		if _, u, err := s.Login(ctx, "bob", "bob-password", "test"); err != nil || u.IsAdmin || u.CanInvite {
			t.Errorf("bob: %+v %v", u, err)
		}
		// Ben has a password of this server, which the directory does not check.
		if _, _, err := s.Login(ctx, "ben", "ben-password", "test"); err != nil {
			t.Errorf("ben: %v", err)
		}
		// Wrong passwords of the directory count, and lock the account.
		if _, _, err := s.Login(ctx, "bob", "nope", "test"); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("bob wrong: %v", err)
		}
		if _, _, err := s.Login(ctx, "bob", "nope", "test"); !errors.Is(err, ErrLocked) {
			t.Errorf("bob locked: %v", err)
		}
		if _, _, err := s.Login(ctx, "bob", "bob-password", "test"); !errors.Is(err, ErrLocked) {
			t.Errorf("bob still locked: %v", err)
		}
		// Without signup, a person without an account gets none.
		if _, err := s.ExternalUser(ctx, ExternalAccount{Method: MethodProxy, Login: "kim", Email: "kim@example.org"}, false); !errors.Is(err, ErrNoAccount) {
			t.Errorf("kim: %v", err)
		}
		// A taken username gets a number.
		u, err = s.ExternalUser(ctx, ExternalAccount{Method: MethodOIDC, Login: "ben2@example.org", Username: "ben", Email: "ben2@example.org"}, true)
		if err != nil || u.Username != "ben2" {
			t.Errorf("second ben: %+v %v", u, err)
		}
	})
}
