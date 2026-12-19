package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/version"
)

type BackupSummaryResult struct {
	Format        string
	FormatVersion int
	AppVersion    string
	Counts        backup.Counts
}

type BackupExportResult struct {
	Filename string
	Envelope backup.Envelope
	RawJSON  []byte
}

type BackupRestoreResult struct {
	Restored      bool
	FormatVersion int
	ExportedAt    time.Time
	Counts        backup.Counts
}

// GetBackupSummary returns live record counts and current backup format metadata (Global Admin only).
func (s *Service) GetBackupSummary(ctx context.Context, p Principal) (BackupSummaryResult, error) {
	if !p.Account.IsActive() {
		return BackupSummaryResult{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}
	if !p.Account.IsGlobalAdmin {
		return BackupSummaryResult{}, newErr(http.StatusForbidden, CodeForbidden, "global admin required")
	}
	counts, err := s.store.GetBackupSummary(ctx)
	if err != nil {
		return BackupSummaryResult{}, mapStoreErr(err, "not found", "conflict")
	}
	return BackupSummaryResult{
		Format:        backup.FormatIdentifier,
		FormatVersion: backup.CurrentFormatVersion,
		AppVersion:    version.Version,
		Counts:        counts,
	}, nil
}

// ExportBackup exports a readable UTF-8 JSON backup (Global Admin only).
// When mode == "full" and the caller has a local password, currentPassword is verified via Argon2id.
func (s *Service) ExportBackup(ctx context.Context, p Principal, rawMode, currentPassword string, meta RequestMeta) (BackupExportResult, error) {
	if !p.Account.IsActive() {
		return BackupExportResult{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}
	if !p.Account.IsGlobalAdmin {
		return BackupExportResult{}, newErr(http.StatusForbidden, CodeForbidden, "global admin required")
	}

	mode := backup.Mode(strings.TrimSpace(rawMode))
	if mode == "" {
		mode = backup.ModeFull
	}
	if !mode.Valid() {
		return BackupExportResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "mode must be full or redacted")
	}

	if mode == backup.ModeFull && p.Account.HasPassword() {
		if currentPassword == "" {
			s.audit(ctx, &p.Account.ID, "backup.export_failed", "backup", string(mode), meta, map[string]any{"reason": "password_required"})
			return BackupExportResult{}, newErr(http.StatusUnauthorized, CodeInvalidCredentials, "current_password is required for full backup export")
		}
		ok, err := auth.VerifyPassword(currentPassword, *p.Account.PasswordHash)
		if err != nil || !ok {
			s.audit(ctx, &p.Account.ID, "backup.export_failed", "backup", string(mode), meta, map[string]any{"reason": "wrong_password"})
			return BackupExportResult{}, newErr(http.StatusUnauthorized, CodeInvalidCredentials, "invalid current_password")
		}
	}

	data, err := s.store.ExportSnapshot(ctx)
	if err != nil {
		return BackupExportResult{}, mapStoreErr(err, "not found", "conflict")
	}
	now := s.now()
	env, raw, err := backup.BuildBackup(data, mode, version.Version, now)
	if err != nil {
		return BackupExportResult{}, mapBackupErr(err)
	}

	filename := fmt.Sprintf("flow-backup-%s-%s.json", mode, now.UTC().Format("20060102-150405"))
	s.audit(ctx, &p.Account.ID, "backup.exported", "backup", string(mode), meta, map[string]any{
		"mode":            string(mode),
		"format_version":  env.FormatVersion,
		"checksum_sha256": env.ChecksumSHA256,
		"counts":          env.Counts,
	})
	return BackupExportResult{
		Filename: filename,
		Envelope: env,
		RawJSON:  raw,
	}, nil
}

// ExportBackupCLI exports a readable UTF-8 JSON backup directly from the CLI without an HTTP principal.
func (s *Service) ExportBackupCLI(ctx context.Context, rawMode string) (BackupExportResult, error) {
	mode := backup.Mode(strings.TrimSpace(rawMode))
	if mode == "" {
		mode = backup.ModeFull
	}
	if !mode.Valid() {
		return BackupExportResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "mode must be full or redacted")
	}
	data, err := s.store.ExportSnapshot(ctx)
	if err != nil {
		return BackupExportResult{}, mapStoreErr(err, "not found", "conflict")
	}
	now := s.now()
	env, raw, err := backup.BuildBackup(data, mode, version.Version, now)
	if err != nil {
		return BackupExportResult{}, mapBackupErr(err)
	}
	filename := fmt.Sprintf("flow-backup-%s-%s.json", mode, now.UTC().Format("20060102-150405"))
	s.audit(ctx, nil, "backup.exported", "backup", string(mode), RequestMeta{UserAgent: "flow-cli"}, map[string]any{
		"source":          "cli",
		"mode":            string(mode),
		"format_version":  env.FormatVersion,
		"checksum_sha256": env.ChecksumSHA256,
		"counts":          env.Counts,
	})
	return BackupExportResult{
		Filename: filename,
		Envelope: env,
		RawJSON:  raw,
	}, nil
}

// RestoreFromBackup validates, upgrades, and atomically restores an instance from a full UTF-8 JSON backup.
// When force == false (Web setup endpoint & default CLI), strictly fails with 409 INSTANCE_ALREADY_INITIALIZED if already initialized.
func (s *Service) RestoreFromBackup(ctx context.Context, rawJSON []byte, force bool, meta RequestMeta) (BackupRestoreResult, error) {
	if len(rawJSON) > backup.MaxBackupBytes {
		return BackupRestoreResult{}, newErr(http.StatusRequestEntityTooLarge, CodeBackupTooLarge, "backup payload exceeds 64 MiB limit")
	}

	// Fast init-only guard before parsing untrusted JSON when !force (RestoreSnapshot also enforces under FOR UPDATE lock).
	if !force {
		settings, err := s.store.GetInstanceSettings(ctx)
		if err != nil {
			return BackupRestoreResult{}, mapStoreErr(err, "settings not found", "conflict")
		}
		if settings.InitializedAt != nil {
			return BackupRestoreResult{}, newErr(http.StatusConflict, CodeInstanceAlreadyInitialized, "instance is already initialized")
		}
	}

	parsed, err := backup.ParseAndValidateForRestore(rawJSON)
	if err != nil {
		return BackupRestoreResult{}, mapBackupErr(err)
	}

	if err := s.store.RestoreSnapshot(ctx, parsed.Data, force); err != nil {
		return BackupRestoreResult{}, mapStoreErr(err, "not found", "conflict")
	}

	s.audit(ctx, nil, "backup.restored", "backup", fmt.Sprintf("v%d", parsed.FormatVersion), meta, map[string]any{
		"format_version": parsed.FormatVersion,
		"exported_at":    parsed.ExportedAt.UTC().Format(time.RFC3339),
		"force":          force,
		"counts":         parsed.Counts,
	})
	return BackupRestoreResult{
		Restored:      true,
		FormatVersion: parsed.FormatVersion,
		ExportedAt:    parsed.ExportedAt,
		Counts:        parsed.Counts,
	}, nil
}
