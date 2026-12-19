//go:build embed_web

package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/httpapi"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

func TestLoadEmbeddedWebFSAndSPAServing(t *testing.T) {
	webFS, err := loadEmbeddedWebFS()
	if err != nil {
		t.Fatalf("loadEmbeddedWebFS() unexpected error: %v", err)
	}
	if webFS == nil {
		t.Fatal("expected non-nil embedded web fs.FS with -tags embed_web")
	}

	indexBytes, err := fs.ReadFile(webFS, "index.html")
	if err != nil {
		t.Fatalf("expected index.html in embedded web dist: %v", err)
	}
	if !strings.Contains(string(indexBytes), `<div id="root">`) {
		t.Fatalf("unexpected index.html content: %s", string(indexBytes))
	}

	cfg := config.Config{
		PublicURL:          "http://localhost:8080",
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("embed-web-test-secret-key-32-byt"),
	}
	svc := service.New(memstore.New(), cfg, auth.NewOAuthManager(cfg))
	srv := httpapi.NewServer(svc, cfg, webFS)

	// Root serves embedded SPA index.html with no-cache
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("expected embedded SPA on /, got code=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-cache") {
		t.Fatalf("expected no-cache Cache-Control on /, got %q", rec.Header().Get("Cache-Control"))
	}

	// Client-side SPA route falls back to embedded index.html
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/settings", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `<div id="root">`) {
		t.Fatalf("expected SPA fallback on /settings, got code=%d", rec.Code)
	}

	// API health endpoint continues to serve JSON rather than SPA fallback
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("expected API health response, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// Unknown /api/* route returns 404 JSON instead of SPA fallback
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/does-not-exist", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Fatalf("expected 404 JSON on unknown API route, got code=%d ct=%q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
