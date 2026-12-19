import { cn } from '@/lib/cn';

interface FlowLogoProps {
  compact?: boolean;
  inverted?: boolean;
  className?: string;
}

export function FlowLogo({ compact = false, inverted = false, className }: FlowLogoProps) {
  return (
    <span className={cn('inline-flex items-center gap-2.5 select-none', className)}>
      <svg
        width="24"
        height="24"
        viewBox="0 0 32 32"
        aria-hidden="true"
        className="shrink-0"
      >
        <rect
          width="32"
          height="32"
          rx="7"
          fill={inverted ? 'rgba(78, 147, 255, 0.22)' : 'var(--accent-brand)'}
          stroke={inverted ? 'rgba(147, 197, 253, 0.45)' : 'none'}
          strokeWidth={inverted ? '1.2' : '0'}
        />
        <path
          d="M8.5 11.5h10.5a4.5 4.5 0 0 1 0 9h-2.5"
          fill="none"
          stroke="#FFFFFF"
          strokeWidth="2.5"
          strokeLinecap="round"
        />
        <path
          d="M23.5 20.5H13a4.5 4.5 0 0 1 0-9h2.5"
          fill="none"
          stroke={inverted ? '#93C5FD' : '#BFDBFE'}
          strokeWidth="2.5"
          strokeLinecap="round"
        />
        <circle cx="16" cy="16" r="2.1" fill="#FFFFFF" />
      </svg>
      {!compact && (
        <span
          className={cn(
            'text-[16px] font-semibold tracking-[-0.03em]',
            inverted ? 'text-[var(--identity-ink)]' : 'text-[var(--ink-primary)]',
          )}
        >
          flow
        </span>
      )}
    </span>
  );
}
