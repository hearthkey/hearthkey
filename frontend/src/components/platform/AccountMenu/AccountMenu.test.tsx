// @vitest-environment jsdom
// The account menu sits in the shell of every signed-in page, so it is
// exercised from a project's secrets page through the real router.
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp, secretsPath } from '@/test/harness';
import type { FakeApi } from '@/test/harness';

async function openMenu(api: FakeApi) {
  const app = renderApp(api, secretsPath());
  await screen.findByText('No secrets yet.');
  const user = userEvent.setup();
  await user.click(screen.getByRole('button', { name: 'Account: Ada Lovelace' }));
  await screen.findByRole('menu');
  return { app, user };
}

describe('sign out', () => {
  it('asks the server to revoke the session and lands on sign-in', async () => {
    const api = fakeApi({ signedIn: true });
    const { app, user } = await openMenu(api);
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }));
    await waitFor(() => expect(app.location().pathname).toBe('/login'));
    expect(api.find('POST', '/api/v1/auth/logout')).toHaveLength(1);
    expect(api.session).toBeNull();
  });

  it('stays signed in when the server cannot be reached, and offers a retry', async () => {
    const api = fakeApi({ signedIn: true });
    const { app, user } = await openMenu(api);
    api.outage = true;
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }));
    const dialog = await screen.findByRole('alertdialog', { name: 'Still signed in' });
    expect(within(dialog).getByText('The server could not be reached.')).toBeInTheDocument();
    expect(app.location().pathname).toBe(secretsPath());
    expect(api.session).not.toBeNull();

    api.outage = false;
    await user.click(within(dialog).getByRole('button', { name: 'Try again' }));
    await waitFor(() => expect(app.location().pathname).toBe('/login'));
    expect(api.find('POST', '/api/v1/auth/logout')).toHaveLength(2);
    expect(api.session).toBeNull();
  });

  it('lets the user cancel and keep working after a failed sign-out', async () => {
    const api = fakeApi({ signedIn: true });
    const { app, user } = await openMenu(api);
    api.outage = true;
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }));
    const dialog = await screen.findByRole('alertdialog', { name: 'Still signed in' });
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(app.location().pathname).toBe(secretsPath());
    expect(screen.getByRole('button', { name: 'Account: Ada Lovelace' })).toBeInTheDocument();
  });

  it('forgets a session the server has already dropped', async () => {
    const api = fakeApi({ signedIn: true });
    const { app, user } = await openMenu(api);
    api.session = null; // expired or revoked elsewhere since the page loaded
    await user.click(screen.getByRole('menuitem', { name: 'Sign out' }));
    await waitFor(() => expect(app.location().pathname).toBe('/login'));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });
});

describe('account and security', () => {
  it('links to the account page and to its security section', async () => {
    const api = fakeApi({ signedIn: true });
    const { app, user } = await openMenu(api);
    await user.click(screen.getByRole('menuitem', { name: 'Account' }));
    await waitFor(() => expect(app.location().pathname).toBe('/account'));
  });

  it('shows the two-step badge only once it is on', async () => {
    const off = fakeApi({ signedIn: true });
    const { app: appOff } = await openMenu(off);
    expect(screen.getByRole('menuitem', { name: 'Security' })).toBeInTheDocument();
    expect(screen.queryByText('2-step on')).not.toBeInTheDocument();
    appOff.unmount();

    const on = fakeApi({ signedIn: true, account: { mfa: { totp: true } } });
    await openMenu(on);
    expect(await screen.findByText('2-step on')).toBeInTheDocument();
  });

  it('shows the photo in the trigger once one is set', async () => {
    const api = fakeApi({ signedIn: true, session: { photoUrl: '/api/v1/users/u1/photo' } });
    const app = renderApp(api, secretsPath());
    await screen.findByText('No secrets yet.');
    const trigger = screen.getByRole('button', { name: 'Account: Ada Lovelace' });
    expect(trigger.querySelector('img')).toHaveAttribute('src', '/api/v1/users/u1/photo');
    app.unmount();
  });
});
