package pgstore_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/db"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/pgstore"
)

func TestPGStoreLiveIntegration(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("FLOW_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("FLOW_TEST_DATABASE_URL not set; skipping live PostgreSQL store integration test")
	}

	ctx := context.Background()
	pool, err := db.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPool: %v", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	st := pgstore.New(pool)
	if err := st.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	cfg := config.Config{
		PublicURL:          "http://localhost:8080",
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("pg-integration-test-secret-32byte"),
	}
	svc := service.New(st, cfg, nil)
	if _, err := svc.GetSetupStatus(ctx); err != nil {
		t.Fatalf("GetSetupStatus: %v", err)
	}
}
