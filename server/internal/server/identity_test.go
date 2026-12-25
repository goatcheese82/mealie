package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/admin"
	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/aiimport"
	"github.com/goatcheese82/mealie/server/internal/api"
	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/avatar"
	"github.com/goatcheese82/mealie/server/internal/backup"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/cookbooks"
	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/imports"
	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/mail"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/mstodo/mstodotest"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
	"github.com/goatcheese82/mealie/server/internal/safehttp"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/sharing"
	"github.com/goatcheese82/mealie/server/internal/shopping"
	"github.com/goatcheese82/mealie/server/internal/social"
	"github.com/goatcheese82/mealie/server/internal/store"
	"github.com/goatcheese82/mealie/server/internal/testdb"
	"github.com/goatcheese82/mealie/server/internal/video"
)

// outbox is a mail.Sender that keeps messages in memory.
type outbox struct {
	mu   sync.Mutex
	msgs []mail.Message
}

func (o *outbox) Send(_ context.Context, m mail.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.msgs = append(o.msgs, m)
	return nil
}
func (o *outbox) Enabled() bool { return true }
func (o *outbox) last() mail.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.msgs[len(o.msgs)-1]
}

// testBaseURL is the public address that the test server has in links.
const testBaseURL = "https://mealie.test"

// testZone is the time zone of the test server: the times of day of the
// webhooks are in it. It is not UTC, so a test sees a mix-up of the two.
var testZone = time.FixedZone("test", -5*3600)

type client struct {
	t     *testing.T
	base  string
	http  *http.Client
	token string
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

// call sends a JSON request and decodes the JSON response into out when out is not nil.
func (c *client) call(method, path string, body any, out any) int {
	c.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode == 422 && testing.Verbose() {
		c.t.Logf("%s %s: %s", method, path, data)
	}
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(data, out); err != nil {
			c.t.Fatalf("%s %s: decode %q: %v", method, path, data, err)
		}
	}
	return res.StatusCode
}

func (c *client) want(status int, method, path string, body any, out any) {
	c.t.Helper()
	if got := c.call(method, path, body, out); got != status {
		c.t.Fatalf("%s %s: status %d, want %d", method, path, got, status)
	}
}

type me struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	Permissions struct {
		Admin, ManageHousehold, Invite bool
	} `json:"permissions"`
	Household struct{ ID, Name string } `json:"household"`
	Group     struct{ ID, Name string } `json:"group"`
}

func account(name string) map[string]string {
	return map[string]string{"email": name + "@example.com", "username": name, "fullName": strings.ToUpper(name[:1]) + name[1:], "password": "correct horse " + name}
}

var tokenParam = regexp.MustCompile(`(?:invite|token)=([A-Za-z0-9_-]+)`)

