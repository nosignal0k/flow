import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { SafeMarkdown, sanitizeLinkHref } from '@/components/ui/SafeMarkdown';

describe('SafeMarkdown XSS protection & URL protocol allowlist', () => {
  it('allows only http:, https:, and mailto: URLs', () => {
    expect(sanitizeLinkHref('https://example.com/docs?a=1')).toBe('https://example.com/docs?a=1');
    expect(sanitizeLinkHref('http://localhost:8080/api/docs')).toBe('http://localhost:8080/api/docs');
    expect(sanitizeLinkHref('mailto:team@example.com')).toBe('mailto:team@example.com');

    // Disallowed schemes & obfuscation tricks
    expect(sanitizeLinkHref('javascript:alert(1)')).toBeNull();
    expect(sanitizeLinkHref('JAVASCRIPT:alert(1)')).toBeNull();
    expect(sanitizeLinkHref('  java\tscript:alert(1)')).toBeNull();
    expect(sanitizeLinkHref('java\nscript:alert(1)')).toBeNull();
    expect(sanitizeLinkHref('data:text/html,<script>alert(1)</script>')).toBeNull();
    expect(sanitizeLinkHref('vbscript:msgbox(1)')).toBeNull();
    expect(sanitizeLinkHref('file:///etc/passwd')).toBeNull();
    expect(sanitizeLinkHref('//evil.example/payload')).toBeNull();
  });

  it('escapes raw HTML tags as harmless text nodes with zero script/img/svg injection', () => {
    const xssPayload = [
      '<script>window.__xss=1</script>',
      '<img src=x onerror="alert(1)" />',
      '<svg onload="alert(2)"></svg>',
      'Safe **bold** and `inline_code`.',
    ].join('\n\n');

    const { container } = render(<SafeMarkdown content={xssPayload} />);

    expect(container.querySelector('script')).toBeNull();
    expect(container.querySelector('img')).toBeNull();
    expect(container.querySelector('svg')).toBeNull();
    expect(container.textContent).toContain('<script>window.__xss=1</script>');
    expect(screen.getByText('bold').tagName).toBe('STRONG');
    expect(screen.getByText('inline_code').tagName).toBe('CODE');
  });

  it('renders safe external links with noopener noreferrer and neutralizes javascript: links', () => {
    const md = [
      'Read [Spec](https://flow.example.com/spec) and [Email](mailto:ops@flow.example.com).',
      'Blocked [BadJS](javascript:alert(1)) and [BadData](data:text/html,boom).',
    ].join('\n');

    const { container } = render(<SafeMarkdown content={md} />);

    const specLink = screen.getByRole('link', { name: 'Spec' });
    expect(specLink).toHaveAttribute('href', 'https://flow.example.com/spec');
    expect(specLink).toHaveAttribute('target', '_blank');
    expect(specLink).toHaveAttribute('rel', 'noopener noreferrer');

    const mailLink = screen.getByRole('link', { name: 'Email' });
    expect(mailLink).toHaveAttribute('href', 'mailto:ops@flow.example.com');

    // Disallowed protocols must never become anchor tags
    const allLinks = container.querySelectorAll('a');
    expect(allLinks).toHaveLength(2);
    expect(screen.getByText('BadJS').tagName).toBe('SPAN');
    expect(screen.getByText('BadData').tagName).toBe('SPAN');
  });
});
