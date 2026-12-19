package pgstore

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

// PGStore implements store.Store backed by PostgreSQL 16 via pgxpool.
type PGStore struct {
	pool *pgxpool.Pool
}

// New constructs a PGStore around an open pgxpool.Pool.
func New(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

func (s *PGStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return store.ErrNotFound
	}
	if isUniqueViolation(err) {
		return store.ErrConflict
	}
	return err
}

// --- Instance Settings & Setup ---

func (s *PGStore) GetInstanceSettings(ctx context.Context) (model.InstanceSettings, error) {
	var out model.InstanceSettings
	err := s.pool.QueryRow(ctx, `
		SELECT id, initialized_at, default_timezone, backup_format_ver
		FROM instance_settings WHERE id = 1
	`).Scan(&out.ID, &out.InitializedAt, &out.DefaultTimezone, &out.BackupFormatVer)
	if err != nil {
		return model.InstanceSettings{}, mapErr(err)
	}
	return out, nil
}

func (s *PGStore) InitializeInstance(ctx context.Context, admin model.Account, defaultTZ string, initializedAt time.Time) (model.Account, model.InstanceSettings, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Account{}, model.InstanceSettings{}, err
	}
	defer tx.Rollback(ctx)

	// Ensure singleton row exists and lock it FOR UPDATE to prevent concurrent init race.
	if _, err := tx.Exec(ctx, `INSERT INTO instance_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return model.Account{}, model.InstanceSettings{}, err
	}
	var settings model.InstanceSettings
	if err := tx.QueryRow(ctx, `
		SELECT id, initialized_at, default_timezone, backup_format_ver
		FROM instance_settings WHERE id = 1 FOR UPDATE
	`).Scan(&settings.ID, &settings.InitializedAt, &settings.DefaultTimezone, &settings.BackupFormatVer); err != nil {
		return model.Account{}, model.InstanceSettings{}, mapErr(err)
	}
	if settings.InitializedAt != nil {
		return model.Account{}, model.InstanceSettings{}, store.ErrAlreadyInitialized
	}

	if err := insertAccountTx(ctx, tx, admin); err != nil {
		return model.Account{}, model.InstanceSettings{}, err
	}

	if err := tx.QueryRow(ctx, `
		UPDATE instance_settings
		SET initialized_at = $1, default_timezone = $2
		WHERE id = 1
		RETURNING id, initialized_at, default_timezone, backup_format_ver
	`, initializedAt, defaultTZ).Scan(&settings.ID, &settings.InitializedAt, &settings.DefaultTimezone, &settings.BackupFormatVer); err != nil {
		return model.Account{}, model.InstanceSettings{}, mapErr(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Account{}, model.InstanceSettings{}, err
	}
	return admin, settings, nil
}

// --- Accounts ---

func scanAccount(row pgx.Row) (model.Account, error) {
	var a model.Account
	err := row.Scan(
		&a.ID, &a.Kind, &a.Username, &a.DisplayName, &a.Email, &a.PasswordHash,
		&a.IsGlobalAdmin, &a.AgentOwnerID, &a.Status, &a.Locale, &a.Theme,
		&a.CreatedAt, &a.DisabledAt,
	)
	if err != nil {
		return model.Account{}, mapErr(err)
	}
	return a, nil
}

func insertAccountTx(ctx context.Context, tx pgx.Tx, a model.Account) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO accounts (
			id, kind, username, display_name, email, password_hash,
			is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
	`, a.ID, a.Kind, a.Username, a.DisplayName, a.Email, a.PasswordHash,
		a.IsGlobalAdmin, a.AgentOwnerID, a.Status, a.Locale, a.Theme, a.CreatedAt, a.DisabledAt)
	return mapErr(err)
}

func (s *PGStore) GetAccountByID(ctx context.Context, id uuid.UUID) (model.Account, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, kind, username, display_name, email, password_hash,
		       is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
		FROM accounts WHERE id = $1
	`, id)
	return scanAccount(row)
}

func (s *PGStore) GetAccountByIdentifier(ctx context.Context, identifier string) (model.Account, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, kind, username, display_name, email, password_hash,
		       is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
		FROM accounts
		WHERE LOWER(username) = LOWER($1) OR (email IS NOT NULL AND LOWER(email) = LOWER($1))
		LIMIT 1
	`, identifier)
	return scanAccount(row)
}

func (s *PGStore) ListAccounts(ctx context.Context, filter store.AccountFilter) ([]model.Account, error) {
	var conds []string
	var args []any
	argIdx := 1

	if filter.RestrictID {
		if len(filter.OnlyIDs) == 0 {
			return []model.Account{}, nil
		}
		conds = append(conds, fmt.Sprintf("id = ANY($%d)", argIdx))
		args = append(args, filter.OnlyIDs)
		argIdx++
	}
	if filter.Kind != nil {
		conds = append(conds, fmt.Sprintf("kind = $%d", argIdx))
		args = append(args, *filter.Kind)
		argIdx++
	}
	if filter.Status != nil {
		conds = append(conds, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, *filter.Status)
		argIdx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		conds = append(conds, fmt.Sprintf("(username ILIKE $%d OR display_name ILIKE $%d)", argIdx, argIdx))
		args = append(args, "%"+q+"%")
		argIdx++
	}

	query := `
		SELECT id, kind, username, display_name, email, password_hash,
		       is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
		FROM accounts`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY created_at ASC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Account, 0)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateAccountProfile(ctx context.Context, id uuid.UUID, displayName *string, locale *model.Locale, theme *model.Theme) (model.Account, error) {
	row := s.pool.QueryRow(ctx, `
		UPDATE accounts
		SET display_name = COALESCE($2, display_name),
		    locale       = COALESCE($3, locale),
		    theme        = COALESCE($4, theme)
		WHERE id = $1
		RETURNING id, kind, username, display_name, email, password_hash,
		          is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
	`, id, displayName, locale, theme)
	return scanAccount(row)
}

