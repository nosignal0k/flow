package webui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestNilSafeHandler(t *testing.T) {
	h := NewHandler(nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/docs") {
		t.Fatalf("unexpected nil fallback response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSPAHandlerServingAndFallback(t *testing.T) {
	memFS := fstest.MapFS{
		"index.html":        {Data: []byte("<html>SPA</html>")},
		"assets/app-123.js": {Data: []byte("console.log('ok')")},
	}
	h := NewHandler(memFS)

	// Static hashed asset gets immutable cache
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app-123.js", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("unexpected asset response: code=%d cc=%s", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// Client-side SPA route falls back to index.html with no-cache
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/invite/flow_inv_abc", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "<html>SPA</html>" {
		t.Fatalf("expected SPA fallback, got code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("expected no-cache on index.html, got %s", rec.Header().Get("Cache-Control"))
	}

	// Missing asset file returns 404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing static file, got %d", rec.Code)
	}
}
