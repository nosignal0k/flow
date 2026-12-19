-- +goose Up
-- +goose StatementBegin

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- 1. Global instance settings (singleton row)
CREATE TABLE instance_settings (
    id                  SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    initialized_at      TIMESTAMPTZ,
    default_timezone    TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    backup_format_ver   INT NOT NULL DEFAULT 1
);

INSERT INTO instance_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- 2. Unified global accounts (Human and Agent)
CREATE TABLE accounts (
    id                  UUID PRIMARY KEY,
    kind                TEXT NOT NULL CHECK (kind IN ('human', 'agent')),
    username            TEXT NOT NULL UNIQUE,
    display_name        TEXT NOT NULL,
    email               TEXT UNIQUE,
    password_hash       TEXT,
    is_global_admin     BOOLEAN NOT NULL DEFAULT FALSE,
    agent_owner_id      UUID REFERENCES accounts(id),
    status              TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
    locale              TEXT NOT NULL DEFAULT 'zh-CN' CHECK (locale IN ('zh-CN', 'en-US')),
    theme               TEXT NOT NULL DEFAULT 'system' CHECK (theme IN ('light', 'dark', 'system')),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    disabled_at         TIMESTAMPTZ,
    CHECK (
        (kind = 'human' AND agent_owner_id IS NULL) OR
        (kind = 'agent' AND agent_owner_id IS NOT NULL AND is_global_admin = FALSE)
    )
);

-- 3. Third-party OAuth/OIDC identity bindings (identity only; never bypasses invite/permissions)
CREATE TABLE oauth_identities (
    id                  UUID PRIMARY KEY,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    provider            TEXT NOT NULL CHECK (provider IN ('oidc', 'google', 'microsoft', 'github')),
    subject             TEXT NOT NULL,
    provider_email      TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, subject)
);

