import type { OAuthProviderId } from '@/api/types';
import { KeyRound } from 'lucide-react';

export function ProviderIcon({ provider }: { provider: OAuthProviderId }) {
  switch (provider) {
    case 'google':
      return (
        <svg className="h-4 w-4 shrink-0" viewBox="0 0 24 24" aria-hidden="true">
          <path
            fill="currentColor"
            d="M21.35 11.1h-9.18v2.98h5.27c-.23 1.48-1.69 4.35-5.27 4.35-3.17 0-5.76-2.63-5.76-5.87s2.59-5.87 5.76-5.87c1.81 0 3.02.77 3.71 1.43l2.53-2.44C16.79 4.16 14.7 3.2 12.17 3.2 7.21 3.2 3.2 7.21 3.2 12.16s4.01 8.96 8.97 8.96c5.18 0 8.61-3.64 8.61-8.77 0-.59-.06-1.03-.13-1.25z"
          />
        </svg>
      );
    case 'microsoft':
      return (
        <svg className="h-4 w-4 shrink-0" viewBox="0 0 24 24" aria-hidden="true">
          <rect x="3" y="3" width="8.5" height="8.5" fill="currentColor" opacity="0.9" />
          <rect x="12.5" y="3" width="8.5" height="8.5" fill="currentColor" opacity="0.7" />
          <rect x="3" y="12.5" width="8.5" height="8.5" fill="currentColor" opacity="0.7" />
          <rect x="12.5" y="12.5" width="8.5" height="8.5" fill="currentColor" opacity="0.5" />
        </svg>
      );
    case 'github':
      return (
        <svg className="h-4 w-4 shrink-0" viewBox="0 0 24 24" aria-hidden="true">
          <path
            fill="currentColor"
            d="M12 2.25A9.75 9.75 0 0 0 8.92 21.2c.49.09.67-.21.67-.47 0-.23-.01-.85-.01-1.67-2.72.59-3.3-1.31-3.3-1.31-.44-1.13-1.09-1.43-1.09-1.43-.89-.61.07-.6.07-.6.98.07 1.5 1.01 1.5 1.01.88 1.5 2.3 1.07 2.86.82.09-.63.34-1.07.62-1.31-2.17-.25-4.46-1.09-4.46-4.84 0-1.07.38-1.94 1.01-2.63-.1-.25-.44-1.24.1-2.59 0 0 .82-.26 2.69 1a9.35 9.35 0 0 1 4.9 0c1.87-1.26 2.69-1 2.69-1 .54 1.35.2 2.34.1 2.59.63.69 1.01 1.56 1.01 2.63 0 3.76-2.29 4.59-4.47 4.83.35.3.66.9.66 1.82 0 1.31-.01 2.37-.01 2.69 0 .26.18.57.68.47A9.75 9.75 0 0 0 12 2.25z"
          />
        </svg>
      );
    default:
      return <KeyRound className="h-4 w-4 shrink-0" aria-hidden="true" />;
  }
}