func (s *PGStore) UpdateAccountPassword(ctx context.Context, id uuid.UUID, passwordHash string, keepSessionID *uuid.UUID, now time.Time) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `UPDATE accounts SET password_hash = $2 WHERE id = $1`, id, passwordHash)
	if err != nil {
		return mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}

	if keepSessionID != nil {
		_, err = tx.Exec(ctx, `
			UPDATE web_sessions SET revoked_at = $3
			WHERE account_id = $1 AND id <> $2 AND revoked_at IS NULL
		`, id, *keepSessionID, now)
	} else {
		_, err = tx.Exec(ctx, `
			UPDATE web_sessions SET revoked_at = $2
			WHERE account_id = $1 AND revoked_at IS NULL
		`, id, now)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) SetAccountStatus(ctx context.Context, id uuid.UUID, status model.AccountStatus, now time.Time) (model.Account, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Account{}, err
	}
	defer tx.Rollback(ctx)

	var disabledAt *time.Time
	if status == model.AccountStatusDisabled {
		disabledAt = &now
	}
	row := tx.QueryRow(ctx, `
		UPDATE accounts
		SET status = $2, disabled_at = $3
		WHERE id = $1
		RETURNING id, kind, username, display_name, email, password_hash,
		          is_global_admin, agent_owner_id, status, locale, theme, created_at, disabled_at
	`, id, status, disabledAt)
	acc, err := scanAccount(row)
	if err != nil {
		return model.Account{}, err
	}

	if status == model.AccountStatusDisabled {
		if _, err := tx.Exec(ctx, `
			UPDATE web_sessions SET revoked_at = $2
			WHERE account_id = $1 AND revoked_at IS NULL
		`, id, now); err != nil {
			return model.Account{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE api_tokens SET revoked_at = $2
			WHERE account_id = $1 AND revoked_at IS NULL
		`, id, now); err != nil {
			return model.Account{}, err
		}
		if err := offboardAccountFromProjectsTx(ctx, tx, id, nil, now); err != nil {
			return model.Account{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inbox_items
			SET status = 'expired', status_reason = 'member_removed', resolved_at = $2
			WHERE recipient_id = $1 AND status = 'pending'
		`, id, now); err != nil {
			return model.Account{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Account{}, err
	}
	return acc, nil
}

func (s *PGStore) AccountHoldsActiveAdminRole(ctx context.Context, accountID uuid.UUID) (bool, error) {
	var holds bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM teams WHERE admin_account_id = $1 AND archived_at IS NULL
			UNION ALL
			SELECT 1 FROM projects WHERE admin_account_id = $1 AND archived_at IS NULL
		)
	`, accountID).Scan(&holds)
	return holds, err
}

func (s *PGStore) ListAdminScope(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, []uuid.UUID, error) {
	teamIDs := make([]uuid.UUID, 0)
	tRows, err := s.pool.Query(ctx, `SELECT id FROM teams WHERE admin_account_id = $1 AND archived_at IS NULL ORDER BY created_at`, accountID)
	if err != nil {
		return nil, nil, err
	}
	defer tRows.Close()
	for tRows.Next() {
		var id uuid.UUID
		if err := tRows.Scan(&id); err != nil {
			return nil, nil, err
		}
		teamIDs = append(teamIDs, id)
	}
	if err := tRows.Err(); err != nil {
		return nil, nil, err
	}

	projectIDs := make([]uuid.UUID, 0)
	pRows, err := s.pool.Query(ctx, `SELECT id FROM projects WHERE admin_account_id = $1 AND archived_at IS NULL ORDER BY created_at`, accountID)
	if err != nil {
		return nil, nil, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var id uuid.UUID
		if err := pRows.Scan(&id); err != nil {
			return nil, nil, err
		}
		projectIDs = append(projectIDs, id)
	}
	return teamIDs, projectIDs, pRows.Err()
}

func (s *PGStore) ListVisibleAccountIDsForMember(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT id FROM (
			SELECT $1::uuid AS id
			UNION
			SELECT id FROM accounts WHERE agent_owner_id = $1
			UNION
			SELECT tm2.account_id AS id
			FROM team_members tm1
			JOIN team_members tm2 ON tm1.team_id = tm2.team_id
			WHERE tm1.account_id = $1
		) visible
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *PGStore) IsAnyTeamAdmin(ctx context.Context, accountID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM teams WHERE admin_account_id = $1 AND archived_at IS NULL)
	`, accountID).Scan(&ok)
	return ok, err
}

// --- Web Sessions ---

func (s *PGStore) CreateWebSession(ctx context.Context, sess model.WebSession) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO web_sessions (id, account_id, token_hash, user_agent, expires_at, revoked_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, sess.ID, sess.AccountID, sess.TokenHash, sess.UserAgent, sess.ExpiresAt, sess.RevokedAt, sess.CreatedAt)
	return mapErr(err)
}

func (s *PGStore) GetActiveWebSessionByHash(ctx context.Context, tokenHash string, now time.Time) (model.WebSession, model.Account, error) {
	var sess model.WebSession
	var acc model.Account
	err := s.pool.QueryRow(ctx, `
		SELECT s.id, s.account_id, s.token_hash, s.user_agent, s.expires_at, s.revoked_at, s.created_at,
		       a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
		       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at
		FROM web_sessions s
		JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > $2
		  AND a.status = 'active'
	`, tokenHash, now).Scan(
		&sess.ID, &sess.AccountID, &sess.TokenHash, &sess.UserAgent, &sess.ExpiresAt, &sess.RevokedAt, &sess.CreatedAt,
		&acc.ID, &acc.Kind, &acc.Username, &acc.DisplayName, &acc.Email, &acc.PasswordHash,
		&acc.IsGlobalAdmin, &acc.AgentOwnerID, &acc.Status, &acc.Locale, &acc.Theme, &acc.CreatedAt, &acc.DisabledAt,
	)
	if err != nil {
		return model.WebSession{}, model.Account{}, mapErr(err)
	}
	return sess, acc, nil
}

