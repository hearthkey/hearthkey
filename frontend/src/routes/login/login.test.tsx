// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp, renderAppInBrowser, storedText, stubPasskeys } from '@/test/harness';
import type { FakeApi, FakeMfaOptions } from '@/test/harness';

const password = 'correct horse battery';

async function signIn(pass = password) {
  const user = userEvent.setup();
  await screen.findByRole('heading', { name: 'Sign in' });
  await user.type(screen.getByLabelText('Email'), 'admin@example.com');
  await user.type(screen.getByLabelText('Password'), pass);
  await user.click(screen.getByRole('button', { name: 'Sign in' }));
}

/** An account with an authenticator, ten recovery codes, and no passkey. */
const withAuthenticator = (mfa: FakeMfaOptions = {}) =>
  fakeApi({
    mfa: {
      totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null },
      recoveryCodesRemaining: 10,
      passkeysAvailable: false,
      ...mfa,
    },
    serverFacts: { passkeysAvailable: false },
  });

/**
 * Every call this browser made that needs a session. The password step
 * answers no cookie until the second step is done, so between the two there
 * must be none of these: `/auth/me` is the one the app asks on every page
 * load, and it is only ever asked before a session exists, not because of one.
 */
const authenticated = (api: FakeApi) =>
  api.calls.filter((call) => !['/api/v1/status', '/api/v1/auth/me'].includes(call.path));

