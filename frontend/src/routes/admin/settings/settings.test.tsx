// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp } from '@/test/harness';
import type { FakeApi } from '@/test/harness';

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/admin/settings');
  await screen.findByRole('heading', { name: 'Instance settings' });
  return app;
}

describe('admin.settings', () => {
  it('shows the current requirement with its live count', async () => {
    const api = fakeApi({
      signedIn: true,
      instanceSettings: { requireMfa: 'everyone', usersWithoutMfa: 3 },
    });
    await openPage(api);
    expect(screen.getByRole('radio', { name: /Required for everyone/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(screen.getByText('3 users have none yet.', { exact: false })).toBeInTheDocument();
  });

  it('asks for confirmation before changing the requirement, showing the count', async () => {
    const api = fakeApi({
      signedIn: true,
      instanceSettings: { requireMfa: 'off', usersWithoutMfa: 2 },
    });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('radio', { name: /Required for everyone/ }));
    const dialog = await screen.findByRole('alertdialog');
    expect(
      within(dialog).getByText('2 users have none yet.', { exact: false }),
    ).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Change' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', '/api/v1/instance/settings');
    expect(patch.body).toEqual({ requireMfa: 'everyone' });
    expect(screen.getByRole('radio', { name: /Required for everyone/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
  });

  it('leaves the requirement unchanged on cancel', async () => {
    const api = fakeApi({ signedIn: true, instanceSettings: { requireMfa: 'off' } });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('radio', { name: /Required for instance admins/ }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(api.find('PATCH', '/api/v1/instance/settings')).toHaveLength(0);
    expect(screen.getByRole('radio', { name: /Optional/ })).toHaveAttribute('aria-checked', 'true');
  });

  it('shows a held-by count and confirms before hiding a role', async () => {
    const api = fakeApi({
      signedIn: true,
      instanceSettings: { hiddenRoleAssignments: { viewer: 3 } },
    });
    await openPage(api);
    expect(screen.getByText('Held by 3 memberships.')).toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(screen.getByRole('switch', { name: 'Viewer' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/3 memberships hold this role now/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Hide' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    const [patch] = api.find('PATCH', '/api/v1/instance/settings');
    expect(patch.body).toEqual({ hiddenBuiltInRoles: ['viewer'] });
  });

  it('shows a role again with no confirmation', async () => {
    const api = fakeApi({ signedIn: true, instanceSettings: { hiddenBuiltInRoles: ['viewer'] } });
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('switch', { name: 'Viewer' }));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    const [patch] = api.find('PATCH', '/api/v1/instance/settings');
    expect(patch.body).toEqual({ hiddenBuiltInRoles: [] });
  });

  it('has no switch for Admin', async () => {
    // Guards against a future edit adding one by accident: Admin cannot be hidden.
    await openPage(fakeApi({ signedIn: true }));
    expect(screen.queryByRole('switch', { name: 'Admin' })).toBeNull();
  });

  it('reports why mail and passkeys are unavailable', async () => {
    const api = fakeApi({
      signedIn: true,
      serverFacts: { mailConfigured: false, passkeysAvailable: false, publicUrl: '' },
    });
    await openPage(api);
    expect(screen.getByText('Not configured')).toBeInTheDocument();
    expect(screen.getByText('HEARTHKEY_SMTP_HOST')).toBeInTheDocument();
    expect(screen.getByText('Unavailable')).toBeInTheDocument();
    expect(screen.getByText('Not set')).toBeInTheDocument();
  });

  it('shows server facts when everything is available', async () => {
    await openPage(fakeApi({ signedIn: true }));
    expect(screen.getByText('https://hearthkey.example')).toBeInTheDocument();
    expect(screen.getByText('Available')).toBeInTheDocument();
  });
});
