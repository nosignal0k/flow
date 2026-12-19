//go:build !embed_web

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nosignal0k/flow/internal/webui"
)

func TestLoadEmbeddedWebFSStub(t *testing.T) {
	webFS, err := loadEmbeddedWebFS()
	if err != nil {
		t.Fatalf("loadEmbeddedWebFS() unexpected error: %v", err)
	}
	if webFS != nil {
		t.Fatalf("expected nil fs.FS when built without -tags embed_web, got %T", webFS)
	}

	h := webui.NewHandler(webFS)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/api/docs") {
		t.Fatalf("unexpected fallback response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
