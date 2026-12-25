// Command mealie runs the Mealie server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/admin"
	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/aiimport"
	"github.com/goatcheese82/mealie/server/internal/api"
	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/avatar"
	"github.com/goatcheese82/mealie/server/internal/backup"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/config"
	"github.com/goatcheese82/mealie/server/internal/cookbooks"
	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/imports"
	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/ingredient/nlp"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/mail"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
	"github.com/goatcheese82/mealie/server/internal/safehttp"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/server"
	"github.com/goatcheese82/mealie/server/internal/sharing"
	"github.com/goatcheese82/mealie/server/internal/shopping"
	"github.com/goatcheese82/mealie/server/internal/social"
	"github.com/goatcheese82/mealie/server/internal/store"
	"github.com/goatcheese82/mealie/server/internal/version"
	"github.com/goatcheese82/mealie/server/internal/video"
	"github.com/goatcheese82/mealie/server/internal/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "mealie:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := openWithRetry(ctx, cfg.DatabaseURL, log)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool, log); err != nil {
		return err
	}
	inst, err := store.New(pool).EnsureInstance(ctx)
	if err != nil {
		return fmt.Errorf("ensure instance: %w", err)
	}
	log.Info("starting mealie", "version", version.Version, "instance", inst.ID, "address", cfg.Address())

	sender := mail.New(mail.SMTPConfig{
		Host: cfg.SMTPHost, Port: cfg.SMTPPort, Username: cfg.SMTPUser, Password: cfg.SMTPPassword,
		From: cfg.SMTPFrom, Security: cfg.SMTPSecurity,
	}, log)
	var directory auth.Directory
	if cfg.LDAPEnabled {
		if directory, err = auth.NewLDAP(auth.LDAPConfig{
			URL: cfg.LDAPServerURL, StartTLS: cfg.LDAPStartTLS, Insecure: cfg.LDAPTLSInsecure, CACertFile: cfg.LDAPTLSCACertFile,
			BaseDN: cfg.LDAPBaseDN, BindDN: cfg.LDAPQueryBind, BindPassword: cfg.LDAPQueryPassword,
			UserFilter: cfg.LDAPUserFilter, AdminFilter: cfg.LDAPAdminFilter,
			IDAttribute: cfg.LDAPIDAttribute, MailAttribute: cfg.LDAPMailAttribute, NameAttribute: cfg.LDAPNameAttribute,
		}); err != nil {
			return err
		}
		log.Info("LDAP sign-in is on", "server", cfg.LDAPServerURL)
	}
	authSvc := auth.NewService(pool, sender, auth.Config{
		BaseURL:          strings.TrimRight(cfg.BaseURL, "/"),
		SessionTTL:       time.Duration(cfg.SessionDays) * 24 * time.Hour,
		MaxLoginAttempts: cfg.MaxLoginAttempts,
		LockoutDuration:  time.Duration(cfg.LockoutHours) * time.Hour,
		AllowSignup:      cfg.AllowSignup,
		InviteTTL:        7 * 24 * time.Hour,
		ResetTTL:         time.Hour,
		SignupGroup:      cfg.DefaultGroup,
		SignupHousehold:  cfg.DefaultHousehold,
		LDAP:             directory,
	}, log)
	go cleanupSessions(ctx, store.New(pool), log)
	signIn, err := signInMethods(cfg, authSvc)
	if err != nil {
		return err
	}

	files := media.New(cfg.DataDir)
	if !files.CanConvertImages() {
		log.Warn("vipsthumbnail and vipsheader are not on the PATH: image uploads are refused until the libvips tools are installed")
	}
	fetcher, err := safehttp.New(safehttp.Config{AllowHosts: cfg.HTTPAllowHosts, DenyHosts: cfg.HTTPDenyHosts, Log: log})
	if err != nil {
		return fmt.Errorf("HTTP_ALLOW_HOSTS and HTTP_DENY_HOSTS: %w", err)
	}
	catalogSvc, recipeSvc := catalog.NewService(pool), recipes.NewService(pool, files, log)
	scrapeSvc := scrape.NewService(fetcher, recipeSvc, catalogSvc, log)
	text, image, audio := cfg.AI()
	models, err := ai.New(ai.Config{
		Text: ai.Provider(text), Image: ai.Provider(image), Audio: ai.Provider(audio),
		Timeout: time.Duration(cfg.AITimeoutSeconds) * time.Second, Log: log,
	})
	if err != nil {
		return fmt.Errorf("AI_BASE_URL, AI_IMAGE_BASE_URL and AI_AUDIO_BASE_URL: %w", err)
	}
	aiSvc := aiimport.New(models, scrapeSvc, doctext.New(), files, video.New(cfg.YTDLPCookiesFile), log)
	if can := aiSvc.Abilities(); can.Pages {
		log.Info("AI imports are on", "model", cfg.AIModel, "photos", can.Photos, "documents", strings.Join(can.Documents, ","),
			"videos", can.Videos, "speech", can.Speech)
	}
	// The workers import web addresses and uploaded files in the background.
	socialSvc := social.New(pool)
	importSvc, err := imports.New(pool, scrapeSvc, aiSvc, socialSvc, cfg.DataDir, log)
	if err != nil {
		return err
	}
	if err := importSvc.Start(ctx); err != nil {
		return fmt.Errorf("start the import workers: %w", err)
	}
	ingredientSvc := ingredient.NewService(pool)
	// The model of the nlp ingredient reader takes a moment to read, so
	// the first request does not wait for it.
	go func() {
		if _, err := nlp.Load(); err != nil {
			log.Error("load the nlp ingredient reader", "error", err)
		}
	}()
	zone, err := cfg.Location()
	if err != nil {
		return err
	}
	go logPlannedMeals(ctx, socialSvc, zone, log)
	sharingSvc := sharing.New(pool, recipeSvc)
	go purgeShareLinks(ctx, sharingSvc, log)
	plannerSvc := planner.New(pool, recipeSvc)
	// The workers send the meal plan of the day to the webhooks.
	integrationSvc, err := integrations.New(integrations.Config{
		Pool: pool, HTTP: fetcher, Planner: plannerSvc, BaseURL: cfg.BaseURL, Zone: zone,
		NotifierServices: cfg.NotifierServices, Log: log,
	})
	if err != nil {
		return err
	}
	recipeSvc.OnChange(integrationSvc.RecipeChanged)
	if err := integrationSvc.Start(ctx); err != nil {
		return fmt.Errorf("start the webhook workers: %w", err)
	}
	go runWebhooks(ctx, integrationSvc, log)
	// The worker keeps the shopping lists and the lists of Microsoft To Do the same.
	shoppingSvc := shopping.New(pool, recipeSvc)
	todoSvc := mstodo.New(mstodo.Config{
		Pool: pool, Shopping: shoppingSvc, Ingredients: ingredientSvc, HTTP: fetcher.HTTPClient(),
		ClientID: cfg.MSTodoClientID, ClientSecret: cfg.MSTodoClientSecret, Tenant: cfg.MSTodoTenant,
		BaseURL: cfg.BaseURL, Log: log,
	})
	shoppingSvc.OnChange(todoSvc.ListChanged)
	todoDone := make(chan struct{})
	go func() {
		defer close(todoDone)
		todoSvc.Run(ctx)
	}()
	if todoSvc.Enabled() {
		log.Info("Microsoft To Do is on", "redirect_uri", todoSvc.RedirectURL(), "push", todoSvc.Push())
	}
	deps := api.Deps{
		DB: pool, Version: version.Version, Auth: authSvc, Store: store.New(pool), Catalog: catalogSvc,
		Recipes:       recipeSvc,
		Scrape:        scrapeSvc,
		Imports:       importSvc,
		SecureCookies: cfg.SecureCookies(), EmailEnabled: sender.Enabled(), Log: log,
		SignIn: signIn.info, OIDC: signIn.oidc, Proxy: signIn.proxy,
		Ingredients:  ingredientSvc,
		RecipeFiles:  recipezip.NewService(recipeSvc, catalogSvc, ingredientSvc, log),
		AI:           models,
		Planner:      plannerSvc,
		Shopping:     shoppingSvc,
		Todo:         todoSvc,
		Cookbooks:    cookbooks.New(pool),
		Social:       socialSvc,
		Sharing:      sharingSvc,
		Integrations: integrationSvc,
		BaseURL:      cfg.BaseURL,
		Admin:        admin.New(pool, files, cfg.DataDir, log),
		Backups:      backup.New(pool, cfg.DataDir, version.Version, log),
		Avatars:      avatar.New(pool, files),
		Instance: api.InstanceInfo{
			DataDir: cfg.DataDir, TimeZone: cfg.TimeZone, AllowSignup: cfg.AllowSignup,
			HTTPAllowHosts: cfg.HTTPAllowHosts, NotifierServices: cfg.NotifierServices,
		},
		Mail: sender,
	}
	srv := &http.Server{
		Addr:              cfg.Address(),
		Handler:           server.New(log, deps, web.Handler()),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
	case <-ctx.Done():
		log.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// The streams of progress end first: an open stream keeps the HTTP server from stopping.
		importSvc.Close()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		// An import that runs gets a short time to finish. After that it
		// stops, and its address waits for the next start.
		stopCtx, cancelStop := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancelStop()
		if err := importSvc.Stop(stopCtx); err != nil {
			log.Warn("stop the import workers", "error", err)
		}
		if err := integrationSvc.Stop(stopCtx); err != nil {
			log.Warn("stop the webhook workers", "error", err)
		}
		select {
		case <-todoDone:
		case <-stopCtx.Done():
			log.Warn("a look at a link with Microsoft To Do did not end in time")
		}
	}
	return nil
}

