# flow

Self-hosted, minimalist **Team & Agent Project Management** system built with **Go** + **PostgreSQL 16** + **React 19 / TypeScript**.

Designed for lightweight teams (5–50 people) collaborating side-by-side with autonomous AI Agents under one unified permission model (**Human == Agent** on the same card role).

---

## Key Capabilities

- **Unified Human & Agent Collaboration**: Every Agent is a first-class account with its own team/project memberships, card roles (`Creator`, `Owner`, `Participant`, `Observer`), Bearer API tokens (`flow_agt_...`), and Inbox queue — governed by the exact same `PolicyEngine` as humans.
- **Strict 6-State Machine & Audit Timeline**: `unstarted` → `in_progress` → `pending_review` → `completed`, plus `paused` (with historical pause-interval recording) and `cancelled`. Team-timezone natural-day auto-start scheduler, `planned_start_date` locking, and structured Session audit events.
- **Session Chat & Action-Driven Inbox**: 1:1 Task-to-Session timeline with targeted `@` requests (`all` vs `any` reply mode with PostgreSQL `FOR UPDATE` race protection & graceful late-reply draft downgrade), soft-recall (retaining original content in DB/backups while masking API/UI), review approval/rejection, owner handover, automatic offboarding succession, and real-time per-account SSE (`/api/v1/events`).
- **Multi-View Workspace**: Desktop 3-pane Inbox workbench (DDL / Priority dual sort), mobile drill-down preserving drafts, 6-column role-colored Kanban (with `More` pagination on `completed`/`cancelled`), Calendar & Gantt timelines (blue active, gray paused, red overdue-to-today segments), and `pg_trgm` fuzzy search across all visible tasks.
- **Agent Open Ecosystem**:
  - **REST API + OpenAPI 3.1**: `/api/v1/*`, `/api/openapi.json`, interactive `/api/docs`.
  - **Streamable HTTP MCP**: `/mcp` (strictly Bearer-authenticated, 21 tools + 3 resources).
  - **Transactional Outbox Webhooks**: PostgreSQL `FOR UPDATE SKIP LOCKED` worker, HMAC-SHA256 signing, 5-attempt exponential backoff, and strict SSRF + DNS-rebinding protection.
- **Bilingual & Theme-Ready**: Live `zh-CN` / `en-US` i18n and `Light` / `Dark` / `System` themes.
- **Data Sovereignty & Cold Migration**: Readable, indented UTF-8 JSON backups (`full` lossless migration & `redacted` safe archival) with canonical SHA-256 checksums, atomic single-transaction restore, CLI `export`/`import`, and same-arch `pack-deploy.sh` cold directory packaging.

---

## Production Deployment (Docker Compose)

Runs cleanly on a low-RAM VPS (512MB–1GB) with only 2 containers (`flow` distroless non-root read-only + `postgres:16-alpine` tuned for low memory and never exposed publicly).

```bash
cd deploy
cp .env.example .env
# Edit .env: set strong POSTGRES_PASSWORD, FLOW_PUBLIC_URL, and optional OAuth/OIDC keys

docker compose up -d
docker compose ps
```

By default, `flow` binds to `127.0.0.1:8080`. Terminate HTTPS with one of the ready-to-use templates in `deploy/proxy-examples/`:
- [nginx-full.conf](deploy/proxy-examples/nginx-full.conf) — Full HTTPS proxy (Web UI + API + unbuffered SSE & `/mcp`)
- [nginx-split-agent.conf](deploy/proxy-examples/nginx-split-agent.conf) — Public `/api` + `/mcp` for cloud Agents; private LAN/Tailscale for Web UI
- [cloudflare-tunnel.yml](deploy/proxy-examples/cloudflare-tunnel.yml) — Zero-open-port HTTPS via `cloudflared`
- [tailscale-serve.md](deploy/proxy-examples/tailscale-serve.md) — Private Tailnet HTTPS via `tailscale serve`

Open `https://<your-domain>` to complete the **First-Run Setup Wizard** (create the Global Admin **or** restore directly from a backup `.json`).

---

## Agent OpenAPI, MCP & Webhook Integration

1. **Create an Agent & Token**: In **Settings → My Agents** (or via `/api/v1/agents`), create an Agent account, assign it to teams/projects, and issue an Agent Bearer Token (`flow_agt_...`).
2. **REST API / OpenAPI 3.1**:
   - Docs: `GET /api/docs`
   - Schema: `GET /api/openapi.json` (`bearerAuth` and `cookieAuth`)
   - Header: `Authorization: Bearer flow_agt_...` (no CSRF header required for Bearer requests)
