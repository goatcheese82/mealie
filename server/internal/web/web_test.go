package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":              {Data: []byte("<html>app</html>")},
		"favicon.png":             {Data: []byte("png")},
		"_app/immutable/entry.js": {Data: []byte("js")},
	}
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestServesFile(t *testing.T) {
	rec := get(t, newHandler(testFS()), http.MethodGet, "/favicon.png")
	if rec.Code != http.StatusOK || rec.Body.String() != "png" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestImmutableAssetsAreCached(t *testing.T) {
	rec := get(t, newHandler(testFS()), http.MethodGet, "/_app/immutable/entry.js")
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestClientRouteGetsIndex(t *testing.T) {
	for _, target := range []string{"/", "/recipes/pancakes", "/g/home/shopping-lists"} {
		rec := get(t, newHandler(testFS()), http.MethodGet, target)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "app") {
			t.Errorf("%s: got %d %q", target, rec.Code, rec.Body.String())
		}
	}
}

func TestMissingAssetIs404(t *testing.T) {
	rec := get(t, newHandler(testFS()), http.MethodGet, "/missing.js")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPostNotAllowed(t *testing.T) {
	rec := get(t, newHandler(testFS()), http.MethodPost, "/")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestNoBuildMessage(t *testing.T) {
	rec := get(t, newHandler(fstest.MapFS{}), http.MethodGet, "/")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "not built") {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