func tokenFrom(t *testing.T, link string) string {
	t.Helper()
	m := tokenParam.FindStringSubmatch(link)
	if m == nil {
		t.Fatalf("no token in %q", link)
	}
	return m[1]
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

// env is a server on a fresh database.
type env struct {
	url  string
	pool *pgxpool.Pool
	auth *auth.Service
	box  *outbox
	// dataDir is the folder that holds the uploaded files.
	dataDir string
	// integrations sends to the webhooks. The tests tell it the time.
	integrations *integrations.Service
	// todo keeps the links with Microsoft To Do.
	todo *mstodo.Service
}

func newEnv(t *testing.T, allowSignup bool) *env {
	t.Helper()
	return newEnvWith(t, allowSignup, nil, nil)
}

// newEnvWith is newEnv for a server with a language model and a video
// reader. Both can be nil.
func newEnvWith(t *testing.T, allowSignup bool, models *ai.Client, videos *video.Reader) *env {
	t.Helper()
	return newEnvConfig(t, envConfig{allowSignup: allowSignup, models: models, videos: videos})
}

// envConfig is what a test server can have beyond the usual.
type envConfig struct {
	allowSignup bool
	models      *ai.Client
	videos      *video.Reader
	// ldap checks passwords with a directory.
	ldap auth.Directory
	// signIn adds OpenID Connect or the proxy, with the address of the server.
	signIn func(base string, svc *auth.Service, deps *api.Deps)
	// microsoft is the stand-in for Microsoft. With it, the server has the
	// link with Microsoft To Do. todoPush lets the stand-in tell the server
	// about a changed task, and todoWorker runs the worker of the links.
	microsoft  *mstodotest.Fake
	todoPush   bool
	todoWorker bool
}

func newEnvConfig(t *testing.T, ec envConfig) *env {
	t.Helper()
	allowSignup, models, videos := ec.allowSignup, ec.models, ec.videos
	pool := testdb.New(t)
	// Server errors show in the test output; everything else is dropped.
	log := slog.New(slog.NewTextHandler(testWriter{t}, &slog.HandlerOptions{Level: slog.LevelError}))
	if err := database.Migrate(context.Background(), pool, log); err != nil {
		t.Fatal(err)
	}
	box := &outbox{}
	dataDir := t.TempDir()
	svc := auth.NewService(pool, box, auth.Config{
		BaseURL: "http://mealie.test", SessionTTL: 24 * time.Hour, MaxLoginAttempts: 3,
		LockoutDuration: time.Hour, InviteTTL: time.Hour, ResetTTL: time.Hour, AllowSignup: allowSignup,
		LDAP: ec.ldap,
	}, log)
	// The tests fetch pages from a test server on this machine.
	fetcher, err := safehttp.New(safehttp.Config{AllowHosts: []string{"127.0.0.1"}, DenyHosts: []string{"denied.test"}, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	files := media.New(dataDir)
	catalogSvc, recipeSvc := catalog.NewService(pool), recipes.NewService(pool, files, log)
	scrapeSvc := scrape.NewService(fetcher, recipeSvc, catalogSvc, log)
	aiSvc := aiimport.New(models, scrapeSvc, doctext.New(), files, videos, log)
	socialSvc := social.New(pool)
	importSvc, err := imports.New(pool, scrapeSvc, aiSvc, socialSvc, dataDir, log)
	if err != nil {
		t.Fatal(err)
	}
	if err := importSvc.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = importSvc.Stop(ctx)
	})
	ingredientSvc := ingredient.NewService(pool)
	plannerSvc := planner.New(pool, recipeSvc)
	integrationSvc, err := integrations.New(integrations.Config{
		Pool: pool, HTTP: fetcher, Planner: plannerSvc, BaseURL: testBaseURL, Zone: testZone, Log: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	recipeSvc.OnChange(integrationSvc.RecipeChanged)
	if err := integrationSvc.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = integrationSvc.Stop(ctx)
	})
	shoppingSvc := shopping.New(pool, recipeSvc)
	deps := api.Deps{
		DB: pool, Version: "test", Auth: svc, Store: store.New(pool), Catalog: catalogSvc,
		Recipes: recipeSvc, Scrape: scrapeSvc, Imports: importSvc,
		EmailEnabled: true, Log: log,
		Ingredients:  ingredientSvc,
		RecipeFiles:  recipezip.NewService(recipeSvc, catalogSvc, ingredientSvc, log),
		AI:           models,
		Planner:      plannerSvc,
		Shopping:     shoppingSvc,
		Cookbooks:    cookbooks.New(pool),
		Social:       socialSvc,
		Sharing:      sharing.New(pool, recipeSvc),
		Integrations: integrationSvc,
		BaseURL:      testBaseURL,
		Admin:        admin.New(pool, files, dataDir, log),
		Backups:      backup.New(pool, dataDir, "test", log),
		Avatars:      avatar.New(pool, files),
		Instance:     api.InstanceInfo{DataDir: dataDir, TimeZone: "test", AllowSignup: allowSignup, HTTPAllowHosts: []string{"127.0.0.1"}},
		Mail:         box,
	}
	// The address is known before the server starts, for the callback of OpenID Connect.
	srv := httptest.NewUnstartedServer(nil)
	if ec.signIn != nil {
		ec.signIn("http://"+srv.Listener.Addr().String(), svc, &deps)
	}
	todoCfg := mstodo.Config{Pool: pool, Shopping: shoppingSvc, Ingredients: ingredientSvc, BaseURL: testBaseURL, Log: log}
	if ms := ec.microsoft; ms != nil {
		todoCfg.ClientID, todoCfg.ClientSecret = "client", "secret"
		todoCfg.AuthURL, todoCfg.GraphURL = ms.URL, ms.GraphURL()
		// The public address of the test server is not a real one, so
		// the stand-in sends its messages to the address of the machine.
		todoCfg.NotifyURL = "http://" + srv.Listener.Addr().String() + mstodo.NotifyPath
		if !ec.todoPush {
			ms.Lock(func() { ms.NoSubscriptions = true })
		}
	} else {
		// A server without an app registration does not ask Microsoft.
		todoCfg.BaseURL = "http://mealie.test"
	}
	todoSvc := mstodo.New(todoCfg)
	shoppingSvc.OnChange(todoSvc.ListChanged)
	deps.Todo = todoSvc
	if ec.todoWorker {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			todoSvc.Run(ctx)
		}()
		t.Cleanup(func() {
			cancel()
			<-done
		})
	}
	srv.Config.Handler = New(log, deps, ui)
	srv.Start()
	t.Cleanup(srv.Close)
	return &env{url: srv.URL, pool: pool, auth: svc, box: box, dataDir: dataDir, integrations: integrationSvc, todo: todoSvc}
}

