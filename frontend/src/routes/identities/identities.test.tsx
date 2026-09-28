// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp } from '@/test/harness';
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

  it('pages the identities', async () => {
    const identities = Array.from({ length: 27 }, (_, i) => ({
      id: `i-page-${i}`,
      name: `service-${String(i).padStart(2, '0')}`,
      clientId: `c-${i}`,
      lastLoginAt: null,
    }));
    renderApp(fakeApi({ signedIn: true, identities }), '/identities');
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(pages).toHaveTextContent('1–25 of 27');
    expect(screen.queryByText('service-26')).not.toBeInTheDocument();
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    expect(screen.getByText('service-26')).toBeInTheDocument();
    expect(screen.queryByText('service-00')).not.toBeInTheDocument();
  });
});
