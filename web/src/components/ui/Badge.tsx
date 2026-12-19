import type { HTMLAttributes } from 'react';
import { cn } from '@/lib/cn';
import { type CardRoleVisual, ROLE_TOKEN_VARS } from '@/theme/theme';

export type BadgeTone = 'neutral' | 'brand' | 'success' | 'warning' | 'danger';

const TONE_CLASSES: Record<BadgeTone, string> = {
  neutral:
    'bg-[var(--surface-subtle)] text-[var(--ink-secondary)] border-[var(--border-subtle)]',
  brand:
    'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)] border-[var(--accent-brand-border)]',
  success:
    'bg-[var(--status-success-subtle)] text-[var(--status-success)] border-[var(--status-success-border)]',
  warning:
    'bg-[var(--status-warning-subtle)] text-[var(--status-warning)] border-[var(--status-warning-border)]',
  danger:
    'bg-[var(--status-danger-subtle)] text-[var(--status-danger)] border-[var(--status-danger-border)]',
};

interface BadgeProps extends HTMLAttributes<HTMLSpanElement> {
  tone?: BadgeTone;
}

export function Badge({ tone = 'neutral', className, children, ...props }: BadgeProps) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11.5px] font-medium leading-4 whitespace-nowrap',
        TONE_CLASSES[tone],
        className,
      )}
      {...props}
    >
      {children}
    </span>
  );
}

interface RolePillProps {
  role: CardRoleVisual;
  label: string;
  className?: string;
}

export function RolePill({ role, label, className }: RolePillProps) {
  const vars = ROLE_TOKEN_VARS[role];
  return (
    <span
      style={{
        backgroundColor: vars.badge,
        color: vars.text,
        borderColor: vars.border,
      }}
      className={cn(
        'inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[12px] font-medium whitespace-nowrap',
        className,
      )}
    >
      <span
        style={{ backgroundColor: vars.bar }}
        className="h-1.5 w-1.5 rounded-full shrink-0"
        aria-hidden="true"
      />
      {label}
    </span>
  );
}