describe('login', () => {
  afterEach(() => restore?.());
  let restore: (() => void) | undefined;

  it('explains a wrong password and stays put', async () => {
    const api = fakeApi();
    const app = renderApp(api, '/login');
    await signIn('wrong');
    expect(await screen.findByText('That email and password do not match.')).toBeInTheDocument();
    expect(app.location().pathname).toBe('/login');
  });

  it('asks for a cookie session and returns to the page that sent it here', async () => {
    const api = fakeApi();
    api.identities.push({
      id: 'id-1',
      name: 'jellyfin',
      clientId: 'client-1',
      lastLoginAt: null,
    });
    const app = renderApp(api, '/login?redirect=/identities');
    await signIn();
    await waitFor(() => expect(app.location().pathname).toBe('/identities'));
    const [call] = api.find('POST', '/api/v1/auth/login');
    expect(call.body).toEqual({
      email: 'admin@example.com',
      password,
      cookie: true,
    });
    // The shell shows the signed-in account and the page its data.
    await screen.findByText('jellyfin');
    expect(screen.getByRole('link', { name: 'Hearthkey home' })).toBeInTheDocument();
  });

  it('asks /auth/me who signed in, so an instance admin reaches an admin page', async () => {
    const api = fakeApi();
    const app = renderApp(api, '/login?redirect=/admin/users');
    await signIn();
    // The sign-in's answer has no instance role: taken as the session, it
    // would send this admin home instead.
    await screen.findByRole('heading', { name: 'Users' });
    expect(app.location().pathname).toBe('/admin/users');
  });

  it('asks for a code, counts the attempts left, and only then signs in', async () => {
    const api = withAuthenticator();
    // A browser history, because this is where the challenge token would leak
    // into the address bar or the back button if it ever reached either.
    const app = renderAppInBrowser(api, '/login');
    const user = userEvent.setup();
    await signIn();

    await screen.findByRole('heading', { name: 'Second step' });
    expect(screen.getByText('admin@example.com')).toBeInTheDocument();
    // Acceptance: no session until the second step is done.
    expect(authenticated(api).map((call) => call.path)).toEqual(['/api/v1/auth/login']);

    const code = screen.getByLabelText('Code from your authenticator app');
    await user.type(code, '000000');
    await user.click(screen.getByRole('button', { name: 'Continue' }));
    expect(await screen.findByText('That code is not right. 4 tries left.')).toBeInTheDocument();

    await user.clear(code);
    await user.type(code, '492031');
    await user.click(screen.getByRole('button', { name: 'Continue' }));
    await waitFor(() => expect(app.location().pathname).not.toBe('/login'));

    const { mfaToken } = api.find('POST', '/api/v1/auth/mfa/totp')[0]!.body as {
      mfaToken: string;
    };
    expect(mfaToken).toMatch(/^hkm_/);
    // The challenge is in component state and nowhere a later page could read
    // it back: not in storage, not in the URL, not in history state.
    expect(storedText()).not.toContain(mfaToken);
    expect(window.location.href).not.toContain(mfaToken);
    expect(JSON.stringify(window.history.state)).not.toContain(mfaToken);
  });

  it('returns to the password when the challenge burns', async () => {
    // One attempt left, so the next wrong code is the fifth one.
    const api = withAuthenticator({ attemptsLeft: 1 });
    const app = renderApp(api, '/login');
    const user = userEvent.setup();
    await signIn();

    await screen.findByRole('heading', { name: 'Second step' });
    await user.type(screen.getByLabelText('Code from your authenticator app'), '000000');
    await user.click(screen.getByRole('button', { name: 'Continue' }));

    await screen.findByRole('heading', { name: 'Sign in' });
    expect(screen.getByText('Too many attempts. Sign in again.')).toBeInTheDocument();
    expect(app.location().pathname).toBe('/login');
    // The challenge is gone with it: answering it again is refused outright.
    expect(api.mfa.challenge).toBeNull();
  });

  it('offers the other methods, and a recovery code lands on the account page', async () => {
    const api = withAuthenticator();
    const app = renderApp(api, '/login');
    const user = userEvent.setup();
    await signIn();

    await screen.findByRole('heading', { name: 'Second step' });
    await user.click(screen.getByRole('button', { name: 'Use a recovery code' }));
    await user.type(screen.getByLabelText('Recovery code'), 'c0k2-m9qx-c4vd-8rt0');
    await user.click(screen.getByRole('button', { name: 'Continue' }));

    await waitFor(() => expect(app.location().pathname).toBe('/account'));
    expect(app.location().hash).toBe('security');
    expect(
      await screen.findByText('You used a recovery code. 9 left. Set up your authenticator again?'),
    ).toBeInTheDocument();
  });

  it('goes back to the first step from "not you?"', async () => {
    const api = withAuthenticator();
    renderApp(api, '/login');
    const user = userEvent.setup();
    await signIn();
    await screen.findByRole('heading', { name: 'Second step' });
    await user.click(screen.getByRole('button', { name: 'not you?' }));
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(screen.getByLabelText('Email')).toHaveValue('admin@example.com');
    expect(screen.getByLabelText('Password')).toHaveValue('');
  });

  it('sets up an authenticator when the server requires one, then opens the app', async () => {
    const api = fakeApi({
      requireMfa: 'everyone',
      serverFacts: { passkeysAvailable: false },
    });
    const app = renderAppInBrowser(api, '/login');
    const user = userEvent.setup();
    await signIn();

    await screen.findByRole('heading', { name: 'One more thing' });
    expect(authenticated(api).map((call) => call.path)).toEqual(['/api/v1/auth/login']);
    await user.click(screen.getByRole('button', { name: /Authenticator app/ }));

    await screen.findByRole('heading', { name: 'Set up an authenticator app' });
    expect(screen.getByText(/JBSW Y3DP/)).toBeInTheDocument();
    await user.type(screen.getByLabelText(/Enter the 6-digit code/), '492031');
    await user.click(screen.getByRole('button', { name: 'Turn on' }));

    // The ten codes, once, before the app opens.
    const codes = await screen.findByRole('dialog', { name: 'Save your recovery codes' });
    expect(within(codes).getByText('c0k2-m9qx-c4vd-8rt0')).toBeInTheDocument();
    expect(app.location().pathname).toBe('/login');
    await user.click(within(codes).getByRole('checkbox', { name: 'I have saved these codes' }));
    await user.click(within(codes).getByRole('button', { name: 'Done' }));

    await waitFor(() => expect(app.location().pathname).not.toBe('/login'));
    expect(api.mfa.totp).not.toBeNull();
    // Neither the secret nor a code reached storage, the URL or history state.
    expect(storedText()).not.toContain('JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E');
    expect(storedText()).not.toContain('c0k2-');
    expect(window.location.href + JSON.stringify(window.history.state)).not.toContain('c0k2-');
  });

  it('leaves the passkey button and the webauthn autofill out where the server has none', async () => {
    renderApp(withAuthenticator(), '/login');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(
      screen.queryByRole('button', { name: 'Sign in with a passkey' }),
    ).not.toBeInTheDocument();
    expect(screen.getByLabelText('Email')).toHaveAttribute('autocomplete', 'username');
  });

  it('signs in with a passkey alone, no email and no password', async () => {
    // No conditional mediation here, so the only passkey call is the button's.
    const passkeys = stubPasskeys();
    restore = passkeys.restore;
    const api = fakeApi();
    const app = renderApp(api, '/login');
    const user = userEvent.setup();
    await screen.findByRole('heading', { name: 'Sign in' });

    // The field a browser looks at to offer a saved passkey beside the saved
    // addresses, whether or not this one can do the autofill itself.
    expect(screen.getByLabelText('Email')).toHaveAttribute('autocomplete', 'username webauthn');
    expect(passkeys.get).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Sign in with a passkey' }));
    await waitFor(() => expect(app.location().pathname).not.toBe('/login'));
    expect(api.find('POST', '/api/v1/auth/login')).toHaveLength(0);
    const [assertion] = api.find('POST', '/api/v1/auth/passkey');
    expect(assertion!.body).toMatchObject({ cookie: true, credential: { id: 'cred-1' } });
  });

  it('offers a passkey in the autofill list where the browser can', async () => {
    const passkeys = stubPasskeys({ conditionalMediation: true });
    restore = passkeys.restore;
    const api = fakeApi();
    const app = renderApp(api, '/login');

    await waitFor(() => expect(passkeys.get).toHaveBeenCalled());
    expect(passkeys.get.mock.calls[0]![0]).toMatchObject({ mediation: 'conditional' });
    // Picking one in the list is a whole sign-in: no password step at all.
    await waitFor(() => expect(app.location().pathname).not.toBe('/login'));
    expect(api.find('POST', '/api/v1/auth/passkey')).toHaveLength(1);
  });

  it('offers an administrator instead of a reset link where mail is off', async () => {
    renderApp(fakeApi({ mailConfigured: false }), '/login');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(screen.getByText('Ask an administrator for a reset link')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Forgot password?' })).not.toBeInTheDocument();
  });

  it('links to the reset page where mail is configured', async () => {
    renderApp(fakeApi({ mailConfigured: true }), '/login');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(screen.getByRole('link', { name: 'Forgot password?' })).toHaveAttribute(
      'href',
      '/forgot-password',
    );
  });
});
