import { useState } from 'react';
import { Check, Copy, ExternalLink, KeyRound, ShieldCheck, Terminal, Wrench } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { CopyField } from '@/components/ui/CopyField';

const MCP_TOOLS_GROUPS = {
  read: [
    'flow_get_me',
    'flow_list_inbox',
    'flow_list_tasks',
    'flow_search_tasks',
    'flow_get_task',
    'flow_get_session_messages',
  ],
  tasks: [
    'flow_create_task',
    'flow_update_task',
    'flow_manage_checklist',
    'flow_manage_task_members',
    'flow_task_lifecycle',
  ],
  session: [
    'flow_send_message',
    'flow_reply_inbox_item',
    'flow_acknowledge_inbox_item',
    'flow_recall_message',
    'flow_request_review',
    'flow_approve_review',
    'flow_reject_review',
    'flow_request_handover',
    'flow_accept_handover',
    'flow_reject_handover',
  ],
} as const;

const MCP_RESOURCES = ['flow://inbox', 'flow://tasks/{id}', 'flow://openapi'] as const;

const HMAC_HEADERS = [
  'X-Flow-Event',
  'X-Flow-Delivery',
  'X-Flow-Timestamp',
  'X-Flow-Signature',
] as const;

function CodeBlock({ code, copyLabel, copiedLabel }: { code: string; copyLabel: string; copiedLabel: string }) {
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(code);
    } catch {
      const textarea = document.createElement('textarea');
      textarea.value = code;
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      document.body.removeChild(textarea);
    }
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1800);
  }

  return (
    <div className="relative rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] overflow-hidden">
      <div className="absolute right-2 top-2">
        <Button variant="secondary" size="sm" onClick={() => void handleCopy()}>
          {copied ? (
            <>
              <Check className="h-3.5 w-3.5 text-[var(--status-success)]" />
              {copiedLabel}
            </>
          ) : (
            <>
              <Copy className="h-3.5 w-3.5" />
              {copyLabel}
            </>
          )}
        </Button>
      </div>
      <pre className="font-mono-code overflow-x-auto p-3.5 pr-24 text-[12px] leading-5 text-[var(--ink-primary)]">
        <code>{code}</code>
      </pre>
    </div>
  );
}

