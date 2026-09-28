// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { choosePageSize, fakeApi, renderApp } from '@/test/harness';
import type { FakeApi } from '@/test/harness';

function seeded() {
  const api = fakeApi({ signedIn: true });
  api.identities.push({
    id: 'id-1',
    name: 'jellyfin',
    clientId: 'client-1',
    lastLoginAt: null,
  });
  return api;
}

async function openPage(api: FakeApi) {
  const app = renderApp(api, '/identities');
  await screen.findByText('jellyfin');
  return app;
}

// The rows-per-page choice is stored for the browser; no test inherits one.
afterEach(() => localStorage.clear());

describe('identities', () => {
  it('lists identities with their client id, and nothing about access', async () => {
    await openPage(seeded());
    expect(screen.getByText('client-1')).toBeInTheDocument();
    expect(screen.getByText('never')).toBeInTheDocument();
    // An identity's access is its project memberships, shown on a project's
    // access page; this page has no column for it.
    expect(screen.queryByText('May read')).not.toBeInTheDocument();
  });

  it('creates an identity and shows its secret once', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New identity' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Name/), 'homeassistant');
    await user.click(within(sheet).getByRole('button', { name: 'Create identity' }));

    await screen.findByRole('heading', { name: 'homeassistant is ready' });
    const [post] = api.find('POST', '/api/v1/identities');
    expect(post.body).toEqual({ name: 'homeassistant' });
    expect(screen.getByText('secret-id-1')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'I have saved it' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(document.body.textContent).not.toContain('secret-id-1');
  });

  it('explains a duplicate name', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New identity' }));
    const sheet = await screen.findByRole('dialog');
    await user.type(within(sheet).getByLabelText(/^Name/), 'jellyfin');
    await user.click(within(sheet).getByRole('button', { name: 'Create identity' }));
    expect(
      await within(sheet).findByText('An identity with that name already exists.'),
    ).toBeInTheDocument();
  });

  it('renames inline and confirms the save', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    const name = screen.getByLabelText(/^Name/);
    await user.clear(name);
    await user.type(name, 'jellyfin-media');
    await user.click(screen.getByRole('button', { name: 'Save' }));

    expect(await screen.findByRole('status')).toHaveTextContent('Saved');
    const [patch] = api.find('PATCH', '/api/v1/identities/id-1');
    expect(patch.body).toEqual({ name: 'jellyfin-media' });
    expect(screen.getByText('jellyfin-media')).toBeInTheDocument();
  });

  it('cancels an edit without writing', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Edit' }));
    await user.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(api.find('PATCH', '/api/v1/identities/id-1')).toHaveLength(0);
  });

  it('rotates and deletes through confirm dialogs', async () => {
    const api = seeded();
    await openPage(api);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Rotate secret' }));
    let confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Rotate secret' }));
    await screen.findByRole('heading', { name: 'New secret for jellyfin' });
    expect(screen.getByText('rotated-id-1')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'I have saved it' }));

    await user.click(await screen.findByRole('button', { name: 'Delete' }));
    confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));
    await screen.findByText('No identities yet.');
    expect(api.find('DELETE', '/api/v1/identities/id-1')).toHaveLength(1);
  });

  it('shows the default error screen when the list fails to load', async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/identities', 403, 'permission_denied');
    renderApp(api, '/identities');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(screen.getByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });

  it('pages the identities at the size chosen on any table', async () => {
    const identities = Array.from({ length: 27 }, (_, i) => ({
      id: `i-page-${i}`,
      name: `service-${String(i).padStart(2, '0')}`,
      clientId: `c-${i}`,
      lastLoginAt: null,
    }));
    const api = fakeApi({ signedIn: true, identities });
    const first = renderApp(api, '/identities');
    const user = userEvent.setup();

    let pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(pages).toHaveTextContent('1–27 of 27');
    await choosePageSize(user, 10, pages);
    expect(screen.queryByText('service-10')).not.toBeInTheDocument();
    first.unmount();

    // The choice is the browser's, so another table, or this one next time, opens with it.
    renderApp(api, '/projects/homelab/access?tab=roles');
    pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(within(pages).getByRole('combobox', { name: 'Rows per page' })).toHaveTextContent('10');
  });
});