// setup creates the first admin and returns a signed-in client.
func (e *env) setup(t *testing.T, name string) (*client, me) {
	t.Helper()
	c := newClient(t, e.url)
	var out me
	c.want(201, "POST", "/api/v1/auth/setup", map[string]any{
		"groupName": "Home", "householdName": "Smiths", "admin": account(name),
	}, &out)
	return c, out
}

// join registers a new user with an invite that inviter makes.
func (e *env) join(t *testing.T, inviter *client, name string) (*client, me) {
	t.Helper()
	var inv struct{ Link string }
	inviter.want(201, "POST", "/api/v1/households/self/invites", map[string]any{}, &inv)
	c := newClient(t, e.url)
	a := account(name)
	var out me
	c.want(201, "POST", "/api/v1/auth/register", map[string]any{
		"invite": tokenFrom(t, inv.Link), "email": a["email"], "username": a["username"], "fullName": a["fullName"], "password": a["password"],
	}, &out)
	return c, out
}

func TestIdentity(t *testing.T) {
	e := newEnv(t, false)
	pool, svc, box := e.pool, e.auth, e.box
	srv := struct{ URL string }{e.url}
	ctx := context.Background()

	admin := newClient(t, srv.URL)
	var status struct{ SetupNeeded bool }
	admin.want(200, "GET", "/api/v1/auth/status", nil, &status)
	if !status.SetupNeeded {
		t.Fatal("setup should be needed")
	}
	admin.want(401, "GET", "/api/v1/me", nil, nil)

	var adminMe me
	admin.want(201, "POST", "/api/v1/auth/setup", map[string]any{
		"groupName": "Home", "householdName": "Smiths", "admin": account("ben"),
	}, &adminMe)
	if !adminMe.Permissions.Admin || adminMe.Household.Name != "Smiths" {
		t.Fatalf("admin: %+v", adminMe)
	}
	admin.want(200, "GET", "/api/v1/me", nil, nil)

	t.Run("setup runs once", func(t *testing.T) {
		c := newClient(t, srv.URL)
		c.want(409, "POST", "/api/v1/auth/setup", map[string]any{"groupName": "X", "householdName": "Y", "admin": account("eve")}, nil)
	})

	t.Run("signup is closed without an invite", func(t *testing.T) {
		c := newClient(t, srv.URL)
		c.want(403, "POST", "/api/v1/auth/register", account("eve"), nil)
	})

	// A second household in the same group, with its own member.
	var other struct{ ID string }
	admin.want(201, "POST", "/api/v1/groups/self/households", map[string]string{"name": "Joneses"}, &other)

	var inv struct{ Link string }
	admin.want(201, "POST", "/api/v1/households/self/invites", map[string]any{"uses": 1}, &inv)
	ann := newClient(t, srv.URL)
	reg := account("ann")
	var annMe me
	ann.want(201, "POST", "/api/v1/auth/register", map[string]any{
		"invite": tokenFrom(t, inv.Link), "email": reg["email"], "username": reg["username"], "fullName": reg["fullName"], "password": reg["password"],
	}, &annMe)
	if annMe.Household.ID != adminMe.Household.ID || annMe.Permissions.Admin || annMe.Permissions.Invite {
		t.Fatalf("ann: %+v", annMe)
	}

	t.Run("invite is single use", func(t *testing.T) {
		c := newClient(t, srv.URL)
		a := account("bob")
		c.want(422, "POST", "/api/v1/auth/register", map[string]any{
			"invite": tokenFrom(t, inv.Link), "email": a["email"], "username": a["username"], "password": a["password"],
		}, nil)
	})

	t.Run("email-bound invite", func(t *testing.T) {
		var inv struct {
			Link    string
			Emailed bool
		}
		admin.want(201, "POST", "/api/v1/households/self/invites", map[string]any{"email": "cat@example.com"}, &inv)
		if !inv.Emailed || box.last().To != "cat@example.com" {
			t.Fatalf("invite not emailed: %+v", inv)
		}
		c := newClient(t, srv.URL)
		a := account("dan")
		c.want(422, "POST", "/api/v1/auth/register", map[string]any{
			"invite": tokenFrom(t, inv.Link), "email": a["email"], "username": a["username"], "password": a["password"],
		}, nil)
	})

	t.Run("duplicate username", func(t *testing.T) {
		var inv struct{ Link string }
		admin.want(201, "POST", "/api/v1/households/self/invites", map[string]any{}, &inv)
		c := newClient(t, srv.URL)
		c.want(409, "POST", "/api/v1/auth/register", map[string]any{
			"invite": tokenFrom(t, inv.Link), "email": "new@example.com", "username": "BEN", "password": "long enough",
		}, nil)
	})

	t.Run("permissions", func(t *testing.T) {
		ann.want(403, "POST", "/api/v1/households/self/invites", map[string]any{}, nil)
		ann.want(403, "PUT", "/api/v1/households/self", map[string]any{"name": "Mine", "private": false, "lockRecipeEdits": true, "firstDayOfWeek": 0}, nil)
		ann.want(403, "POST", "/api/v1/groups/self/households", map[string]string{"name": "Mine"}, nil)
		ann.want(403, "GET", "/api/v1/admin/users", nil, nil)
		admin.want(403, "PUT", "/api/v1/households/self/members/"+adminMe.ID+"/permissions", map[string]bool{"manageHousehold": true, "invite": false, "organize": true}, nil)

		admin.want(200, "PUT", "/api/v1/households/self/members/"+annMe.ID+"/permissions", map[string]bool{"manageHousehold": false, "invite": true, "organize": false}, nil)
		ann.want(201, "POST", "/api/v1/households/self/invites", map[string]any{}, nil)
	})

	t.Run("household isolation", func(t *testing.T) {
		// Move a new member into the other household via an invite made there.
		var inv struct{ Link string }
		q := store.New(pool)
		a, _ := q.GetUser(ctx, mustUUID(t, adminMe.ID))
		row, err := svc.CreateInvite(ctx, auth.Principal{User: withHousehold(a, other.ID)}, 1, "")
		if err != nil {
			t.Fatal(err)
		}
		inv.Link = row.Link
		joe := newClient(t, srv.URL)
		j := account("joe")
		var joeMe me
		joe.want(201, "POST", "/api/v1/auth/register", map[string]any{
			"invite": tokenFrom(t, inv.Link), "email": j["email"], "username": j["username"], "password": j["password"],
		}, &joeMe)
		if joeMe.Household.ID != other.ID {
			t.Fatalf("joe in %s, want %s", joeMe.Household.ID, other.ID)
		}

		var members []struct{ Username string }
		joe.want(200, "GET", "/api/v1/households/self/members", nil, &members)
		if len(members) != 1 || members[0].Username != "joe" {
			t.Fatalf("joe sees %+v", members)
		}
		admin.want(200, "GET", "/api/v1/households/self/members", nil, &members)
		for _, m := range members {
			if m.Username == "joe" {
				t.Fatal("smiths see joe")
			}
		}
		// Admin of the Smiths cannot edit Joe through the household endpoint.
		admin.want(404, "PUT", "/api/v1/households/self/members/"+joeMe.ID+"/permissions", map[string]bool{"manageHousehold": false, "invite": true, "organize": false}, nil)

		var households []struct{ Name string }
		joe.want(200, "GET", "/api/v1/groups/self/households", nil, &households)
		if len(households) != 2 {
			t.Fatalf("households %+v", households)
		}
	})

	t.Run("api tokens", func(t *testing.T) {
		var tok struct{ ID, Token string }
		ann.want(201, "POST", "/api/v1/me/tokens", map[string]string{"name": "script"}, &tok)
		ann.want(409, "POST", "/api/v1/me/tokens", map[string]string{"name": "script"}, nil)
		bot := newClient(t, srv.URL)
		bot.token = tok.Token
		var botMe me
		bot.want(200, "GET", "/api/v1/me", nil, &botMe)
		if botMe.ID != annMe.ID {
			t.Fatal("token signs in as the wrong user")
		}
		admin.want(404, "DELETE", "/api/v1/me/tokens/"+tok.ID, nil, nil)
		ann.want(204, "DELETE", "/api/v1/me/tokens/"+tok.ID, nil, nil)
		bot.want(401, "GET", "/api/v1/me", nil, nil)
	})

	t.Run("lockout and unlock", func(t *testing.T) {
		c := newClient(t, srv.URL)
		bad := map[string]string{"login": "ann", "password": "wrong password"}
		c.want(401, "POST", "/api/v1/auth/login", bad, nil)
		c.want(401, "POST", "/api/v1/auth/login", bad, nil)
		c.want(423, "POST", "/api/v1/auth/login", bad, nil)
		c.want(423, "POST", "/api/v1/auth/login", map[string]string{"login": "ann", "password": reg["password"]}, nil)
		admin.want(204, "POST", "/api/v1/admin/users/"+annMe.ID+"/unlock", nil, nil)
		c.want(200, "POST", "/api/v1/auth/login", map[string]string{"login": "ANN@example.com", "password": reg["password"]}, nil)
	})

	t.Run("change password ends other sessions", func(t *testing.T) {
		second := newClient(t, srv.URL)
		second.want(200, "POST", "/api/v1/auth/login", map[string]string{"login": "ann", "password": reg["password"]}, nil)
		ann.want(422, "POST", "/api/v1/me/password", map[string]string{"current": "nope", "new": "brand new pass"}, nil)
		ann.want(204, "POST", "/api/v1/me/password", map[string]string{"current": reg["password"], "new": "brand new pass"}, nil)
		ann.want(200, "GET", "/api/v1/me", nil, nil)
		second.want(401, "GET", "/api/v1/me", nil, nil)
		reg["password"] = "brand new pass"
	})

	t.Run("forgot and reset password", func(t *testing.T) {
		c := newClient(t, srv.URL)
		c.want(202, "POST", "/api/v1/auth/forgot-password", map[string]string{"email": "nobody@example.com"}, nil)
		c.want(202, "POST", "/api/v1/auth/forgot-password", map[string]string{"email": "ann@example.com"}, nil)
		m := box.last()
		if m.To != "ann@example.com" {
			t.Fatalf("reset mail to %q", m.To)
		}
		tok := tokenFrom(t, m.Body)
		c.want(204, "POST", "/api/v1/auth/reset-password", map[string]string{"token": tok, "password": "reset password"}, nil)
		c.want(422, "POST", "/api/v1/auth/reset-password", map[string]string{"token": tok, "password": "reset again!"}, nil)
		ann.want(401, "GET", "/api/v1/me", nil, nil)
		ann.want(200, "POST", "/api/v1/auth/login", map[string]string{"login": "ann", "password": "reset password"}, nil)
	})

	t.Run("logout", func(t *testing.T) {
		ann.want(204, "POST", "/api/v1/auth/logout", nil, nil)
		ann.want(401, "GET", "/api/v1/me", nil, nil)
	})

	t.Run("cross-site request is refused", func(t *testing.T) {
		req, _ := http.NewRequest("POST", srv.URL+"/api/v1/households/self/invites", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		res, err := admin.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("status %d", res.StatusCode)
		}
	})
}

func mustUUID(t *testing.T, s string) uuid.UUID {
	t.Helper()
	id, err := uuid.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func withHousehold(u store.User, householdID string) store.User {
	u.HouseholdID = uuid.MustParse(householdID)
	return u
}

// otherHousehold registers a user in another household of the inviter's group.
func (e *env) otherHousehold(t *testing.T, inviter *client, householdID, name string) *client {
	t.Helper()
	var inviterMe me
	inviter.want(200, "GET", "/api/v1/me", nil, &inviterMe)
	u, err := store.New(e.pool).GetUser(context.Background(), mustUUID(t, inviterMe.ID))
	if err != nil {
		t.Fatal(err)
	}
	link, err := e.auth.CreateInvite(context.Background(), auth.Principal{User: withHousehold(u, householdID)}, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(t, e.url)
	a := account(name)
	c.want(201, "POST", "/api/v1/auth/register", map[string]any{
		"invite": tokenFrom(t, link.Link), "email": a["email"], "username": a["username"], "password": a["password"],
	}, nil)
	return c
}