func (s *PGStore) RevokeWebSession(ctx context.Context, sessionID uuid.UUID, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE web_sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL
	`, sessionID, now)
	return err
}

func (s *PGStore) RevokeAllWebSessionsForAccount(ctx context.Context, accountID uuid.UUID, now time.Time) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE web_sessions SET revoked_at = $2 WHERE account_id = $1 AND revoked_at IS NULL
	`, accountID, now)
	return err
}

// --- API Tokens ---

func (s *PGStore) CreateAPIToken(ctx context.Context, tok model.APIToken) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO api_tokens (id, account_id, name, token_prefix, token_hash, expires_at, last_used_at, revoked_at, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, tok.ID, tok.AccountID, tok.Name, tok.TokenPrefix, tok.TokenHash, tok.ExpiresAt, tok.LastUsedAt, tok.RevokedAt, tok.CreatedBy, tok.CreatedAt)
	return mapErr(err)
}

func (s *PGStore) GetActiveAPITokenByHash(ctx context.Context, tokenHash string, now time.Time) (model.APIToken, model.Account, error) {
	var tok model.APIToken
	var acc model.Account
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.account_id, t.name, t.token_prefix, t.token_hash, t.expires_at, t.last_used_at, t.revoked_at, t.created_by, t.created_at,
		       a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
		       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at
		FROM api_tokens t
		JOIN accounts a ON a.id = t.account_id
		WHERE t.token_hash = $1
		  AND t.revoked_at IS NULL
		  AND (t.expires_at IS NULL OR t.expires_at > $2)
		  AND a.status = 'active'
	`, tokenHash, now).Scan(
		&tok.ID, &tok.AccountID, &tok.Name, &tok.TokenPrefix, &tok.TokenHash, &tok.ExpiresAt, &tok.LastUsedAt, &tok.RevokedAt, &tok.CreatedBy, &tok.CreatedAt,
		&acc.ID, &acc.Kind, &acc.Username, &acc.DisplayName, &acc.Email, &acc.PasswordHash,
		&acc.IsGlobalAdmin, &acc.AgentOwnerID, &acc.Status, &acc.Locale, &acc.Theme, &acc.CreatedAt, &acc.DisabledAt,
	)
	if err != nil {
		return model.APIToken{}, model.Account{}, mapErr(err)
	}
	_, _ = s.pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = $2 WHERE id = $1`, tok.ID, now)
	tok.LastUsedAt = &now
	return tok, acc, nil
}

