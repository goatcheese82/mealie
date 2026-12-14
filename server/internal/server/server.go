// Package server wires the HTTP routes on a standard library ServeMux.
package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/goatcheese82/mealie/server/internal/api"
)

// New returns the root handler: GET /health, the API under /api, and the web
// UI for every other path.
func New(log *slog.Logger, deps api.Deps, ui http.Handler) http.Handler {
	mux := http.NewServeMux()

	humaAPI := humago.New(mux, api.Config(deps.Version))
	api.Register(humaAPI, deps)

	mux.HandleFunc("GET /health", health(log, deps))
	mux.HandleFunc("/api/", apiNotFound)
	mux.Handle("/", ui)

	// Browsers send Sec-Fetch-Site or Origin. Cross-site POST, PUT, PATCH and
	// DELETE requests get 403, so a session cookie cannot be used for CSRF.
	// Scripts with an API token send neither header and pass.
	csrf := http.NewCrossOriginProtection()
	return recoverer(log, requestLogger(log, csrf.Handler(mux)))
}

// OpenAPI returns the API description without a running server or database.
func OpenAPI(version string) *huma.OpenAPI {
	a := humago.New(http.NewServeMux(), api.Config(version))
	api.Register(a, api.Deps{Version: version})
	return a.OpenAPI()
}

// health is the plain health check that Docker and Dockhand call.
func health(log *slog.Logger, deps api.Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := api.CheckDB(r.Context(), deps.DB); err != nil {
			log.Error("health check failed", "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable", "error": "database unavailable"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "version": deps.Version})
	}
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`{"title":"Not Found","status":404,"detail":"no API route matches this path"}`))
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// requestLogger logs every request. A 5xx response logs at error level.
func requestLogger(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if sw.status == 0 {
			sw.status = http.StatusOK
		}
		log.LogAttrs(r.Context(), levelFor(sw.status), "request",
			slog.String("method", r.Method),
			slog.String("path", logPath(r.URL.Path)),
			slog.Int("status", sw.status),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

// logPath is the path of a request as the log has it. The token of a
// calendar feed is a secret, so it does not go in the log.
func logPath(path string) string {
	rest, ok := strings.CutPrefix(path, api.FeedPath)
	if !ok {
		return path
	}
	_, file, _ := strings.Cut(rest, "/")
	return api.FeedPath + "(token)/" + file
}

// recoverer turns a panic into a logged 500.
func recoverer(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				log.Error("panic", "value", v, "path", logPath(r.URL.Path), "stack", string(debug.Stack()))
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func levelFor(status int) slog.Level {
	switch {
	case status == api.StatusClientClosed:
		// The browser went to another page. Nothing is wrong.
		return slog.LevelDebug
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelDebug
	}
}
