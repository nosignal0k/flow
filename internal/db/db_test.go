package db

import (
	"context"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/nosignal0k/flow/migrations"
)

func TestEmbeddedMigrationsContainAllRequiredSchemaObjects(t *testing.T) {
	data, err := fs.ReadFile(migrations.FS, "00001_initial_schema.sql")
	if err != nil {
		t.Fatalf("read embedded migration: %v", err)
	}
	sql := string(data)

	required := []string{
		"CREATE EXTENSION IF NOT EXISTS pg_trgm",
		"CREATE TABLE instance_settings",
		"CREATE TABLE accounts",
		"CREATE TABLE oauth_identities",
		"CREATE TABLE invite_links",
		"CREATE TABLE web_sessions",
		"CREATE TABLE api_tokens",
		"CREATE TABLE teams",
		"CREATE TABLE team_members",
		"CREATE TABLE projects",
		"CREATE TABLE project_members",
		"CREATE TABLE tasks",
		"CREATE TABLE task_checklist_items",
		"CREATE TABLE task_members",
		"CREATE TABLE task_pause_intervals",
		"CREATE TABLE session_messages",
		"CREATE TABLE inbox_items",
		"CREATE TABLE webhooks",
		"CREATE TABLE webhook_deliveries",
		"CREATE TABLE security_audit_logs",
		"idx_accounts_username_lower",
		"idx_accounts_email_lower",
		"idx_tasks_title_trgm",
		"idx_inbox_pending_recipient",
		"idx_webhook_deliveries_due",
	}
	for _, needle := range required {
		if !strings.Contains(sql, needle) {
			t.Errorf("migration SQL missing required definition: %s", needle)
		}
	}
}

func TestLivePostgresMigrations(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("FLOW_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("FLOW_TEST_DATABASE_URL not set; skipping live PostgreSQL migration test")
	}

	ctx := context.Background()
	pool, err := OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPool failed: %v", err)
	}
	defer pool.Close()

	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	// Running migrations twice must be idempotent
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("idempotent Migrate failed: %v", err)
	}
}