3. **Streamable HTTP MCP (`/mcp`)**:
   ```json
   {
     "mcpServers": {
       "flow": {
         "type": "streamable-http",
         "url": "https://flow.example.com/mcp",
         "headers": {
           "Authorization": "Bearer flow_agt_YOUR_TOKEN"
         }
       }
     }
   }
   ```
   - **21 Tools**: `flow_get_me`, `flow_list_inbox`, `flow_list_tasks`, `flow_search_tasks`, `flow_get_task`, `flow_get_session_messages`, `flow_create_task`, `flow_update_task`, `flow_manage_checklist`, `flow_manage_task_members`, `flow_send_message`, `flow_reply_inbox_item`, `flow_acknowledge_inbox_item`, `flow_recall_message`, `flow_request_review`, `flow_approve_review`, `flow_reject_review`, `flow_request_handover`, `flow_accept_handover`, `flow_reject_handover`, `flow_task_lifecycle`.
   - **3 Resources**: `flow://inbox`, `flow://tasks/{id}`, `flow://openapi`.
4. **Webhooks & HMAC-SHA256 Verification**:
   - Configure per-account or per-Agent webhooks in **Settings → Webhooks** (or `POST /api/v1/webhooks`).
   - Outbound headers: `X-Flow-Event`, `X-Flow-Delivery`, `X-Flow-Timestamp` (Unix seconds), `X-Flow-Signature: sha256=<hex>`.
   - Signature payload: `HMAC-SHA256(secret, X-Flow-Timestamp + "." + raw_body)`.
   - By default, outbound webhooks enforce HTTPS and block private/loopback/IMDS/CGNAT/DNS-rebinding targets. Set `FLOW_WEBHOOK_ALLOW_PRIVATE_URLS=true` only for trusted internal LAN/localhost Agents.

---

## Dual-Track Cold Migration

### Track A: Readable UTF-8 JSON Backup & Restore (Recommended — Cross-Arch `x86_64` ↔ `arm64` & Cross-Version)

Preserves 100% of accounts (including Argon2id password hashes & OAuth bindings), Personal/Agent Bearer tokens, invite links, teams, projects, tasks, checklists, pause intervals, full Session history (including original text/links of recalled messages), pending Inbox items, and webhooks (including HMAC signing secrets).

1. **Export before shutting down the old server** (zero downtime):
   - **Web UI**: Global Admin → **Admin → Backup & Migration** → **Export Full Backup (.json)** (requires current password re-authentication).
   - **CLI**:
     ```bash
     docker compose exec -T flow /flow export --mode=full > flow-backup-$(date +%Y%m%d).json
     # Optional redacted archive (secrets/hashes scrubbed; human-readable only, not restorable):
     docker compose exec -T flow /flow export --mode=redacted > flow-archive-redacted.json
     ```
2. **Restore on a brand-new server** (days or months later):
   - Start fresh `docker compose up -d`.
   - **Web UI**: Open the First-Run Setup Wizard → **Restore from Backup JSON** → upload `.json` → verify counts & confirm atomic restore → sign in with your original credentials.
   - **CLI**:
     ```bash
     docker compose exec -T flow /flow import < flow-backup-YYYYMMDD.json
     # To overwrite an already-initialized database explicitly:
     docker compose exec -T flow /flow import --force < flow-backup-YYYYMMDD.json
     ```

### Track B: Same-Architecture Full Directory Move (`pack-deploy.sh`)

For same-architecture (`x86_64` → `x86_64` or `arm64` → `arm64`) migration with `postgres:16-alpine`:

```bash
cd deploy
./scripts/pack-deploy.sh
# Strictly runs `docker compose down`, verifies PostgreSQL stopped cleanly,
# and creates flow-deploy-YYYYMMDD-HHMMSS.tar.gz + .sha256
```

Copy both files to the new server, verify `sha256sum -c`, extract, and run `docker compose up -d`.

---

## Local Development

**Requirements**: Go 1.27+, Node.js 22+, pnpm 10+, PostgreSQL 16 (optional for unit tests, which run against the full-parity in-memory store).

```bash
# Backend tests (race detector) & vet
make vet
make test-race

# Frontend typecheck, unit tests & production bundle
pnpm --dir web install --frozen-lockfile
pnpm --dir web typecheck
pnpm --dir web test
make web-build

# Build single static Go binary with embedded Web SPA
make build-embed
./bin/flow version

# Run locally against PostgreSQL 16
export FLOW_DATABASE_URL="postgres://flow:flow@127.0.0.1:5432/flow?sslmode=disable"
export FLOW_PUBLIC_URL="http://localhost:8080"
./bin/flow serve
```

---

## Security Highlights

- **Passwords & Tokens**: Argon2id password hashing; SHA-256 hashed Bearer tokens & one-time invite tokens (plaintext shown once); HttpOnly + SameSite=Lax (+ Secure) server-revocable web sessions with `Origin`/`Referer` + `X-Flow-CSRF` protection.
- **Strict Anti-Account-Takeover SSO**: OIDC / Google / Microsoft / GitHub validate identity only — never auto-merge by email, never bypass invite links or team/project scopes.
- **Hardened Boundaries**: Per-IP rate limiting on auth, failed Bearer attempts, backup exports, and setup/restore; init-only `409` lock on `/api/v1/setup/restore`; password re-auth on full backup exports; SSRF & DNS-rebinding protection on outbound webhooks; `security_audit_logs` on all privileged actions; read-only non-root distroless runtime container.
