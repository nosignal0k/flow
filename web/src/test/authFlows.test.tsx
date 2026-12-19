import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import i18n from '@/i18n';
import { LoginPage } from '@/features/auth/LoginPage';
import { SetupWizardPage } from '@/features/auth/SetupWizardPage';

function renderWithProviders(initialEntry: string, element: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="*" element={element} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('Auth & Setup pages', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('renders dynamic SSO provider buttons and oauth_not_linked alert on LoginPage', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          initialized: true,
          default_timezone: 'Asia/Shanghai',
          oauth_providers: [
            { id: 'github', display_name: 'GitHub' },
            { id: 'google', display_name: 'Google' },
          ],
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      ),
    );

    renderWithProviders('/login?error=oauth_not_linked', <LoginPage />);

    expect(screen.getByRole('heading', { name: 'Sign in to flow' })).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(/not linked to an existing flow account/i);

    await waitFor(() => {
      expect(screen.getByRole('link', { name: /Continue with GitHub/i })).toHaveAttribute(
        'href',
        '/api/v1/auth/oauth/github/start?mode=login&redirect_to=%2Finbox',
      );
      expect(screen.getByRole('link', { name: /Continue with Google/i })).toBeInTheDocument();
    });
  });

  it('renders both New Instance and Restore from Backup tabs on SetupWizardPage', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          initialized: false,
          default_timezone: 'Asia/Shanghai',
          oauth_providers: [],
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      ),
    );

    renderWithProviders('/setup', <SetupWizardPage />);

    expect(screen.getByRole('heading', { name: 'Initialize flow' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'New instance' })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: 'Restore from backup' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Initialize instance' })).toBeInTheDocument();
  });
});