// cleanupSessions deletes expired sessions once an hour.
func cleanupSessions(ctx context.Context, q *store.Queries, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := q.DeleteExpiredSessions(ctx); err != nil && ctx.Err() == nil {
			log.Error("delete expired sessions", "error", err)
		} else if n > 0 {
			log.Info("deleted expired sessions", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// runWebhooks sends the meal plan of the day to the webhooks whose time
// of day has come. It looks two times a minute, so it sees each minute.
func runWebhooks(ctx context.Context, svc *integrations.Service, log *slog.Logger) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if n, err := svc.RunDue(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("send the meal plans to the webhooks", "error", err)
		} else if n > 0 {
			log.Info("planned the sends of the meal plan to webhooks", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// purgeShareLinks deletes the share links that have ended, each hour. A
// link that has ended does not work also before it is deleted.
func purgeShareLinks(ctx context.Context, svc *sharing.Service, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := svc.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
			log.Error("delete the share links that have ended", "error", err)
		} else if n > 0 {
			log.Info("deleted share links that have ended", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// logPlannedMeals writes the timeline entries for the recipes of the meal
// plans whose day is over. It looks now and then, and not only at
// midnight, so that a server that was off writes the days it missed.
func logPlannedMeals(ctx context.Context, svc *social.Service, zone *time.Location, log *slog.Logger) {
	log.Info("the days of the meal plans end at midnight in the zone of TZ", "zone", zone.String())
	t := time.NewTicker(15 * time.Minute)
	defer t.Stop()
	for {
		if n, err := svc.LogPlannedMeals(ctx, time.Now(), zone); err != nil && ctx.Err() == nil {
			log.Error("write the timeline entries of the meal plans", "error", err)
		} else if n > 0 {
			log.Info("wrote timeline entries for the recipes of the meal plans", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func newLogger(cfg config.Config) *slog.Logger {
	lvl, _ := cfg.SlogLevel()
	opts := &slog.HandlerOptions{Level: lvl}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

// openWithRetry waits up to 30 seconds for the database, so the server can
// start at the same time as its database container.
func openWithRetry(ctx context.Context, url string, log *slog.Logger) (*pgxpool.Pool, error) {
	deadline := time.Now().Add(30 * time.Second)
	for {
		pool, err := database.Open(ctx, url)
		if err == nil {
			return pool, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		log.Warn("database not ready, retrying", "error", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

type signIn struct {
	info  api.SignInInfo
	oidc  *auth.OIDC
	proxy *auth.ProxyConfig
}

// signInMethods sets up OpenID Connect and the reverse proxy.
func signInMethods(cfg config.Config, authSvc *auth.Service) (signIn, error) {
	out := signIn{info: api.SignInInfo{OIDCName: cfg.OIDCProviderName, OIDCAutoRedirect: cfg.OIDCAutoRedirect, LDAP: cfg.LDAPEnabled}}
	if cfg.OIDCEnabled {
		o, err := authSvc.NewOIDC(auth.OIDCConfig{
			Issuer: cfg.OIDCConfigurationURL, ClientID: cfg.OIDCClientID, ClientSecret: cfg.OIDCClientSecret,
			RedirectURL: strings.TrimRight(cfg.BaseURL, "/") + "/api/v1/auth/oidc/callback",
			Signup:      cfg.OIDCSignup, RequireVerifiedEmail: cfg.OIDCRequireVerified,
			UserGroup: cfg.OIDCUserGroup, AdminGroup: cfg.OIDCAdminGroup,
			UserClaim: cfg.OIDCUserClaim, NameClaim: cfg.OIDCNameClaim, GroupsClaim: cfg.OIDCGroupsClaim,
			Scopes: cfg.OIDCScopes, CACertFile: cfg.OIDCTLSCACertFile,
		})
		if err != nil {
			return out, err
		}
		out.oidc = o
	}
	if cfg.ProxyEnabled {
		out.proxy = &auth.ProxyConfig{Header: cfg.ProxyHeader, Secret: cfg.ProxySecret, SecretHeader: cfg.ProxySecretHeader, Signup: cfg.ProxySignup}
		out.info.Proxy = true
	}
	return out, nil
}
