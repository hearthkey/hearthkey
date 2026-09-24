// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp, renderAppInBrowser, storedText } from '@/test/harness';

function pendingReset(signedIn = false) {
  const api = fakeApi({ signedIn });
  api.passwordResets.push({ token: 'hkr_xyz', status: 'pending' });
  return api;
}

describe('reset-password', () => {
  it('changes the password and points back to sign in', async () => {
    const user = userEvent.setup();
    const api = pendingReset();
    renderApp(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });

    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));

    await screen.findByRole('heading', { name: 'Password changed' });
    const [call] = api.find('POST', '/api/v1/auth/password/reset');
    expect(call.body).toEqual({ token: 'hkr_xyz', newPassword: 'correct horse battery' });
    expect(api.passwordResets[0].status).toBe('used');
    expect(screen.getByRole('link', { name: 'Go to sign in' })).toBeInTheDocument();
  });

  it('refuses mismatched passwords before asking the server', async () => {
    const user = userEvent.setup();
    const api = pendingReset();
    renderApp(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse');
    expect(await screen.findByText('The passwords do not match.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Change password' })).toBeDisabled();
    expect(api.find('POST', '/api/v1/auth/password/reset')).toHaveLength(0);
  });

  it('shows the form for a token that was never valid, and the dead-link message only once tried', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    renderApp(api, '/reset-password/does-not-exist');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(
      screen.getByText('It may have been used already, replaced by a newer one, or expired.'),
    ).toBeInTheDocument();
  });

  it('shows the same dead-link message for an expired token', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.passwordResets.push({ token: 'hkr_xyz', status: 'expired' });
    renderApp(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
  });

  it('shows the same dead-link message for an already-used token', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.passwordResets.push({ token: 'hkr_xyz', status: 'used' });
    renderApp(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
  });
});

/**
 * The same link on a browser history, where the router sees the rewrite that
 * drops the token and has to be the one making it.
 */
describe('reset-password, opened from an email on a browser history', () => {
  it('shows the form with no session, and no token anywhere afterwards', async () => {
    const app = renderAppInBrowser(pendingReset(), '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    expect(screen.queryByRole('heading', { name: 'Sign in' })).not.toBeInTheDocument();
    expect(window.location.pathname).toBe('/reset-password');
    expect(window.location.href).not.toContain('hkr_xyz');
    expect(JSON.stringify(window.history.state ?? null)).not.toContain('hkr_xyz');
    expect(JSON.stringify(app.location())).not.toContain('hkr_xyz');
    expect(storedText()).not.toContain('hkr_xyz');
  });

  it('opens for a visitor who is already signed in', async () => {
    renderAppInBrowser(pendingReset(true), '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    expect(window.location.pathname).toBe('/reset-password');
  });

  it('still sends the token to the server when the form is submitted', async () => {
    const user = userEvent.setup();
    const api = pendingReset();
    renderAppInBrowser(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));
    await screen.findByRole('heading', { name: 'Password changed' });
    const [call] = api.find('POST', '/api/v1/auth/password/reset');
    expect(call.body).toEqual({ token: 'hkr_xyz', newPassword: 'correct horse battery' });
    expect(api.passwordResets[0].status).toBe('used');
  });

  it('shows the dead-link panel for a token the server refuses', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.passwordResets.push({ token: 'hkr_xyz', status: 'used' });
    renderAppInBrowser(api, '/reset-password/hkr_xyz');
    await screen.findByRole('heading', { name: 'Choose a new password' });
    await user.type(screen.getByLabelText('Password'), 'correct horse battery');
    await user.type(screen.getByLabelText('Password again'), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: 'Change password' }));
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(window.location.pathname).toBe('/reset-password');
  });

  it('shows the dead-link panel when the tokenless page is reloaded', async () => {
    // A reload arrives with the bare path and nothing else: the token is not
    // recoverable, by design, and the person opens the link in the mail again.
    renderAppInBrowser(pendingReset(), '/reset-password');
    await screen.findByRole('heading', { name: 'This link no longer works' });
    expect(
      screen.queryByRole('heading', { name: 'Choose a new password' }),
    ).not.toBeInTheDocument();
  });
});