func (s *PGStore) ListAPITokensByAccount(ctx context.Context, accountID uuid.UUID) ([]model.APIToken, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, name, token_prefix, token_hash, expires_at, last_used_at, revoked_at, created_by, created_at
		FROM api_tokens
		WHERE account_id = $1
		ORDER BY created_at DESC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.APIToken, 0)
	for rows.Next() {
		var t model.APIToken
		if err := rows.Scan(&t.ID, &t.AccountID, &t.Name, &t.TokenPrefix, &t.TokenHash, &t.ExpiresAt, &t.LastUsedAt, &t.RevokedAt, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) RevokeAPIToken(ctx context.Context, tokenID, accountID uuid.UUID, now time.Time) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE api_tokens SET revoked_at = $3
		WHERE id = $1 AND account_id = $2 AND revoked_at IS NULL
	`, tokenID, accountID, now)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- OAuth Identities ---

func (s *PGStore) GetOAuthIdentityByProviderSubject(ctx context.Context, provider model.OAuthProvider, subject string) (model.OAuthIdentity, model.Account, error) {
	var ident model.OAuthIdentity
	var acc model.Account
	err := s.pool.QueryRow(ctx, `
		SELECT o.id, o.account_id, o.provider, o.subject, o.provider_email, o.created_at,
		       a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
		       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at
		FROM oauth_identities o
		JOIN accounts a ON a.id = o.account_id
		WHERE o.provider = $1 AND o.subject = $2
	`, provider, subject).Scan(
		&ident.ID, &ident.AccountID, &ident.Provider, &ident.Subject, &ident.ProviderEmail, &ident.CreatedAt,
		&acc.ID, &acc.Kind, &acc.Username, &acc.DisplayName, &acc.Email, &acc.PasswordHash,
		&acc.IsGlobalAdmin, &acc.AgentOwnerID, &acc.Status, &acc.Locale, &acc.Theme, &acc.CreatedAt, &acc.DisabledAt,
	)
	if err != nil {
		return model.OAuthIdentity{}, model.Account{}, mapErr(err)
	}
	return ident, acc, nil
}

func (s *PGStore) ListOAuthIdentitiesByAccount(ctx context.Context, accountID uuid.UUID) ([]model.OAuthIdentity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, account_id, provider, subject, provider_email, created_at
		FROM oauth_identities
		WHERE account_id = $1
		ORDER BY created_at ASC
	`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.OAuthIdentity, 0)
	for rows.Next() {
		var o model.OAuthIdentity
		if err := rows.Scan(&o.ID, &o.AccountID, &o.Provider, &o.Subject, &o.ProviderEmail, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateOAuthIdentity(ctx context.Context, ident model.OAuthIdentity) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO oauth_identities (id, account_id, provider, subject, provider_email, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, ident.ID, ident.AccountID, ident.Provider, ident.Subject, ident.ProviderEmail, ident.CreatedAt)
	return mapErr(err)
}

func (s *PGStore) DeleteOAuthIdentity(ctx context.Context, id, accountID uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM oauth_identities WHERE id = $1 AND account_id = $2`, id, accountID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

// --- Invite Links ---

func (s *PGStore) CreateInviteLink(ctx context.Context, inv model.InviteLink) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO invite_links (id, token_hash, created_by, note, expires_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, inv.ID, inv.TokenHash, inv.CreatedBy, inv.Note, inv.ExpiresAt, inv.CreatedAt)
	return mapErr(err)
}

func (s *PGStore) ListInviteLinks(ctx context.Context) ([]model.InviteLink, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.token_hash, i.created_by, COALESCE(c.display_name, ''), i.note,
		       i.expires_at, i.used_by, u.display_name, i.used_at, i.revoked_at, i.created_at
		FROM invite_links i
		LEFT JOIN accounts c ON c.id = i.created_by
		LEFT JOIN accounts u ON u.id = i.used_by
		ORDER BY i.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.InviteLink, 0)
	for rows.Next() {
		var inv model.InviteLink
		if err := rows.Scan(&inv.ID, &inv.TokenHash, &inv.CreatedBy, &inv.CreatedByName, &inv.Note,
			&inv.ExpiresAt, &inv.UsedBy, &inv.UsedByName, &inv.UsedAt, &inv.RevokedAt, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (s *PGStore) GetInviteLinkByHash(ctx context.Context, tokenHash string) (model.InviteLink, error) {
	var inv model.InviteLink
	err := s.pool.QueryRow(ctx, `
		SELECT i.id, i.token_hash, i.created_by, COALESCE(c.display_name, ''), i.note,
		       i.expires_at, i.used_by, u.display_name, i.used_at, i.revoked_at, i.created_at
		FROM invite_links i
		LEFT JOIN accounts c ON c.id = i.created_by
		LEFT JOIN accounts u ON u.id = i.used_by
		WHERE i.token_hash = $1
	`, tokenHash).Scan(&inv.ID, &inv.TokenHash, &inv.CreatedBy, &inv.CreatedByName, &inv.Note,
		&inv.ExpiresAt, &inv.UsedBy, &inv.UsedByName, &inv.UsedAt, &inv.RevokedAt, &inv.CreatedAt)
	if err != nil {
		return model.InviteLink{}, mapErr(err)
	}
	return inv, nil
}

func (s *PGStore) RevokeInviteLink(ctx context.Context, id uuid.UUID, now time.Time) error {
	ct, err := s.pool.Exec(ctx, `
		UPDATE invite_links SET revoked_at = $2
		WHERE id = $1 AND revoked_at IS NULL AND used_at IS NULL
	`, id, now)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *PGStore) ConsumeInviteAndCreateAccount(ctx context.Context, tokenHash string, acc model.Account, oauthIdent *model.OAuthIdentity, now time.Time) (model.Account, model.InviteLink, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Account{}, model.InviteLink{}, err
	}
	defer tx.Rollback(ctx)

	var inv model.InviteLink
	err = tx.QueryRow(ctx, `
		SELECT id, token_hash, created_by, note, expires_at, used_by, used_at, revoked_at, created_at
		FROM invite_links
		WHERE token_hash = $1
		FOR UPDATE
	`, tokenHash).Scan(&inv.ID, &inv.TokenHash, &inv.CreatedBy, &inv.Note,
		&inv.ExpiresAt, &inv.UsedBy, &inv.UsedAt, &inv.RevokedAt, &inv.CreatedAt)
	if err != nil {
		return model.Account{}, model.InviteLink{}, mapErr(err)
	}
	if inv.RevokedAt != nil {
		return model.Account{}, model.InviteLink{}, store.ErrInviteRevoked
	}
	if inv.UsedAt != nil {
		return model.Account{}, model.InviteLink{}, store.ErrInviteUsed
	}
	if !now.Before(inv.ExpiresAt) {
		return model.Account{}, model.InviteLink{}, store.ErrInviteExpired
	}

	if err := insertAccountTx(ctx, tx, acc); err != nil {
		return model.Account{}, model.InviteLink{}, err
	}
	if oauthIdent != nil {
		_, err := tx.Exec(ctx, `
			INSERT INTO oauth_identities (id, account_id, provider, subject, provider_email, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)
		`, oauthIdent.ID, acc.ID, oauthIdent.Provider, oauthIdent.Subject, oauthIdent.ProviderEmail, oauthIdent.CreatedAt)
		if err != nil {
			return model.Account{}, model.InviteLink{}, mapErr(err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE invite_links SET used_by = $2, used_at = $3 WHERE id = $1
	`, inv.ID, acc.ID, now); err != nil {
		return model.Account{}, model.InviteLink{}, err
	}
	inv.UsedBy = &acc.ID
	inv.UsedAt = &now

	if err := tx.Commit(ctx); err != nil {
		return model.Account{}, model.InviteLink{}, err
	}
	return acc, inv, nil
}

// --- Agents ---

func (s *PGStore) CreateAgent(ctx context.Context, agent model.Account, teamIDs []uuid.UUID, projectIDs []uuid.UUID) (store.AgentRecord, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return store.AgentRecord{}, err
	}
	defer tx.Rollback(ctx)

	if err := insertAccountTx(ctx, tx, agent); err != nil {
		return store.AgentRecord{}, err
	}
	for _, tid := range teamIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO team_members (team_id, account_id, joined_at) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, tid, agent.ID, agent.CreatedAt); err != nil {
			return store.AgentRecord{}, mapErr(err)
		}
	}
	for _, pid := range projectIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_members (project_id, account_id, joined_at) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, pid, agent.ID, agent.CreatedAt); err != nil {
			return store.AgentRecord{}, mapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return store.AgentRecord{}, err
	}
	return s.GetAgentRecord(ctx, agent.ID)
}

