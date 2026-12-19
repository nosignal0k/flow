import { useState } from 'react';
import { Check, Copy } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import { cn } from '@/lib/cn';

interface CopyFieldProps {
  value: string;
  className?: string;
}

export function CopyField({ value, className }: CopyFieldProps) {
  const { t } = useTranslation();
  const [copied, setCopied] = useState(false);

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      // Fallback: select via temporary input
      const input = document.createElement('input');
      input.value = value;
      document.body.appendChild(input);
      input.select();
      document.execCommand('copy');
      document.body.removeChild(input);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    }
  }

  return (
    <div
      className={cn(
        'flex items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-2',
        className,
      )}
    >
      <code className="font-mono-code min-w-0 flex-1 overflow-x-auto whitespace-nowrap px-1.5 text-[12.5px] text-[var(--ink-primary)] select-all">
        {value}
      </code>
      <Button variant="secondary" size="sm" onClick={() => void handleCopy()}>
        {copied ? (
          <>
            <Check className="h-3.5 w-3.5 text-[var(--status-success)]" />
            {t('common.copied')}
          </>
        ) : (
          <>
            <Copy className="h-3.5 w-3.5" />
            {t('common.copy')}
          </>
        )}
      </Button>
    </div>
  );
}
