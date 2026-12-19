package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

func TestHealthcheckURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "http://127.0.0.1:8080/api/v1/health"},
		{":8080", "http://127.0.0.1:8080/api/v1/health"},
		{"0.0.0.0:8080", "http://127.0.0.1:8080/api/v1/health"},
		{"[::]:8080", "http://127.0.0.1:8080/api/v1/health"},
		{"127.0.0.1:9090", "http://127.0.0.1:9090/api/v1/health"},
		{"localhost:3000", "http://localhost:3000/api/v1/health"},
	}
	for _, tc := range tests {
		if got := healthcheckURL(tc.in); got != tc.want {
			t.Errorf("healthcheckURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCLIExportAndImportHelpers(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("cli-backup-test-secret-32-bytes!"),
	}
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	srcSvc := service.New(memstore.New(), cfg, nil)
	if _, err := srcSvc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Root Admin",
		Password:        "RootPass123!",
		DefaultTimezone: "Asia/Shanghai",
	}, meta); err != nil {
		t.Fatalf("init src: %v", err)
	}

	// 1. Export full backup to file via --out
	outFile := filepath.Join(t.TempDir(), "backup.json")
	var stderr bytes.Buffer
	if err := executeExport(ctx, srcSvc, "full", outFile, &bytes.Buffer{}, &stderr); err != nil {
		t.Fatalf("executeExport to file: %v", err)
	}
	if !strings.Contains(stderr.String(), "exported full backup") {
		t.Fatalf("unexpected export stderr: %q", stderr.String())
	}
	info, err := os.Stat(outFile)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions on backup file, got %v err=%v", info.Mode().Perm(), err)
	}

	// 2. Export redacted backup to stdout
	var redactedBuf bytes.Buffer
	if err := executeExport(ctx, srcSvc, "redacted", "", &redactedBuf, &bytes.Buffer{}); err != nil {
		t.Fatalf("executeExport redacted to stdout: %v", err)
	}
	if strings.Contains(redactedBuf.String(), "$argon2id$") {
		t.Fatalf("redacted stdout export leaked password hash")
	}

	// 3. Import full backup into fresh empty instance via --in
	dstSvc := service.New(memstore.New(), cfg, nil)
	stderr.Reset()
	if err := executeImport(ctx, dstSvc, outFile, false, nil, &stderr); err != nil {
		t.Fatalf("executeImport fresh instance: %v", err)
	}
	if !strings.Contains(stderr.String(), "restored flow backup v1") {
		t.Fatalf("unexpected import stderr: %q", stderr.String())
	}
	// Verify original password still works after CLI import!
	if _, _, err := dstSvc.LoginLocal(ctx, "root", "RootPass123!", meta); err != nil {
		t.Fatalf("login on restored instance failed: %v", err)
	}

	// 4. Import into already-initialized instance WITHOUT --force MUST fail!
	if err := executeImport(ctx, dstSvc, outFile, false, nil, &bytes.Buffer{}); err == nil {
		t.Fatalf("expected error importing into initialized instance without --force")
	}

	// 5. Import into already-initialized instance WITH --force via stdin succeeds!
	rawBytes, _ := os.ReadFile(outFile)
	if err := executeImport(ctx, dstSvc, "", true, bytes.NewReader(rawBytes), &bytes.Buffer{}); err != nil {
		t.Fatalf("expected --force import from stdin to succeed, got: %v", err)
	}

	// 6. Redacted import MUST fail even with --force!
	if err := executeImport(ctx, dstSvc, "", true, bytes.NewReader(redactedBuf.Bytes()), &bytes.Buffer{}); err == nil {
		t.Fatalf("expected redacted backup import to fail even with --force")
	}
}
