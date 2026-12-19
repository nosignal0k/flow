import { Fragment, type ReactNode } from 'react';
import { cn } from '@/lib/cn';

const ALLOWED_PROTOCOLS = new Set(['http:', 'https:', 'mailto:']);

/**
 * Validates URLs against a strict protocol allowlist (http:, https:, mailto:).
 * Strips ASCII control characters / whitespace tricks like "java\tscript:".
 */
export function sanitizeLinkHref(rawUrl: string): string | null {
  // Remove leading/trailing whitespace and any ASCII control characters that browsers strip in URLs.
  const cleaned = rawUrl.trim().replace(/[\u0000-\u001F\u007F]+/g, '');
  if (!cleaned) {
    return null;
  }

  // Reject protocol-relative URLs (//evil.com) or scheme-less ambiguous paths.
  if (cleaned.startsWith('//')) {
    return null;
  }

  try {
    const parsed = new URL(cleaned);
    if (!ALLOWED_PROTOCOLS.has(parsed.protocol.toLowerCase())) {
      return null;
    }
    return parsed.href;
  } catch {
    return null;
  }
}

function renderInline(text: string, keyPrefix: string): ReactNode[] {
  // Combined tokenizer: inline code, markdown link, bold, strikethrough, italic, bare http(s) URL
  const pattern =
    /(`[^`]+`)|(\[([^\]]+)\]\(([^)\s]+(?:\s+"[^"]*")?)\))|(\*\*([^*]+)\*\*)|(~~([^~]+)~~)|(\*([^*\n]+)\*)|(https?:\/\/[^\s<>()]+)/g;

  const nodes: ReactNode[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let partIdx = 0;

  while ((match = pattern.exec(text)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(text.slice(lastIndex, match.index));
    }

    const key = `${keyPrefix}-${partIdx++}`;

    if (match[1]) {
      const codeContent = match[1].slice(1, -1);
      nodes.push(
        <code
          key={key}
          className="font-mono-code rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] px-1.5 py-0.5 text-[12px] text-[var(--ink-primary)] border border-[var(--border-subtle)]"
        >
          {codeContent}
        </code>,
      );
    } else if (match[2]) {
      const label = match[3] ?? '';
      const rawTarget = (match[4] ?? '').split(/\s+"/)[0] ?? '';
      const safeHref = sanitizeLinkHref(rawTarget);
      if (safeHref) {
        const isMailto = safeHref.startsWith('mailto:');
        nodes.push(
          <a
            key={key}
            href={safeHref}
            target={isMailto ? undefined : '_blank'}
            rel={isMailto ? undefined : 'noopener noreferrer'}
            className="text-[var(--accent-brand-ink)] underline underline-offset-2 hover:opacity-80 break-all"
          >
            {renderInline(label, `${key}-l`)}
          </a>,
        );
      } else {
        // Blocked protocol: render inert safe text, never an anchor.
        nodes.push(
          <span key={key} className="text-[var(--ink-secondary)]">
            {label}
          </span>,
        );
      }
    } else if (match[5]) {
      nodes.push(
        <strong key={key} className="font-semibold text-[var(--ink-primary)]">
          {renderInline(match[6] ?? '', `${key}-b`)}
        </strong>,
      );
    } else if (match[7]) {
      nodes.push(
        <del key={key} className="text-[var(--ink-muted)]">
          {renderInline(match[8] ?? '', `${key}-s`)}
        </del>,
      );
    } else if (match[9]) {
      nodes.push(
        <em key={key} className="italic">
          {renderInline(match[10] ?? '', `${key}-i`)}
        </em>,
      );
    } else if (match[11]) {
      const rawAuto = match[11].replace(/[.,;:!?)]+$/, '');
      const trailing = match[11].slice(rawAuto.length);
      const safeHref = sanitizeLinkHref(rawAuto);
      if (safeHref) {
        nodes.push(
          <Fragment key={key}>
            <a
              href={safeHref}
              target="_blank"
              rel="noopener noreferrer"
              className="text-[var(--accent-brand-ink)] underline underline-offset-2 hover:opacity-80 break-all"
            >
              {rawAuto}
            </a>
            {trailing}
          </Fragment>,
        );
      } else {
        nodes.push(match[11]);
      }
    }

    lastIndex = pattern.lastIndex;
  }

  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }

  return nodes;
}

interface SafeMarkdownProps {
  content: string;
  emptyPlaceholder?: string;
  className?: string;
}

/**
 * Pure-React zero-HTML Markdown renderer.
 * Never uses dangerouslySetInnerHTML; raw HTML is always escaped as plain text;
 * links strictly enforce http:/https:/mailto: allowlist.
 */
export function SafeMarkdown({ content, emptyPlaceholder, className }: SafeMarkdownProps) {
  const normalized = content.replace(/\r\n/g, '\n').trim();
  if (!normalized) {
    return emptyPlaceholder ? (
      <p className={cn('text-[13px] text-[var(--ink-muted)] italic', className)}>
        {emptyPlaceholder}
      </p>
    ) : null;
  }

  const lines = normalized.split('\n');
  const blocks: ReactNode[] = [];
  let i = 0;

  while (i < lines.length) {
    const line = lines[i] ?? '';

    if (line.trim() === '') {
      i += 1;
      continue;
    }

    // Fenced code block
    if (line.trim().startsWith('```')) {
      const start = i;
      const codeLines: string[] = [];
      i += 1;
      while (i < lines.length && !(lines[i] ?? '').trim().startsWith('```')) {
        codeLines.push(lines[i] ?? '');
        i += 1;
      }
      if (i < lines.length) {
        i += 1; // closing fence
      }
      blocks.push(
        <pre
          key={`code-${start}`}
          className="font-mono-code overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-subtle)] p-3 text-[12px] leading-5 text-[var(--ink-primary)]"
        >
          <code>{codeLines.join('\n')}</code>
        </pre>,
      );
      continue;
    }

    // Headings (#, ##, ###)
    const headingMatch = /^(#{1,3})\s+(.+)$/.exec(line);
    if (headingMatch) {
      const level = headingMatch[1]!.length;
      const text = headingMatch[2]!;
      const headingClass =
        level === 1
          ? 'text-[16px] font-semibold text-[var(--ink-primary)] pt-1'
          : level === 2
            ? 'text-[14.5px] font-semibold text-[var(--ink-primary)] pt-0.5'
            : 'text-[13.5px] font-semibold text-[var(--ink-primary)]';
      blocks.push(
        <p key={`h-${i}`} className={headingClass}>
          {renderInline(text, `h-${i}`)}
        </p>,
      );
      i += 1;
      continue;
    }

    // Blockquote
    if (line.trimStart().startsWith('> ')) {
      const start = i;
      const quoteLines: string[] = [];
      while (i < lines.length && (lines[i] ?? '').trimStart().startsWith('> ')) {
        quoteLines.push((lines[i] ?? '').trimStart().slice(2));
        i += 1;
      }
      blocks.push(
        <blockquote
          key={`bq-${start}`}
          className="border-l-2 border-[var(--border-strong)] pl-3 text-[13px] text-[var(--ink-secondary)] space-y-1"
        >
          {quoteLines.map((ql, idx) => (
            <p key={idx}>{renderInline(ql, `bq-${start}-${idx}`)}</p>
          ))}
        </blockquote>,
      );
      continue;
    }

    // Unordered list
    if (/^\s*[-*+]\s+/.test(line)) {
      const start = i;
      const items: string[] = [];
      while (i < lines.length && /^\s*[-*+]\s+/.test(lines[i] ?? '')) {
        items.push((lines[i] ?? '').replace(/^\s*[-*+]\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ul
          key={`ul-${start}`}
          className="list-disc pl-5 space-y-1 text-[13.5px] leading-6 text-[var(--ink-primary)]"
        >
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item, `ul-${start}-${idx}`)}</li>
          ))}
        </ul>,
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const start = i;
      const items: string[] = [];
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i] ?? '')) {
        items.push((lines[i] ?? '').replace(/^\s*\d+\.\s+/, ''));
        i += 1;
      }
      blocks.push(
        <ol
          key={`ol-${start}`}
          className="list-decimal pl-5 space-y-1 text-[13.5px] leading-6 text-[var(--ink-primary)]"
        >
          {items.map((item, idx) => (
            <li key={idx}>{renderInline(item, `ol-${start}-${idx}`)}</li>
          ))}
        </ol>,
      );
      continue;
    }

    // Paragraph (consecutive normal lines)
    const start = i;
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      (lines[i] ?? '').trim() !== '' &&
      !(lines[i] ?? '').trim().startsWith('```') &&
      !/^#{1,3}\s+/.test(lines[i] ?? '') &&
      !(lines[i] ?? '').trimStart().startsWith('> ') &&
      !/^\s*[-*+]\s+/.test(lines[i] ?? '') &&
      !/^\s*\d+\.\s+/.test(lines[i] ?? '')
    ) {
      paraLines.push(lines[i] ?? '');
      i += 1;
    }
    blocks.push(
      <p key={`p-${start}`} className="text-[13.5px] leading-6 text-[var(--ink-primary)] break-words">
        {paraLines.map((pl, idx) => (
          <Fragment key={idx}>
            {idx > 0 && <br />}
            {renderInline(pl, `p-${start}-${idx}`)}
          </Fragment>
        ))}
      </p>,
    );
  }

  return <div className={cn('space-y-2.5', className)}>{blocks}</div>;
}