func (s *PGStore) GetAgentRecord(ctx context.Context, agentID uuid.UUID) (store.AgentRecord, error) {
	var rec store.AgentRecord
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
		       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at,
		       COALESCE(o.display_name, '')
		FROM accounts a
		LEFT JOIN accounts o ON o.id = a.agent_owner_id
		WHERE a.id = $1 AND a.kind = 'agent'
	`, agentID).Scan(
		&rec.Account.ID, &rec.Account.Kind, &rec.Account.Username, &rec.Account.DisplayName,
		&rec.Account.Email, &rec.Account.PasswordHash, &rec.Account.IsGlobalAdmin, &rec.Account.AgentOwnerID,
		&rec.Account.Status, &rec.Account.Locale, &rec.Account.Theme, &rec.Account.CreatedAt, &rec.Account.DisabledAt,
		&rec.OwnerDisplayName,
	)
	if err != nil {
		return store.AgentRecord{}, mapErr(err)
	}
	tIDs, pIDs, err := s.loadAccountMemberships(ctx, agentID)
	if err != nil {
		return store.AgentRecord{}, err
	}
	rec.TeamIDs = tIDs
	rec.ProjectIDs = pIDs
	return rec, nil
}

func (s *PGStore) loadAccountMemberships(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, []uuid.UUID, error) {
	teamIDs := make([]uuid.UUID, 0)
	tRows, err := s.pool.Query(ctx, `SELECT team_id FROM team_members WHERE account_id = $1 ORDER BY joined_at`, accountID)
	if err != nil {
		return nil, nil, err
	}
	defer tRows.Close()
	for tRows.Next() {
		var id uuid.UUID
		if err := tRows.Scan(&id); err != nil {
			return nil, nil, err
		}
		teamIDs = append(teamIDs, id)
	}
	if err := tRows.Err(); err != nil {
		return nil, nil, err
	}

	projIDs := make([]uuid.UUID, 0)
	pRows, err := s.pool.Query(ctx, `SELECT project_id FROM project_members WHERE account_id = $1 ORDER BY joined_at`, accountID)
	if err != nil {
		return nil, nil, err
	}
	defer pRows.Close()
	for pRows.Next() {
		var id uuid.UUID
		if err := pRows.Scan(&id); err != nil {
			return nil, nil, err
		}
		projIDs = append(projIDs, id)
	}
	return teamIDs, projIDs, pRows.Err()
}

func (s *PGStore) ListAgents(ctx context.Context, ownerFilter *uuid.UUID, viewerID uuid.UUID, isGlobalAdmin bool) ([]store.AgentRecord, error) {
	var rows pgx.Rows
	var err error
	if ownerFilter != nil {
		rows, err = s.pool.Query(ctx, `
			SELECT a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
			       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at,
			       COALESCE(o.display_name, '')
			FROM accounts a
			LEFT JOIN accounts o ON o.id = a.agent_owner_id
			WHERE a.kind = 'agent' AND a.agent_owner_id = $1
			ORDER BY a.created_at DESC
		`, *ownerFilter)
	} else if isGlobalAdmin {
		rows, err = s.pool.Query(ctx, `
			SELECT a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
			       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at,
			       COALESCE(o.display_name, '')
			FROM accounts a
			LEFT JOIN accounts o ON o.id = a.agent_owner_id
			WHERE a.kind = 'agent'
			ORDER BY a.created_at DESC
		`)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT DISTINCT a.id, a.kind, a.username, a.display_name, a.email, a.password_hash,
			       a.is_global_admin, a.agent_owner_id, a.status, a.locale, a.theme, a.created_at, a.disabled_at,
			       COALESCE(o.display_name, '')
			FROM accounts a
			LEFT JOIN accounts o ON o.id = a.agent_owner_id
			WHERE a.kind = 'agent' AND (
				a.agent_owner_id = $1 OR EXISTS (
					SELECT 1 FROM team_members tm1
					JOIN team_members tm2 ON tm1.team_id = tm2.team_id
					WHERE tm1.account_id = $1 AND tm2.account_id = a.id
				)
			)
			ORDER BY a.created_at DESC
		`, viewerID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]store.AgentRecord, 0)
	for rows.Next() {
		var rec store.AgentRecord
		if err := rows.Scan(
			&rec.Account.ID, &rec.Account.Kind, &rec.Account.Username, &rec.Account.DisplayName,
			&rec.Account.Email, &rec.Account.PasswordHash, &rec.Account.IsGlobalAdmin, &rec.Account.AgentOwnerID,
			&rec.Account.Status, &rec.Account.Locale, &rec.Account.Theme, &rec.Account.CreatedAt, &rec.Account.DisabledAt,
			&rec.OwnerDisplayName,
		); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		tIDs, pIDs, err := s.loadAccountMemberships(ctx, out[i].Account.ID)
		if err != nil {
			return nil, err
		}
		out[i].TeamIDs = tIDs
		out[i].ProjectIDs = pIDs
	}
	return out, nil
}

func (s *PGStore) DisableAgentGlobally(ctx context.Context, agentID uuid.UUID, now time.Time) (store.AgentRecord, error) {
	if _, err := s.SetAccountStatus(ctx, agentID, model.AccountStatusDisabled, now); err != nil {
		return store.AgentRecord{}, err
	}
	return s.GetAgentRecord(ctx, agentID)
}

func (s *PGStore) EnableAgentGlobally(ctx context.Context, agentID uuid.UUID) (store.AgentRecord, error) {
	if _, err := s.SetAccountStatus(ctx, agentID, model.AccountStatusActive, time.Now().UTC()); err != nil {
		return store.AgentRecord{}, err
	}
	return s.GetAgentRecord(ctx, agentID)
}

