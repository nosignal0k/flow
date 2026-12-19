import {
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
  forwardRef,
} from 'react';
import { cn } from '@/lib/cn';

const BASE_CONTROL_CLASSES =
  'w-full rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-3 text-[13.5px] text-[var(--ink-primary)] placeholder:text-[var(--ink-muted)] transition-colors duration-100 focus:border-[var(--border-focus)] focus:outline-none disabled:bg-[var(--surface-subtle)] disabled:text-[var(--ink-muted)]';

export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(
  function Input({ className, ...props }, ref) {
    return <input ref={ref} className={cn(BASE_CONTROL_CLASSES, 'h-9', className)} {...props} />;
  },
);

export const Textarea = forwardRef<
  HTMLTextAreaElement,
  TextareaHTMLAttributes<HTMLTextAreaElement>
>(function Textarea({ className, ...props }, ref) {
  return (
    <textarea
      ref={ref}
      className={cn(BASE_CONTROL_CLASSES, 'py-2 min-h-[84px] resize-y', className)}
      {...props}
    />
  );
});

export const Select = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(
  function Select({ className, children, ...props }, ref) {
    return (
      <select ref={ref} className={cn(BASE_CONTROL_CLASSES, 'h-9 pr-8', className)} {...props}>
        {children}
      </select>
    );
  },
);

interface FieldProps {
  label: string;
  htmlFor?: string;
  hint?: string;
  error?: string;
  required?: boolean;
  optionalLabel?: string;
  children: ReactNode;
  className?: string;
}

export function Field({
  label,
  htmlFor,
  hint,
  error,
  required,
  optionalLabel,
  children,
  className,
}: FieldProps) {
  return (
    <div className={cn('space-y-1.5', className)}>
      <div className="flex items-baseline justify-between gap-2">
        <label
          htmlFor={htmlFor}
          className="text-[13px] font-medium text-[var(--ink-primary)]"
        >
          {label}
          {required && <span className="ml-0.5 text-[var(--status-danger)]">*</span>}
        </label>
        {optionalLabel && (
          <span className="text-[12px] text-[var(--ink-muted)]">{optionalLabel}</span>
        )}
      </div>
      {children}
      {error ? (
        <p className="text-[12px] text-[var(--status-danger)]" role="alert">
          {error}
        </p>
      ) : hint ? (
        <p className="text-[12px] text-[var(--ink-muted)]">{hint}</p>
      ) : null}
    </div>
  );
}
