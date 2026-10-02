// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  choosePageSize,
  expectBadCursorDropped,
  expectPagingByAddress,
  expectSearchReplaces,
  fakeApi,
  renderApp,
} from '@/test/harness';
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

  it('offers New identity only to someone who may create one', async () => {
    const api = seeded();
    api.session!.instanceRole = 'member';
    api.session!.canCreateIdentities = false;
    await openPage(api);
    expect(screen.queryByRole('button', { name: 'New identity' })).not.toBeInTheDocument();
    // The list is still there to read and manage.
    expect(screen.getByText('jellyfin')).toBeInTheDocument();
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

  describe('where a new one belongs', () => {
    const acme = { id: 'org-acme', slug: 'acme', name: 'Acme' };
    const globex = { id: 'org-globex', slug: 'globex', name: 'Globex' };
    const standing = (org: typeof acme, canCreateIdentities: boolean) => ({
      ...org,
      roles: ['member'],
      viaGroups: [],
      owner: false,
      canCreateProjects: false,
      canCreateIdentities,
    });

    async function create(api: FakeApi, choose?: string) {
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'New identity' }));
      const sheet = await screen.findByRole('dialog');
      if (choose) {
        await user.click(within(sheet).getByRole('combobox', { name: 'Belongs to' }));
        await user.click(await screen.findByRole('option', { name: choose }));
      }
      await user.type(within(sheet).getByLabelText(/^Name/), 'deployer');
      return { user, sheet };
    }

    it("makes it in the organization when that is the caller's only grant, saying so", async () => {
      const api = seeded();
      // `/auth/me` counts the organization's grant; the instance's own is absent.
      api.session!.instanceRole = 'member';
      api.session!.canCreateIdentities = true;
      api.session!.instanceCanCreateIdentities = false;
      api.session!.organizations = [standing(acme, true)];
      const { user, sheet } = await create(api);
      expect(sheet).toHaveTextContent('It will belong to Acme');
      expect(within(sheet).queryByRole('combobox', { name: 'Belongs to' })).toBeNull();
      await user.click(within(sheet).getByRole('button', { name: 'Create identity' }));
      await screen.findByRole('heading', { name: 'deployer is ready' });
      expect(api.find('POST', '/api/v1/identities')[0].body).toEqual({
        name: 'deployer',
        organizationId: 'org-acme',
      });
    });

    it('asks which, the instance first, when there is a choice', async () => {
      const api = seeded();
      api.session!.organizations = [standing(acme, true), standing(globex, false)];
      await openPage(api);
      const user = userEvent.setup();
      await user.click(screen.getByRole('button', { name: 'New identity' }));
      const sheet = await screen.findByRole('dialog');
      const owner = within(sheet).getByRole('combobox', { name: 'Belongs to' });
      expect(owner).toHaveTextContent('This instance');
      await user.click(owner);
      const options = await screen.findAllByRole('option');
      expect(options.map((o) => o.textContent)).toEqual(['This instance', 'Acme']);
      await user.click(options[1]!);
      await user.type(within(sheet).getByLabelText(/^Name/), 'deployer');
      await user.click(within(sheet).getByRole('button', { name: 'Create identity' }));
      await screen.findByRole('heading', { name: 'deployer is ready' });
      expect(api.find('POST', '/api/v1/identities')[0].body).toEqual({
        name: 'deployer',
        organizationId: 'org-acme',
      });
      // The new row names its organization.
      await user.click(screen.getByRole('button', { name: 'I have saved it' }));
      const row = (await screen.findByText('deployer')).closest('tr')!;
      expect(row).toHaveTextContent('Acme');
    });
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
    await waitFor(() => expect(screen.queryByText('service-10')).not.toBeInTheDocument());
    expect(pages).toHaveTextContent('1–10 of 27');
    expect(api.find('GET', '/api/v1/identities').at(-1)!.query.get('limit')).toBe('10');
    first.unmount();

    // The choice is the browser's, so another table, or this one next time, opens with it.
    renderApp(api, '/access?project=homelab&tab=roles');
    pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(within(pages).getByRole('combobox', { name: 'Rows per page' })).toHaveTextContent('10');
  });

  it('searches on the server, and starts again at the first page', async () => {
    const identities = Array.from({ length: 15 }, (_, i) => ({
      id: `i-page-${i}`,
      name: `${i % 2 ? 'batch' : 'service'}-${String(i).padStart(2, '0')}`,
      clientId: `c-${i}`,
      lastLoginAt: null,
    }));
    localStorage.setItem('hearthkey.pageSize', '10');
    const api = fakeApi({ signedIn: true, identities });
    renderApp(api, '/identities');
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    expect(pages).toHaveTextContent('1–10 of 15');
    // By name: the batch ones first.
    expect(screen.getByText('batch-01')).toBeInTheDocument();
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–15 of 15'));
    expect(api.find('GET', '/api/v1/identities').at(-1)!.query.get('cursor')).toBeTruthy();

    await user.type(screen.getByRole('searchbox', { name: 'Search identities' }), 'service');
    await waitFor(() => expect(pages).toHaveTextContent('1–8 of 8'));
    const last = api.find('GET', '/api/v1/identities').at(-1)!;
    expect(last.query.get('search')).toBe('service');
    expect(last.query.has('cursor')).toBe(false);
    expect(screen.queryByText('batch-01')).not.toBeInTheDocument();
  });

  it('steps back a page when a delete empties the last one', async () => {
    const identities = Array.from({ length: 11 }, (_, i) => ({
      id: `i-page-${i}`,
      name: `service-${String(i).padStart(2, '0')}`,
      clientId: `c-${i}`,
      lastLoginAt: null,
    }));
    localStorage.setItem('hearthkey.pageSize', '10');
    renderApp(fakeApi({ signedIn: true, identities }), '/identities');
    const user = userEvent.setup();

    const pages = await screen.findByRole('navigation', { name: 'Pages' });
    await user.click(within(pages).getByRole('button', { name: 'Next page' }));
    await waitFor(() => expect(pages).toHaveTextContent('11–11 of 11'));
    const row = screen.getByText('service-10').closest('tr')!;
    await user.click(within(row).getByRole('button', { name: 'Delete' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Delete' }));

    // Not an empty second page: the first, where the rows still are.
    await waitFor(() => expect(pages).toHaveTextContent('1–10 of 10'));
    expect(screen.getByText('service-00')).toBeInTheDocument();
  });

  describe('in the address', () => {
    const many = (count: number, name = (i: number) => `service-${String(i).padStart(2, '0')}`) =>
      fakeApi({
        signedIn: true,
        identities: Array.from({ length: count }, (_, i) => ({
          id: `i-page-${i}`,
          name: name(i),
          clientId: `c-${i}`,
          lastLoginAt: null,
        })),
      });
    const box = () => screen.getByRole('searchbox', { name: 'Search identities' });

    it('names the page, so a reload lands on it and Previous and Back work', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectPagingByAddress(many(25), '/identities', [
        '1–10 of 25',
        '11–20 of 25',
        '21–25 of 25',
      ]);
      expect(screen.getByText('service-10')).toBeInTheDocument();
    });

    it('keeps the search text, replacing the entry and dropping the page', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      const api = many(15, (i) => `${i % 2 ? 'batch' : 'service'}-${String(i).padStart(2, '0')}`);
      await expectSearchReplaces(api, '/identities', box, 'service', {
        first: '1–10 of 15',
        second: '11–15 of 15',
        found: '1–8 of 8',
      });
    });

    it('opens on the search the address names', async () => {
      const api = many(15, (i) => `${i % 2 ? 'batch' : 'service'}-${String(i).padStart(2, '0')}`);
      renderApp(api, '/identities?search=batch');
      const pages = await screen.findByRole('navigation', { name: 'Pages' });
      await waitFor(() => expect(pages).toHaveTextContent('1–7 of 7'));
      expect(box()).toHaveValue('batch');
      expect(api.find('GET', '/api/v1/identities').at(-1)!.query.get('search')).toBe('batch');
    });

    it('shows the first page for a cursor the server refuses', async () => {
      localStorage.setItem('hearthkey.pageSize', '10');
      await expectBadCursorDropped(many(25), '/identities', '1–10 of 25');
    });
  });
});