-- 4. One-time registration invite links (Global Admin only)
CREATE TABLE invite_links (
    id                  UUID PRIMARY KEY,
    token_hash          TEXT NOT NULL UNIQUE,
    created_by          UUID NOT NULL REFERENCES accounts(id),
    note                TEXT NOT NULL DEFAULT '',
    expires_at          TIMESTAMPTZ NOT NULL,
    used_by             UUID REFERENCES accounts(id),
    used_at             TIMESTAMPTZ,
    revoked_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Human web sessions (server-side revocable)
CREATE TABLE web_sessions (
    id                  UUID PRIMARY KEY,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    token_hash          TEXT NOT NULL UNIQUE,
    user_agent          TEXT NOT NULL DEFAULT '',
    expires_at          TIMESTAMPTZ NOT NULL,
    revoked_at          TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Personal & Agent API tokens (SHA-256 hashed Bearer tokens)
CREATE TABLE api_tokens (
    id                  UUID PRIMARY KEY,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    token_prefix        TEXT NOT NULL,
    token_hash          TEXT NOT NULL UNIQUE,
    expires_at          TIMESTAMPTZ,
    last_used_at        TIMESTAMPTZ,
    revoked_at          TIMESTAMPTZ,
    created_by          UUID NOT NULL REFERENCES accounts(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Teams (isolated workspaces with unique Team Admin)
CREATE TABLE teams (
    id                  UUID PRIMARY KEY,
    name                TEXT NOT NULL,
    timezone            TEXT NOT NULL DEFAULT 'Asia/Shanghai',
    admin_account_id    UUID NOT NULL REFERENCES accounts(id),
    archived_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE team_members (
    team_id             UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (team_id, account_id)
);

-- 8. Projects (belong to one team, unique Project Admin)
CREATE TABLE projects (
    id                  UUID PRIMARY KEY,
    team_id             UUID NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
    name                TEXT NOT NULL,
    description         TEXT NOT NULL DEFAULT '',
    admin_account_id    UUID NOT NULL REFERENCES accounts(id),
    archived_at         TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE project_members (
    project_id          UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (project_id, account_id)
);

-- 9. Task cards (1:1 with Session)
CREATE TABLE tasks (
    id                       UUID PRIMARY KEY,
    project_id               UUID NOT NULL REFERENCES projects(id),
    title                    TEXT NOT NULL,
    priority                 TEXT NOT NULL DEFAULT 'P2' CHECK (priority IN ('P0', 'P1', 'P2', 'P3')),
    status                   TEXT NOT NULL CHECK (status IN (
                                 'unstarted', 'in_progress', 'pending_review',
                                 'completed', 'paused', 'cancelled'
                             )),
    paused_from_status       TEXT CHECK (paused_from_status IN ('unstarted', 'in_progress', 'pending_review')),
    planned_start_date       DATE NOT NULL,
    planned_due_date         DATE NOT NULL,
    start_locked             BOOLEAN NOT NULL DEFAULT FALSE,
    goal                     TEXT NOT NULL,
    acceptance_criteria      TEXT NOT NULL DEFAULT '',
    custom_fields            JSONB NOT NULL DEFAULT '[]'::JSONB,
    creator_id               UUID NOT NULL REFERENCES accounts(id),
    owner_id                 UUID NOT NULL REFERENCES accounts(id),
    last_review_applicant_id UUID REFERENCES accounts(id),
    last_review_summary      TEXT NOT NULL DEFAULT '',
    last_review_links        JSONB NOT NULL DEFAULT '[]'::JSONB,
    initial_assign_acked     BOOLEAN NOT NULL DEFAULT FALSE,
    completed_at             TIMESTAMPTZ,
    cancelled_at             TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (planned_due_date >= planned_start_date)
);

-- 10. Task checklist items (optional memo steps; never block review)
CREATE TABLE task_checklist_items (
    id                  UUID PRIMARY KEY,
    task_id             UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    title               TEXT NOT NULL,
    checked             BOOLEAN NOT NULL DEFAULT FALSE,
    position            INT NOT NULL,
    updated_by          UUID NOT NULL REFERENCES accounts(id),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 11. Task card roles (supports dual creator+owner; participant/observer exclusive with each other)
CREATE TABLE task_members (
    task_id             UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    account_id          UUID NOT NULL REFERENCES accounts(id),
    role                TEXT NOT NULL CHECK (role IN ('creator', 'owner', 'participant', 'observer')),
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (task_id, account_id, role)
);

-- 12. Historical pause intervals (for calendar/gantt gray segments)
CREATE TABLE task_pause_intervals (
    id                  UUID PRIMARY KEY,
    task_id             UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    paused_at           TIMESTAMPTZ NOT NULL,
    paused_date         DATE NOT NULL,
    resumed_at          TIMESTAMPTZ,
    resumed_date        DATE,
    paused_by           UUID NOT NULL REFERENCES accounts(id),
    resumed_by          UUID REFERENCES accounts(id)
);

-- 13. Session messages & structured system audit timeline (with immutable sender snapshots)
CREATE TABLE session_messages (
    id                        UUID PRIMARY KEY,
    task_id                   UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    seq                       BIGINT NOT NULL,
    kind                      TEXT NOT NULL CHECK (kind IN (
                                  'plain', 'question', 'reply', 'archived_late_reply',
                                  'assignment_notice', 'review_request', 'review_reject',
                                  'handover_request', 'offboarding_notice', 'system_event'
                              )),
    reply_mode                TEXT NOT NULL DEFAULT 'none' CHECK (reply_mode IN ('none', 'all', 'any')),
    parent_message_id         UUID REFERENCES session_messages(id),
    content                   TEXT NOT NULL DEFAULT '',
    links                     JSONB NOT NULL DEFAULT '[]'::JSONB,
    mentions                  JSONB NOT NULL DEFAULT '[]'::JSONB,
    event_type                TEXT,
    event_payload             JSONB,
    sender_id                 UUID REFERENCES accounts(id),
    sender_name_snapshot      TEXT NOT NULL,
    sender_kind_snapshot      TEXT NOT NULL CHECK (sender_kind_snapshot IN ('human', 'agent', 'system')),
    sender_role_snapshot      TEXT NOT NULL CHECK (sender_role_snapshot IN (
                                  'creator', 'owner', 'creator_owner', 'participant', 'observer', 'system'
                              )),
    resolved_by_id            UUID REFERENCES accounts(id),
    resolved_by_name_snapshot TEXT,
    resolved_at               TIMESTAMPTZ,
    recalled_at               TIMESTAMPTZ,
    recalled_by               UUID REFERENCES accounts(id),
    created_at                TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, seq)
);

-- 14. Inbox queue (expanded per message x recipient)
CREATE TABLE inbox_items (
    id                      UUID PRIMARY KEY,
    task_id                 UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    message_id              UUID NOT NULL REFERENCES session_messages(id) ON DELETE CASCADE,
    recipient_id            UUID NOT NULL REFERENCES accounts(id),
    action_type             TEXT NOT NULL CHECK (action_type IN (
                                'reply', 'acknowledge', 'review', 'accept_handover'
                            )),
    requester_id            UUID REFERENCES accounts(id),
    requester_name_snapshot TEXT NOT NULL,
    status                  TEXT NOT NULL DEFAULT 'pending' CHECK (status IN (
                                'pending', 'completed', 'superseded', 'recalled', 'expired'
                            )),
    status_reason           TEXT NOT NULL DEFAULT '',
    superseded_by_name      TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    resolved_at             TIMESTAMPTZ,
    UNIQUE (message_id, recipient_id)
);

-- 15. Webhooks & transactional outbox deliveries
CREATE TABLE webhooks (
    id                  UUID PRIMARY KEY,
    account_id          UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    url                 TEXT NOT NULL,
    secret              TEXT NOT NULL,
    events              TEXT[] NOT NULL,
    enabled             BOOLEAN NOT NULL DEFAULT TRUE,
    created_by          UUID NOT NULL REFERENCES accounts(id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE webhook_deliveries (
    id                  UUID PRIMARY KEY,
    webhook_id          UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event_type          TEXT NOT NULL,
    payload             JSONB NOT NULL,
    status              TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
    attempt_count       INT NOT NULL DEFAULT 0,
    next_retry_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_http_status    INT,
    last_error          TEXT,
    delivered_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 16. Security audit logs (auth, admin, token, invite, backup events)
CREATE TABLE security_audit_logs (
    id                  UUID PRIMARY KEY,
    actor_id            UUID REFERENCES accounts(id) ON DELETE SET NULL,
    event_type          TEXT NOT NULL,
    target_type         TEXT NOT NULL DEFAULT '',
    target_id           TEXT NOT NULL DEFAULT '',
    ip_address          TEXT NOT NULL DEFAULT '',
    user_agent          TEXT NOT NULL DEFAULT '',
    detail_json         JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Performance & lookup indexes
CREATE UNIQUE INDEX idx_accounts_username_lower ON accounts (LOWER(username));
CREATE UNIQUE INDEX idx_accounts_email_lower ON accounts (LOWER(email)) WHERE email IS NOT NULL;
CREATE INDEX idx_accounts_agent_owner ON accounts (agent_owner_id) WHERE agent_owner_id IS NOT NULL;
CREATE INDEX idx_oauth_identities_account ON oauth_identities (account_id);
CREATE INDEX idx_web_sessions_account ON web_sessions (account_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_api_tokens_account ON api_tokens (account_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_team_members_account ON team_members (account_id, team_id);
CREATE INDEX idx_projects_team ON projects (team_id);
CREATE INDEX idx_project_members_account ON project_members (account_id, project_id);

CREATE INDEX idx_tasks_title_trgm ON tasks USING GIN (title gin_trgm_ops);
CREATE INDEX idx_tasks_project_status ON tasks (project_id, status);
CREATE INDEX idx_tasks_completed_desc ON tasks (completed_at DESC) WHERE status = 'completed';
CREATE INDEX idx_tasks_cancelled_desc ON tasks (cancelled_at DESC) WHERE status = 'cancelled';
CREATE INDEX idx_tasks_unstarted_start ON tasks (planned_start_date) WHERE status = 'unstarted';
CREATE INDEX idx_task_checklist_items_task_pos ON task_checklist_items (task_id, position);
CREATE INDEX idx_task_members_account ON task_members (account_id, task_id);
CREATE INDEX idx_task_pause_intervals_task ON task_pause_intervals (task_id, paused_date);

CREATE INDEX idx_session_messages_task_seq ON session_messages (task_id, seq);
CREATE INDEX idx_inbox_pending_recipient ON inbox_items (recipient_id, task_id, created_at) WHERE status = 'pending';
CREATE INDEX idx_inbox_message ON inbox_items (message_id) WHERE status = 'pending';

CREATE INDEX idx_webhooks_account ON webhooks (account_id);
CREATE INDEX idx_webhook_deliveries_due ON webhook_deliveries (next_retry_at) WHERE status = 'pending';

CREATE INDEX idx_security_audit_logs_created ON security_audit_logs (created_at DESC);
CREATE INDEX idx_security_audit_logs_actor ON security_audit_logs (actor_id, created_at DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_security_audit_logs_event ON security_audit_logs (event_type, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS security_audit_logs;
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS webhooks;
DROP TABLE IF EXISTS inbox_items;
DROP TABLE IF EXISTS session_messages;
DROP TABLE IF EXISTS task_pause_intervals;
DROP TABLE IF EXISTS task_members;
DROP TABLE IF EXISTS task_checklist_items;
DROP TABLE IF EXISTS tasks;
DROP TABLE IF EXISTS project_members;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS team_members;
DROP TABLE IF EXISTS teams;
DROP TABLE IF EXISTS api_tokens;
DROP TABLE IF EXISTS web_sessions;
DROP TABLE IF EXISTS invite_links;
DROP TABLE IF EXISTS oauth_identities;
DROP TABLE IF EXISTS accounts;
DROP TABLE IF EXISTS instance_settings;

-- +goose StatementEnd
