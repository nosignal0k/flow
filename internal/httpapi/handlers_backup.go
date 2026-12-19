package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nosignal0k/flow/internal/backup"
)

type BackupCountsDTO struct {
	Accounts        int `json:"accounts"`
	Teams           int `json:"teams"`
	Projects        int `json:"projects"`
	Tasks           int `json:"tasks"`
	SessionMessages int `json:"session_messages"`
	InboxItems      int `json:"inbox_items"`
	Webhooks        int `json:"webhooks"`
}

func toBackupCountsDTO(c backup.Counts) BackupCountsDTO {
	return BackupCountsDTO{
		Accounts:        c.Accounts,
		Teams:           c.Teams,
		Projects:        c.Projects,
		Tasks:           c.Tasks,
		SessionMessages: c.SessionMessages,
		InboxItems:      c.InboxItems,
		Webhooks:        c.Webhooks,
	}
}

type BackupSummaryResponse struct {
	Body struct {
		Format        string          `json:"format"`
		FormatVersion int             `json:"format_version"`
		AppVersion    string          `json:"app_version"`
		Counts        BackupCountsDTO `json:"counts"`
	}
}

type BackupExportRequest struct {
	Body struct {
		Mode            string `json:"mode,omitempty" enum:"full,redacted"`
		CurrentPassword string `json:"current_password,omitempty"`
	}
}

type SetupRestoreRequest struct {
	RawBody []byte
}

type SetupRestoreResponse struct {
	Body struct {
		Restored      bool            `json:"restored"`
		FormatVersion int             `json:"format_version"`
		ExportedAt    string          `json:"exported_at"`
		Counts        BackupCountsDTO `json:"counts"`
	}
}

func (s *Server) registerBackupRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID: "get-backup-summary",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/backup/summary",
		Summary:     "Get live instance record counts and backup format metadata (Global Admin only)",
		Tags:        []string{"Backup"},
	}, func(ctx context.Context, _ *struct{}) (*BackupSummaryResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		res, err := s.svc.GetBackupSummary(ctx, p)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &BackupSummaryResponse{}
		resp.Body.Format = res.Format
		resp.Body.FormatVersion = res.FormatVersion
		resp.Body.AppVersion = res.AppVersion
		resp.Body.Counts = toBackupCountsDTO(res.Counts)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "export-backup",
		Method:      http.MethodPost,
		Path:        "/api/v1/admin/backup/export",
		Summary:     "Export readable UTF-8 JSON backup (full or redacted; Global Admin only)",
		Tags:        []string{"Backup"},
	}, func(ctx context.Context, in *BackupExportRequest) (*huma.StreamResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		res, err := s.svc.ExportBackup(ctx, p, in.Body.Mode, in.Body.CurrentPassword, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		return &huma.StreamResponse{
			Body: func(hctx huma.Context) {
				hctx.SetHeader("Content-Type", "application/json; charset=utf-8")
				hctx.SetHeader("Content-Disposition", `attachment; filename="`+res.Filename+`"`)
				hctx.SetHeader("Cache-Control", "no-store")
				hctx.SetStatus(http.StatusOK)
				_, _ = hctx.BodyWriter().Write(res.RawJSON)
			},
		}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:  "post-setup-restore",
		Method:       http.MethodPost,
		Path:         "/api/v1/setup/restore",
		MaxBodyBytes: backup.MaxBackupBytes + 1024,
		Summary:      "Atomically restore an uninitialized instance from a full UTF-8 JSON backup",
		Tags:         []string{"Setup", "Backup"},
	}, func(ctx context.Context, in *SetupRestoreRequest) (*SetupRestoreResponse, error) {
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		res, err := s.svc.RestoreFromBackup(ctx, in.RawBody, false, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &SetupRestoreResponse{}
		resp.Body.Restored = res.Restored
		resp.Body.FormatVersion = res.FormatVersion
		resp.Body.ExportedAt = res.ExportedAt.UTC().Format(time.RFC3339)
		resp.Body.Counts = toBackupCountsDTO(res.Counts)
		return resp, nil
	})
}
