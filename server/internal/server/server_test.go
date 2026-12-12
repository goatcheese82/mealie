package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/api"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

var ui = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ui")) })

func newTestHandler(dbErr error) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(log, api.Deps{DB: fakeDB{err: dbErr}, Version: "test"}, ui)
}

func do(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHealthOK(t *testing.T) {
	rec := do(newTestHandler(nil), "/api/v1/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var body struct{ Status, Version string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" || body.Version != "test" {
		t.Fatalf("body %+v", body)
	}
}

func TestHealthDatabaseDown(t *testing.T) {
	rec := do(newTestHandler(errors.New("down")), "/api/v1/health")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestRootHealth(t *testing.T) {
	if rec := do(newTestHandler(nil), "/health"); rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if rec := do(newTestHandler(errors.New("down")), "/health"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestPanicIs500(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	boom := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })
	h := New(log, api.Deps{DB: fakeDB{}, Version: "test"}, boom)
	if rec := do(h, "/anything"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestUnknownAPIPathIsProblem404(t *testing.T) {
	rec := do(newTestHandler(nil), "/api/v1/nothing")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestOtherPathsGoToUI(t *testing.T) {
	rec := do(newTestHandler(nil), "/recipes/pancakes")
	if rec.Body.String() != "ui" {
		t.Fatalf("got %q", rec.Body.String())
	}
}

func TestOpenAPIServed(t *testing.T) {
	rec := do(newTestHandler(nil), "/api/openapi.json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestOpenAPIHasHealth(t *testing.T) {
	spec := OpenAPI("x")
	if spec.Paths["/api/v1/health"] == nil {
		t.Fatal("health path missing from spec")
	}
}
