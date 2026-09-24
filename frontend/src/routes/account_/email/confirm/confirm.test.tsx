// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp, renderAppInBrowser, storedText } from '@/test/harness';

function pending(signedIn: boolean) {
  const api = fakeApi({
    signedIn,
    account: {
      pendingEmail: { email: 'ada@newdomain.example', expiresAt: '2026-09-13T10:00:00.000Z' },
      pendingEmailToken: 'hke_xyz',
    },
  });
  return api;
}

describe('account/email/confirm', () => {
  it('confirms with an explicit action, never on page load alone', async () => {
    const api = pending(true);
    renderApp(api, '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    // Merely rendering the page (as a mail scanner or a prefetch would) must
    // not spend the token.
    expect(api.find('POST', '/api/v1/account/email:confirm')).toHaveLength(0);
  });

  it('confirms and offers to return to the account page, signed in', async () => {
    const user = userEvent.setup();
    const api = pending(true);
    renderApp(api, '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    await user.click(screen.getByRole('button', { name: 'Confirm the change' }));

    await screen.findByRole('heading', { name: 'Email confirmed' });
    const [call] = api.find('POST', '/api/v1/account/email:confirm');
    expect(call.body).toEqual({ token: 'hke_xyz' });
    expect(api.session?.email).toBe('ada@newdomain.example');
    expect(api.account.pendingEmail).toBeNull();
    expect(screen.getByRole('link', { name: 'Go to your account' })).toBeInTheDocument();
  });

  it('works with no session on this browser', async () => {
    const user = userEvent.setup();
    const api = pending(false);
    renderApp(api, '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    await user.click(screen.getByRole('button', { name: 'Confirm the change' }));
    await screen.findByRole('heading', { name: 'Email confirmed' });
    expect(api.account.pendingEmail).toBeNull();
  });

  it('shows the dead-link message for a token that no longer resolves', async () => {
    const user = userEvent.setup();
    const api = pending(true);
    renderApp(api, '/account/email/confirm/does-not-exist');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    await user.click(screen.getByRole('button', { name: 'Confirm the change' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(
      screen.getByText('It may have been used already, replaced by a newer one, or expired.'),
    ).toBeInTheDocument();
  });
});

/**
 * The same link on a browser history, where the router sees the rewrite that
 * drops the token and has to be the one making it.
 */
describe('account/email/confirm, opened from an email on a browser history', () => {
  it('shows the page with no session, and no token anywhere afterwards', async () => {
    const api = pending(false);
    const app = renderAppInBrowser(api, '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    expect(screen.queryByRole('heading', { name: 'Sign in' })).not.toBeInTheDocument();
    expect(window.location.pathname).toBe('/account/email/confirm');
    expect(window.location.href).not.toContain('hke_xyz');
    expect(JSON.stringify(window.history.state ?? null)).not.toContain('hke_xyz');
    expect(JSON.stringify(app.location())).not.toContain('hke_xyz');
    expect(storedText()).not.toContain('hke_xyz');
    // Rendering alone never spends the token, browser history or not.
    expect(api.find('POST', '/api/v1/account/email:confirm')).toHaveLength(0);
  });

  it('opens for the browser that holds the session too', async () => {
    renderAppInBrowser(pending(true), '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    expect(window.location.pathname).toBe('/account/email/confirm');
  });

  it('still sends the token to the server when the button is pressed', async () => {
    const user = userEvent.setup();
    const api = pending(false);
    renderAppInBrowser(api, '/account/email/confirm/hke_xyz');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    await user.click(screen.getByRole('button', { name: 'Confirm the change' }));
    await screen.findByRole('heading', { name: 'Email confirmed' });
    const [call] = api.find('POST', '/api/v1/account/email:confirm');
    expect(call.body).toEqual({ token: 'hke_xyz' });
    expect(api.account.pendingEmail).toBeNull();
  });

  it('shows the dead-link panel for a token the server refuses', async () => {
    const user = userEvent.setup();
    renderAppInBrowser(pending(false), '/account/email/confirm/does-not-exist');
    await screen.findByRole('heading', { name: 'Confirm your email' });
    await user.click(screen.getByRole('button', { name: 'Confirm the change' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(window.location.pathname).toBe('/account/email/confirm');
  });

  it('shows the dead-link panel when the tokenless page is reloaded', async () => {
    // A reload arrives with the bare path and nothing else: the token is not
    // recoverable, by design, and the person opens the link in the mail again.
    renderAppInBrowser(pending(false), '/account/email/confirm');
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(screen.queryByRole('heading', { name: 'Confirm your email' })).not.toBeInTheDocument();
  });
});
