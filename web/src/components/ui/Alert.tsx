import type { ReactNode } from 'react';
import { AlertCircle, CheckCircle2, Info, TriangleAlert } from 'lucide-react';
import { cn } from '@/lib/cn';

type AlertTone = 'error' | 'warning' | 'info' | 'success';

const STYLES: Record<AlertTone, string> = {
  error:
    'bg-[var(--status-danger-subtle)] border-[var(--status-danger-border)] text-[var(--status-danger)]',
  warning:
    'bg-[var(--status-warning-subtle)] border-[var(--status-warning-border)] text-[var(--status-warning)]',
  info:
    'bg-[var(--status-info-subtle)] border-[var(--status-info-border)] text-[var(--status-info)]',
  success:
    'bg-[var(--status-success-subtle)] border-[var(--status-success-border)] text-[var(--status-success)]',
};

const ICONS: Record<AlertTone, typeof AlertCircle> = {
  error: AlertCircle,
  warning: TriangleAlert,
  info: Info,
  success: CheckCircle2,
};

interface AlertProps {
  tone?: AlertTone;
  title?: string;
  children: ReactNode;
  className?: string;
}

export function Alert({ tone = 'error', title, children, className }: AlertProps) {
  const Icon = ICONS[tone];
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={cn(
        'flex items-start gap-2.5 rounded-[var(--radius-md)] border px-3 py-2.5 text-[13px]',
        STYLES[tone],
        className,
      )}
    >
      <Icon className="mt-0.5 h-4 w-4 shrink-0" aria-hidden="true" />
      <div className="min-w-0 flex-1 space-y-0.5">
        {title && <p className="font-medium leading-5">{title}</p>}
        <div className="text-[var(--ink-primary)]/90">{children}</div>
      </div>
    </div>
  );
}