export function AgentIntegrationsSection() {
  const { t } = useTranslation();
  const navigate = useNavigate();

  const origin =
    typeof window !== 'undefined' && window.location?.origin
      ? window.location.origin
      : 'http://localhost:8080';

  const restBaseUrl = `${origin}/api/v1`;
  const mcpUrl = `${origin}/mcp`;

  const mcpClientConfig = JSON.stringify(
    {
      mcpServers: {
        flow: {
          type: 'http',
          url: mcpUrl,
          headers: {
            Authorization: 'Bearer <YOUR_FLOW_API_TOKEN>',
          },
        },
      },
    },
    null,
    2,
  );

  const hmacSnippet = `import crypto from 'node:crypto';

export function verifyFlowSignature(
  secret: string,
  timestamp: string,
  rawBody: string,
  signatureHeader: string,
): boolean {
  const expected =
    'sha256=' +
    crypto
      .createHmac('sha256', secret)
      .update(\`\${timestamp}.\${rawBody}\`)
      .digest('hex');

  const a = Buffer.from(signatureHeader, 'utf8');
  const b = Buffer.from(expected, 'utf8');
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}`;

  return (
    <div className="space-y-8 max-w-[820px]">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('settings.integrations.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {t('settings.integrations.subtitle')}
          </p>
        </div>

        <Button
          variant="secondary"
          size="sm"
          onClick={() => navigate('/settings?tab=tokens')}
        >
          <KeyRound className="h-3.5 w-3.5" />
          {t('settings.integrations.openTokensButton')}
        </Button>
      </div>

      {/* REST API & OpenAPI 3.1 */}
      <section className="space-y-3 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4">
        <div className="flex items-center gap-2">
          <Terminal className="h-4 w-4 text-[var(--accent-brand)]" />
          <h3 className="text-[14.5px] font-semibold text-[var(--ink-primary)]">
            {t('settings.integrations.restTitle')}
          </h3>
        </div>
        <p className="text-[13px] text-[var(--ink-secondary)]">
          {t('settings.integrations.restDesc')}
        </p>

        <div className="space-y-1.5">
          <p className="text-[12px] font-medium text-[var(--ink-muted)]">
            {t('settings.integrations.restBaseLabel')}
          </p>
          <CopyField value={restBaseUrl} />
        </div>

        <div className="flex flex-wrap gap-2 pt-1">
          <a
            href="/api/docs"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)] px-3 text-[12.5px] font-medium text-[var(--accent-brand-ink)] hover:bg-[var(--surface-hover)]"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            {t('settings.integrations.openDocsLink')}
          </a>
          <a
            href="/api/openapi.json"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex h-8 items-center gap-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)] px-3 text-[12.5px] font-medium text-[var(--ink-primary)] hover:bg-[var(--surface-hover)]"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            {t('settings.integrations.openSpecLink')}
          </a>
        </div>
      </section>

      {/* Streamable HTTP MCP */}
      <section className="space-y-4 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4">
        <div className="flex items-center gap-2">
          <Wrench className="h-4 w-4 text-[var(--accent-brand)]" />
          <h3 className="text-[14.5px] font-semibold text-[var(--ink-primary)]">
            {t('settings.integrations.mcpTitle')}
          </h3>
        </div>
        <p className="text-[13px] text-[var(--ink-secondary)]">
          {t('settings.integrations.mcpDesc')}
        </p>

        <div className="space-y-1.5">
          <p className="text-[12px] font-medium text-[var(--ink-muted)]">
            {t('settings.integrations.mcpEndpointLabel')}
          </p>
          <CopyField value={mcpUrl} />
        </div>

        <div className="space-y-1.5">
          <p className="text-[12px] font-medium text-[var(--ink-muted)]">
            {t('settings.integrations.mcpConfigLabel')}
          </p>
          <CodeBlock
            code={mcpClientConfig}
            copyLabel={t('common.copy')}
            copiedLabel={t('common.copied')}
          />
        </div>

        <div className="space-y-3 pt-1">
          <p className="text-[13px] font-semibold text-[var(--ink-primary)]">
            {t('settings.integrations.mcpToolsHeading')}
          </p>

          <div className="space-y-2.5 text-[12px]">
            <div className="space-y-1">
              <p className="font-medium text-[var(--ink-secondary)]">
                {t('settings.integrations.mcpToolsRead')}
              </p>
              <div className="flex flex-wrap gap-1.5">
                {MCP_TOOLS_GROUPS.read.map((tool) => (
                  <Badge key={tool} tone="neutral" className="font-mono-code">
                    {tool}
                  </Badge>
                ))}
              </div>
            </div>

            <div className="space-y-1">
              <p className="font-medium text-[var(--ink-secondary)]">
                {t('settings.integrations.mcpToolsTasks')}
              </p>
              <div className="flex flex-wrap gap-1.5">
                {MCP_TOOLS_GROUPS.tasks.map((tool) => (
                  <Badge key={tool} tone="neutral" className="font-mono-code">
                    {tool}
                  </Badge>
                ))}
              </div>
            </div>

            <div className="space-y-1">
              <p className="font-medium text-[var(--ink-secondary)]">
                {t('settings.integrations.mcpToolsSession')}
              </p>
              <div className="flex flex-wrap gap-1.5">
                {MCP_TOOLS_GROUPS.session.map((tool) => (
                  <Badge key={tool} tone="neutral" className="font-mono-code">
                    {tool}
                  </Badge>
                ))}
              </div>
            </div>
          </div>

          <div className="space-y-1.5 pt-1">
            <p className="text-[13px] font-semibold text-[var(--ink-primary)]">
              {t('settings.integrations.mcpResourcesHeading')}
            </p>
            <div className="flex flex-wrap gap-1.5">
              {MCP_RESOURCES.map((res) => (
                <Badge key={res} tone="brand" className="font-mono-code">
                  {res}
                </Badge>
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* Webhook HMAC-SHA256 Verification */}
      <section className="space-y-3 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4">
        <div className="flex items-center gap-2">
          <ShieldCheck className="h-4 w-4 text-[var(--accent-brand)]" />
          <h3 className="text-[14.5px] font-semibold text-[var(--ink-primary)]">
            {t('settings.integrations.hmacTitle')}
          </h3>
        </div>
        <p className="text-[13px] text-[var(--ink-secondary)]">
          {t('settings.integrations.hmacDesc')}
        </p>

        <div className="space-y-1.5">
          <p className="text-[12px] font-medium text-[var(--ink-muted)]">
            {t('settings.integrations.hmacHeadersLabel')}
          </p>
          <div className="flex flex-wrap gap-1.5">
            {HMAC_HEADERS.map((h) => (
              <Badge key={h} tone="neutral" className="font-mono-code">
                {h}
              </Badge>
            ))}
          </div>
        </div>

        <div className="space-y-1.5">
          <p className="text-[12px] font-medium text-[var(--ink-muted)]">
            {t('settings.integrations.hmacExampleLabel')}
          </p>
          <CodeBlock
            code={hmacSnippet}
            copyLabel={t('common.copy')}
            copiedLabel={t('common.copied')}
          />
        </div>
      </section>
    </div>
  );
}
