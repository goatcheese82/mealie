// Package api defines the HTTP API operations.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Pinger reports whether the database answers.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps holds what the operations need.
type Deps struct {
	DB      Pinger
	Version string
}

// Config returns the Huma configuration for the Mealie API.
func Config(version string) huma.Config {
	cfg := huma.DefaultConfig("Mealie API", version)
	cfg.OpenAPIPath = "/api/openapi"
	cfg.DocsPath = "/api/docs"
	cfg.SchemasPath = "/api/schemas"
	cfg.Info.Description = "API for the Mealie recipe manager."
	return cfg
}

// Register adds every operation to the API.
func Register(a huma.API, d Deps) {
	registerHealth(a, d)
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
