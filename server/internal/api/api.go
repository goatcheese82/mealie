// Package api defines the HTTP API operations.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/goatcheese82/mealie/server/internal/admin"
	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/auth"
	"github.com/goatcheese82/mealie/server/internal/avatar"
	"github.com/goatcheese82/mealie/server/internal/backup"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/cookbooks"
	"github.com/goatcheese82/mealie/server/internal/imports"
	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/mail"
	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/recipezip"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/sharing"
	"github.com/goatcheese82/mealie/server/internal/shopping"
	"github.com/goatcheese82/mealie/server/internal/social"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Pinger reports whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps holds what the operations need.
type Deps struct {
	DB      Pinger
	Version string
	// Auth and Store are nil when the server only builds the OpenAPI spec.
	Auth          *auth.Service
	Store         *store.Queries
	Catalog       *catalog.Service
	Recipes       *recipes.Service
	Scrape        *scrape.Service
	Imports       *imports.Service
	SecureCookies bool
	// SignIn says which other sign-in methods are on.
	SignIn SignInInfo
	// OIDC signs people in with an OpenID Connect provider. Nil when off.
	OIDC *auth.OIDC
	// Proxy trusts a reverse proxy that names the person. Nil when off.
	Proxy        *auth.ProxyConfig
	Ingredients  *ingredient.Service
	EmailEnabled bool
	Log          *slog.Logger
	RecipeFiles  *recipezip.Service
	// AI asks a language model. It is nil when the server has no model.
	AI        *ai.Client
	Planner   *planner.Service
	Shopping  *shopping.Service
	Cookbooks *cookbooks.Service
	Social    *social.Service
	Sharing   *sharing.Service
	// Integrations keeps the recipe actions and the webhooks.
	Integrations *integrations.Service
	// BaseURL is the public address of the server, without a slash at the end.
	BaseURL string
	// Admin does the work of the instance admin.
	Admin *admin.Service
	// Instance is the configuration that the admin pages show.
	Instance InstanceInfo
	// Backups makes and restores backups.
	Backups *backup.Service
	// Mail sends email. It is nil when the server only builds the OpenAPI spec.
	Mail mail.Sender
	// Avatars keeps the pictures of the users.
	Avatars *avatar.Service
	// Todo keeps shopping lists and lists of Microsoft To Do the same. It
	// is nil when the server only builds the OpenAPI spec.
	Todo *mstodo.Service
}

// Config returns the Huma configuration for the Mealie API.
func Config(version string) huma.Config {
	cfg := huma.DefaultConfig("Mealie API", version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.Info.Description = "API for the Mealie recipe manager."
	cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"session": {Type: "apiKey", In: "cookie", Name: SessionCookie, Description: "Browser session from POST /api/v1/auth/login."},
		"token":   {Type: "http", Scheme: "bearer", Description: "API token from POST /api/v1/me/tokens."},
	}
	return cfg
}

// Register adds every operation to the API.
func Register(a huma.API, d Deps) {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	h := &handlers{Deps: d, api: a}
	a.UseMiddleware(h.authenticate)
	registerHealth(a, d)
	h.registerAuth(a)
	h.registerOIDC(a)
	h.registerMe(a)
	h.registerUserImages(a)
	h.registerHouseholds(a)
	h.registerAdmin(a)
	h.registerCatalog(a)
	h.registerIngredients(a)
	h.registerRecipes(a)
	h.registerRecipeMedia(a)
	h.registerRecipeSuggestions(a)
	h.registerRecipeBulk(a)
	h.registerRecipeImports(a)
	h.registerRecipeImportBatches(a)
	h.registerRecipeImportApps(a)
	h.registerRecipeFiles(a)
	h.registerMealPlans(a)
	h.registerMealPlanFeed(a)
	h.registerShoppingLists(a)
	h.registerCookbooks(a)
	h.registerSocial(a)
	h.registerSharing(a)
	h.registerIntegrations(a)
	h.registerMicrosoftTodo(a)
}

type handlers struct {
	Deps
	api huma.API
}

// HealthOutput is the response of the health check.
type HealthOutput struct {
	Body struct {
		Status  string `json:"status" enum:"ok" doc:"Always ok; failures return 503"`
		Version string `json:"version" doc:"Server version"`
	}
}

func registerHealth(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/api/v1/health",
		Summary:     "Health check",
		Description: "Returns 200 when the server and its database answer, and 503 when the database does not.",
		Errors:      []int{http.StatusServiceUnavailable},
		Tags:        []string{"System"},
	}, func(ctx context.Context, _ *struct{}) (*HealthOutput, error) {
		if err := CheckDB(ctx, d.DB); err != nil {
			return nil, huma.Error503ServiceUnavailable("database unavailable")
		}
		out := &HealthOutput{}
		out.Body.Status = "ok"
		out.Body.Version = d.Version
		return out, nil
	})
}

// CheckDB pings the database with a short timeout.
func CheckDB(ctx context.Context, db Pinger) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return db.Ping(ctx)
}