// --- Teams ---

func (s *PGStore) CreateTeam(ctx context.Context, team model.Team) (model.Team, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Team{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO teams (id, name, timezone, admin_account_id, archived_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, team.ID, team.Name, team.Timezone, team.AdminAccountID, team.ArchivedAt, team.CreatedAt); err != nil {
		return model.Team{}, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO team_members (team_id, account_id, joined_at)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING
	`, team.ID, team.AdminAccountID, team.CreatedAt); err != nil {
		return model.Team{}, mapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Team{}, err
	}
	return s.GetTeam(ctx, team.ID)
}

func (s *PGStore) GetTeam(ctx context.Context, teamID uuid.UUID) (model.Team, error) {
	var t model.Team
	err := s.pool.QueryRow(ctx, `
		SELECT t.id, t.name, t.timezone, t.admin_account_id, COALESCE(a.display_name, ''),
		       (SELECT COUNT(*) FROM team_members tm WHERE tm.team_id = t.id),
		       (SELECT COUNT(*) FROM projects p WHERE p.team_id = t.id AND p.archived_at IS NULL),
		       t.archived_at, t.created_at
		FROM teams t
		LEFT JOIN accounts a ON a.id = t.admin_account_id
		WHERE t.id = $1
	`, teamID).Scan(&t.ID, &t.Name, &t.Timezone, &t.AdminAccountID, &t.AdminDisplayName,
		&t.MemberCount, &t.ProjectCount, &t.ArchivedAt, &t.CreatedAt)
	if err != nil {
		return model.Team{}, mapErr(err)
	}
	return t, nil
}

func (s *PGStore) ListTeamsForAccount(ctx context.Context, accountID uuid.UUID, isGlobalAdmin bool) ([]model.Team, error) {
	var rows pgx.Rows
	var err error
	if isGlobalAdmin {
		rows, err = s.pool.Query(ctx, `
			SELECT t.id, t.name, t.timezone, t.admin_account_id, COALESCE(a.display_name, ''),
			       (SELECT COUNT(*) FROM team_members tm WHERE tm.team_id = t.id),
			       (SELECT COUNT(*) FROM projects p WHERE p.team_id = t.id AND p.archived_at IS NULL),
			       t.archived_at, t.created_at
			FROM teams t
			LEFT JOIN accounts a ON a.id = t.admin_account_id
			ORDER BY t.created_at ASC
		`)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT t.id, t.name, t.timezone, t.admin_account_id, COALESCE(a.display_name, ''),
			       (SELECT COUNT(*) FROM team_members tm WHERE tm.team_id = t.id),
			       (SELECT COUNT(*) FROM projects p WHERE p.team_id = t.id AND p.archived_at IS NULL),
			       t.archived_at, t.created_at
			FROM teams t
			LEFT JOIN accounts a ON a.id = t.admin_account_id
			WHERE t.admin_account_id = $1 OR EXISTS (
				SELECT 1 FROM team_members tm WHERE tm.team_id = t.id AND tm.account_id = $1
			)
			ORDER BY t.created_at ASC
		`, accountID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Team, 0)
	for rows.Next() {
		var t model.Team
		if err := rows.Scan(&t.ID, &t.Name, &t.Timezone, &t.AdminAccountID, &t.AdminDisplayName,
			&t.MemberCount, &t.ProjectCount, &t.ArchivedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateTeam(ctx context.Context, teamID uuid.UUID, name *string, timezone *string, adminAccountID *uuid.UUID) (model.Team, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Team{}, err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		UPDATE teams
		SET name             = COALESCE($2, name),
		    timezone         = COALESCE($3, timezone),
		    admin_account_id = COALESCE($4, admin_account_id)
		WHERE id = $1
	`, teamID, name, timezone, adminAccountID)
	if err != nil {
		return model.Team{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.Team{}, store.ErrNotFound
	}
	if adminAccountID != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO team_members (team_id, account_id, joined_at)
			VALUES ($1, $2, NOW()) ON CONFLICT DO NOTHING
		`, teamID, *adminAccountID); err != nil {
			return model.Team{}, mapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Team{}, err
	}
	return s.GetTeam(ctx, teamID)
}

func (s *PGStore) IsTeamMember(ctx context.Context, teamID, accountID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM team_members WHERE team_id = $1 AND account_id = $2)
	`, teamID, accountID).Scan(&ok)
	return ok, err
}

func (s *PGStore) IsProjectAdminInTeam(ctx context.Context, teamID, accountID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM projects
			WHERE team_id = $1 AND admin_account_id = $2 AND archived_at IS NULL
		)
	`, teamID, accountID).Scan(&ok)
	return ok, err
}

func (s *PGStore) ListTeamMembers(ctx context.Context, teamID uuid.UUID) ([]model.TeamMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT tm.team_id, tm.account_id, a.username, a.display_name, a.kind, a.status,
		       a.agent_owner_id, (t.admin_account_id = tm.account_id) AS is_team_admin, tm.joined_at
		FROM team_members tm
		JOIN teams t ON t.id = tm.team_id
		JOIN accounts a ON a.id = tm.account_id
		WHERE tm.team_id = $1
		ORDER BY is_team_admin DESC, tm.joined_at ASC
	`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.TeamMember, 0)
	for rows.Next() {
		var m model.TeamMember
		if err := rows.Scan(&m.TeamID, &m.AccountID, &m.Username, &m.DisplayName, &m.Kind,
			&m.Status, &m.AgentOwnerID, &m.IsTeamAdmin, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) AddTeamMember(ctx context.Context, teamID, accountID uuid.UUID, now time.Time) (model.TeamMember, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO team_members (team_id, account_id, joined_at) VALUES ($1, $2, $3)
	`, teamID, accountID, now)
	if err != nil {
		return model.TeamMember{}, mapErr(err)
	}
	var m model.TeamMember
	err = s.pool.QueryRow(ctx, `
		SELECT tm.team_id, tm.account_id, a.username, a.display_name, a.kind, a.status,
		       a.agent_owner_id, (t.admin_account_id = tm.account_id), tm.joined_at
		FROM team_members tm
		JOIN teams t ON t.id = tm.team_id
		JOIN accounts a ON a.id = tm.account_id
		WHERE tm.team_id = $1 AND tm.account_id = $2
	`, teamID, accountID).Scan(&m.TeamID, &m.AccountID, &m.Username, &m.DisplayName, &m.Kind,
		&m.Status, &m.AgentOwnerID, &m.IsTeamAdmin, &m.JoinedAt)
	if err != nil {
		return model.TeamMember{}, mapErr(err)
	}
	return m, nil
}

