// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp } from '@/test/harness';

function pending(startedFrom = '192.0.2.20') {
  const api = fakeApi({ signedIn: true });
  api.cliLogins.push({
    id: 'req-1',
    label: 'alice@alice-laptop',
    userCode: 'BCDF-GHJK',
    startedFrom,
    status: 'pending',
  });
  return api;
}

describe('cli-login', () => {
  it('shows the request and refuses to approve without the code', async () => {
    const api = pending();
    renderApp(api, '/cli-login?id=req-1');
    await screen.findByRole('heading', { name: 'Authorize this terminal?' });
    expect(screen.getByText('alice@alice-laptop')).toBeInTheDocument();
    expect(screen.getByText('as reported by the terminal, not verified')).toBeInTheDocument();
    expect(screen.getByText('192.0.2.20')).toBeInTheDocument();
    // Enter cannot approve on its own: the button waits for a code.
    expect(screen.getByRole('button', { name: 'Approve' })).toBeDisabled();
    expect(screen.getByLabelText('Code from your terminal')).toHaveFocus();
    expect(api.find('POST', '/api/v1/auth/cli/req-1/approve')).toHaveLength(0);
  });

  it('rejects a wrong code and stays open', async () => {
    const user = userEvent.setup();
    const api = pending();
    renderApp(api, '/cli-login?id=req-1');
    await user.type(await screen.findByLabelText('Code from your terminal'), 'BCDF-GHJX');
    await user.click(screen.getByRole('button', { name: 'Approve' }));
    expect(
      await screen.findByText(
        'That code does not match this request. Check the terminal that asked to sign in.',
      ),
    ).toBeInTheDocument();
    expect(api.cliLogins[0].status).toBe('pending');
    expect(screen.getByRole('button', { name: 'Deny' })).toBeInTheDocument();
  });

  it('approves with the code the terminal printed and never sees a token', async () => {
    const user = userEvent.setup();
    const api = pending();
    renderApp(api, '/cli-login?id=req-1');
    await user.type(await screen.findByLabelText('Code from your terminal'), 'bcdf ghjk');
    await user.click(screen.getByRole('button', { name: 'Approve' }));
    await screen.findByRole('heading', { name: 'Return to your terminal' });
    const [call] = api.find('POST', '/api/v1/auth/cli/req-1/approve');
    expect(call.body).toEqual({ userCode: 'bcdf ghjk' });
    expect(api.cliLogins[0].status).toBe('approved');
    expect(document.body.textContent).not.toContain('cli-token');
  });

  it('warns when the request started from another address', async () => {
    renderApp(pending('203.0.113.5'), '/cli-login?id=req-1');
    const warning = await screen.findByRole('status');
    expect(warning.textContent).toContain('did not start from the address you are on now');
    expect(warning.textContent).toContain('192.0.2.20');
  });

  it('denies', async () => {
    const user = userEvent.setup();
    const api = pending();
    renderApp(api, '/cli-login?id=req-1');
    await user.click(await screen.findByRole('button', { name: 'Deny' }));
    await screen.findByRole('heading', { name: 'Request denied' });
    expect(api.cliLogins[0].status).toBe('denied');
  });

  it('sends a signed-out visitor through login and back', async () => {
    const api = pending();
    api.session = null;
    const app = renderApp(api, '/cli-login?id=req-1');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(app.location().search).toMatchObject({ redirect: '/cli-login?id=req-1' });
  });
});
