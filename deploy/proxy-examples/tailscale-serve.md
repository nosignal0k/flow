# Tailscale Serve Deployment Guide

[Tailscale Serve](https://tailscale.com/kb/1312/serve) exposes your self-hosted `flow` instance over automatic HTTPS (`https://<machine>.<tailnet>.ts.net`) strictly to devices inside your Tailnet — with zero public ports and zero manual TLS certificates.

## 1. Configure `deploy/.env`

```env
FLOW_PUBLIC_URL=https://flow-vps.tail12345.ts.net
FLOW_BIND_HOST=127.0.0.1
FLOW_PORT=8080
FLOW_TRUSTED_PROXIES=127.0.0.1/32,::1/128,172.16.0.0/12
FLOW_FORCE_SECURE_COOKIE=true
```

Start the stack:

```bash
cd deploy
docker compose up -d
```

## 2. Expose Privately via `tailscale serve`

```bash
# Proxy HTTPS :443 on your Tailnet hostname directly to local flow:8080
tailscale serve --bg http://127.0.0.1:8080

# Verify active Tailscale Serve status
tailscale serve status
```

`tailscale serve` natively supports HTTP/1.1 streaming for both SSE (`/api/v1/events`) and Streamable HTTP MCP (`/mcp`).

## 3. Optional: Private Web UI + Public Agent API/MCP

If your team accesses the Web UI strictly over Tailscale, while an external cloud LLM Agent needs HTTPS access to `/api/v1/*` and `/mcp`:

1. Keep `tailscale serve --bg http://127.0.0.1:8080` for private team browser access.
2. Put [nginx-split-agent.conf](./nginx-split-agent.conf) or [cloudflare-tunnel.yml](./cloudflare-tunnel.yml) (Option B) on a public Agent hostname forwarding **only** `/api/` (excluding `/api/v1/setup/` and `/api/v1/admin/backup/`) and `/mcp`.
3. Add the Agent hostname to `FLOW_ALLOWED_ORIGINS` only if browser clients call it (Bearer-authenticated API/MCP Agents do not require CORS or CSRF headers).
4. Issue an Agent Bearer Token (`flow_agt_...`) in `flow` and point your MCP client at `https://<agent-host>/mcp`.