func (s *PGStore) RemoveTeamMember(ctx context.Context, teamID, accountID uuid.UUID, now time.Time) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Collect all projects in this team for offboarding succession
	pRows, err := tx.Query(ctx, `SELECT id FROM projects WHERE team_id = $1`, teamID)
	if err != nil {
		return err
	}
	var projIDs []uuid.UUID
	for pRows.Next() {
		var pid uuid.UUID
		if err := pRows.Scan(&pid); err != nil {
			pRows.Close()
			return err
		}
		projIDs = append(projIDs, pid)
	}
	pRows.Close()
	if err := pRows.Err(); err != nil {
		return err
	}

	if err := offboardAccountFromProjectsTx(ctx, tx, accountID, projIDs, now); err != nil {
		return err
	}

	// Remove from all projects within this team
	if _, err := tx.Exec(ctx, `
		DELETE FROM project_members pm
		USING projects p
		WHERE pm.project_id = p.id AND p.team_id = $1 AND pm.account_id = $2
	`, teamID, accountID); err != nil {
		return err
	}

	ct, err := tx.Exec(ctx, `
		DELETE FROM team_members WHERE team_id = $1 AND account_id = $2
	`, teamID, accountID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return tx.Commit(ctx)
}

// --- Projects ---

func (s *PGStore) CreateProject(ctx context.Context, proj model.Project) (model.Project, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Project{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO projects (id, team_id, name, description, admin_account_id, archived_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, proj.ID, proj.TeamID, proj.Name, proj.Description, proj.AdminAccountID, proj.ArchivedAt, proj.CreatedAt); err != nil {
		return model.Project{}, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO project_members (project_id, account_id, joined_at)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING
	`, proj.ID, proj.AdminAccountID, proj.CreatedAt); err != nil {
		return model.Project{}, mapErr(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Project{}, err
	}
	return s.GetProject(ctx, proj.ID)
}

func (s *PGStore) GetProject(ctx context.Context, projectID uuid.UUID) (model.Project, error) {
	var p model.Project
	err := s.pool.QueryRow(ctx, `
		SELECT p.id, p.team_id, COALESCE(t.name, ''), p.name, p.description,
		       p.admin_account_id, COALESCE(a.display_name, ''),
		       (SELECT COUNT(*) FROM project_members pm WHERE pm.project_id = p.id),
		       p.archived_at, p.created_at
		FROM projects p
		JOIN teams t ON t.id = p.team_id
		LEFT JOIN accounts a ON a.id = p.admin_account_id
		WHERE p.id = $1
	`, projectID).Scan(&p.ID, &p.TeamID, &p.TeamName, &p.Name, &p.Description,
		&p.AdminAccountID, &p.AdminDisplayName, &p.MemberCount, &p.ArchivedAt, &p.CreatedAt)
	if err != nil {
		return model.Project{}, mapErr(err)
	}
	return p, nil
}

func (s *PGStore) ListProjectsByTeam(ctx context.Context, teamID uuid.UUID, accountID uuid.UUID, isGlobalOrTeamAdmin bool) ([]model.Project, error) {
	var rows pgx.Rows
	var err error
	if isGlobalOrTeamAdmin {
		rows, err = s.pool.Query(ctx, `
			SELECT p.id, p.team_id, COALESCE(t.name, ''), p.name, p.description,
			       p.admin_account_id, COALESCE(a.display_name, ''),
			       (SELECT COUNT(*) FROM project_members pm WHERE pm.project_id = p.id),
			       p.archived_at, p.created_at
			FROM projects p
			JOIN teams t ON t.id = p.team_id
			LEFT JOIN accounts a ON a.id = p.admin_account_id
			WHERE p.team_id = $1
			ORDER BY p.created_at ASC
		`, teamID)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT p.id, p.team_id, COALESCE(t.name, ''), p.name, p.description,
			       p.admin_account_id, COALESCE(a.display_name, ''),
			       (SELECT COUNT(*) FROM project_members pm WHERE pm.project_id = p.id),
			       p.archived_at, p.created_at
			FROM projects p
			JOIN teams t ON t.id = p.team_id
			LEFT JOIN accounts a ON a.id = p.admin_account_id
			WHERE p.team_id = $1 AND (
				p.admin_account_id = $2 OR EXISTS (
					SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.account_id = $2
				)
			)
			ORDER BY p.created_at ASC
		`, teamID, accountID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Project, 0)
	for rows.Next() {
		var p model.Project
		if err := rows.Scan(&p.ID, &p.TeamID, &p.TeamName, &p.Name, &p.Description,
			&p.AdminAccountID, &p.AdminDisplayName, &p.MemberCount, &p.ArchivedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) ListAccessibleProjects(ctx context.Context, accountID uuid.UUID, isGlobalAdmin bool, teamIDFilter *uuid.UUID) ([]model.Project, error) {
	var conds []string
	var args []any
	argIdx := 1

	if teamIDFilter != nil {
		conds = append(conds, fmt.Sprintf("p.team_id = $%d", argIdx))
		args = append(args, *teamIDFilter)
		argIdx++
	}
	if !isGlobalAdmin {
		conds = append(conds, fmt.Sprintf(`(
			t.admin_account_id = $%d OR p.admin_account_id = $%d OR EXISTS (
				SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.account_id = $%d
			)
		)`, argIdx, argIdx, argIdx))
		args = append(args, accountID)
		argIdx++
	}

	query := `
		SELECT p.id, p.team_id, COALESCE(t.name, ''), p.name, p.description,
		       p.admin_account_id, COALESCE(a.display_name, ''),
		       (SELECT COUNT(*) FROM project_members pm WHERE pm.project_id = p.id),
		       p.archived_at, p.created_at
		FROM projects p
		JOIN teams t ON t.id = p.team_id
		LEFT JOIN accounts a ON a.id = p.admin_account_id`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY p.created_at ASC"

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Project, 0)
	for rows.Next() {
		var p model.Project
		if err := rows.Scan(&p.ID, &p.TeamID, &p.TeamName, &p.Name, &p.Description,
			&p.AdminAccountID, &p.AdminDisplayName, &p.MemberCount, &p.ArchivedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateProject(ctx context.Context, projectID uuid.UUID, name *string, description *string, adminAccountID *uuid.UUID) (model.Project, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Project{}, err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		UPDATE projects
		SET name             = COALESCE($2, name),
		    description      = COALESCE($3, description),
		    admin_account_id = COALESCE($4, admin_account_id)
		WHERE id = $1
	`, projectID, name, description, adminAccountID)
	if err != nil {
		return model.Project{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.Project{}, store.ErrNotFound
	}
	if adminAccountID != nil {
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_members (project_id, account_id, joined_at)
			VALUES ($1, $2, NOW()) ON CONFLICT DO NOTHING
		`, projectID, *adminAccountID); err != nil {
			return model.Project{}, mapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Project{}, err
	}
	return s.GetProject(ctx, projectID)
}

func (s *PGStore) IsProjectMember(ctx context.Context, projectID, accountID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM project_members WHERE project_id = $1 AND account_id = $2)
	`, projectID, accountID).Scan(&ok)
	return ok, err
}

func (s *PGStore) ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]model.ProjectMember, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT pm.project_id, pm.account_id, a.username, a.display_name, a.kind, a.status,
		       a.agent_owner_id, (p.admin_account_id = pm.account_id) AS is_project_admin, pm.joined_at
		FROM project_members pm
		JOIN projects p ON p.id = pm.project_id
		JOIN accounts a ON a.id = pm.account_id
		WHERE pm.project_id = $1
		ORDER BY is_project_admin DESC, pm.joined_at ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.ProjectMember, 0)
	for rows.Next() {
		var m model.ProjectMember
		if err := rows.Scan(&m.ProjectID, &m.AccountID, &m.Username, &m.DisplayName, &m.Kind,
			&m.Status, &m.AgentOwnerID, &m.IsProjectAdmin, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) AddProjectMember(ctx context.Context, projectID, accountID uuid.UUID, now time.Time) (model.ProjectMember, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO project_members (project_id, account_id, joined_at) VALUES ($1, $2, $3)
	`, projectID, accountID, now)
	if err != nil {
		return model.ProjectMember{}, mapErr(err)
	}
	var m model.ProjectMember
	err = s.pool.QueryRow(ctx, `
		SELECT pm.project_id, pm.account_id, a.username, a.display_name, a.kind, a.status,
		       a.agent_owner_id, (p.admin_account_id = pm.account_id), pm.joined_at
		FROM project_members pm
		JOIN projects p ON p.id = pm.project_id
		JOIN accounts a ON a.id = pm.account_id
		WHERE pm.project_id = $1 AND pm.account_id = $2
	`, projectID, accountID).Scan(&m.ProjectID, &m.AccountID, &m.Username, &m.DisplayName, &m.Kind,
		&m.Status, &m.AgentOwnerID, &m.IsProjectAdmin, &m.JoinedAt)
	if err != nil {
		return model.ProjectMember{}, mapErr(err)
	}
	return m, nil
}

func (s *PGStore) RemoveProjectMember(ctx context.Context, projectID, accountID uuid.UUID, now time.Time) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := offboardAccountFromProjectsTx(ctx, tx, accountID, []uuid.UUID{projectID}, now); err != nil {
		return err
	}

	ct, err := tx.Exec(ctx, `
		DELETE FROM project_members WHERE project_id = $1 AND account_id = $2
	`, projectID, accountID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return tx.Commit(ctx)
}

// --- Security Audit Logs ---

func (s *PGStore) WriteAuditLog(ctx context.Context, entry model.SecurityAuditLog) error {
	detail := entry.DetailJSON
	if len(detail) == 0 {
		detail = []byte(`{}`)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO security_audit_logs (id, actor_id, event_type, target_type, target_id, ip_address, user_agent, detail_json, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
	`, entry.ID, entry.ActorID, entry.EventType, entry.TargetType, entry.TargetID, entry.IPAddress, entry.UserAgent, detail, entry.CreatedAt)
	return err
}

func (s *PGStore) ListAuditLogs(ctx context.Context, limit, offset int) ([]model.SecurityAuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, actor_id, event_type, target_type, target_id, ip_address, user_agent, detail_json, created_at
		FROM security_audit_logs
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.SecurityAuditLog, 0)
	for rows.Next() {
		var l model.SecurityAuditLog
		if err := rows.Scan(&l.ID, &l.ActorID, &l.EventType, &l.TargetType, &l.TargetID,
			&l.IPAddress, &l.UserAgent, &l.DetailJSON, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
