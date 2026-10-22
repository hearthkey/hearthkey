// @vitest-environment jsdom
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, renderApp } from '@/test/harness';
import { expectNoEnglish } from '@/test/pseudolocale';
import { communityLicense, fakeOrganizations } from '@/test/organizations';
import type { FakeOrganizationsOptions, FakeOrganization } from '@/test/organizations';

afterEach(() => localStorage.clear());

const acme = (over: Partial<FakeOrganization> = {}): FakeOrganization => ({
  id: 'org-acme',
  slug: 'acme',
  name: 'Acme',
  roles: ['admin'],
  groups: [{ id: 'g-ops', slug: 'ops', name: 'Ops', members: ['u-wile'] }],
  users: [
    { id: 'u-wile', email: 'wile@acme.example', firstName: 'Wile', lastName: 'Coyote' },
    {
      id: 'u-road',
      email: 'road@acme.example',
      firstName: 'Road',
      lastName: 'Runner',
      status: 'invited',
    },
    {
      id: 'u-ext',
      email: 'ext@contractor.example',
      firstName: 'Eve',
      lastName: 'External',
      external: true,
    },
  ],
  ...over,
});

async function openPeople(
  options: FakeOrganizationsOptions = {},
  instanceRole: 'admin' | 'member' = 'admin',
) {
  const api = fakeApi({ signedIn: true, session: { instanceRole } });
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  const app = renderApp(api, '/admin/organizations/acme?tab=people');
  await screen.findByRole('cell', { name: /Wile Coyote/ });
  return { api, orgs, app };
}

describe("an organization's people", () => {
  it('lists its own people, then its members from outside, without account actions on them', async () => {
    const { api } = await openPeople();
    expect(api.find('GET', '/api/v1/organizations/acme/users').length).toBeGreaterThan(0);
    expect(screen.getByText('2 active · 1 invited · 0 disabled')).toBeInTheDocument();
    const heading = screen.getByText('Members from outside the organization');
    const rows = screen.getAllByRole('row');
    const external = screen.getByText('Eve External').closest('tr')!;
    expect(rows.indexOf(heading.closest('tr')!)).toBeLessThan(rows.indexOf(external));
    expect(within(external).getByText('From outside')).toBeInTheDocument();
    expect(within(external).queryByRole('button')).not.toBeInTheDocument();
    const own = screen.getByText('Wile Coyote').closest('tr')!;
    expect(within(own).getByText('Ops')).toBeInTheDocument();
    expect(
      within(own).getByRole('button', { name: 'Actions for Wile Coyote' }),
    ).toBeInTheDocument();
    // No instance role here: the organization's people have none.
    expect(screen.queryByRole('columnheader', { name: 'Instance role' })).not.toBeInTheDocument();
  });

  it('invites a person the organization owns, with its role, and shows the link once', async () => {
    const { api } = await openPeople();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Invite user' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByRole('radio', { name: 'Member' })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    expect(within(dialog).queryByText('Projects')).not.toBeInTheDocument();
    await user.type(within(dialog).getByLabelText('Email'), 'new@acme.example');
    await user.click(within(dialog).getByRole('radio', { name: 'Admin' }));
    await user.click(within(dialog).getByRole('button', { name: 'Create invitation' }));
    expect(await screen.findByText(/hki_u-4-acme/)).toBeInTheDocument();
    expect(api.find('POST', '/api/v1/organizations/acme/users')[0]!.body).toEqual({
      email: 'new@acme.example',
      orgRole: 'admin',
      groups: [],
      projects: [],
      sendMail: true,
    });
  });

  it('disables one of its own people through its own route', async () => {
    const { api } = await openPeople();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for Wile Coyote' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Disable' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Disable' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/users/u-wile')[0]!.body).toEqual({
        status: 'disabled',
      }),
    );
  });

  it('shows a member who they are, and nothing to change', async () => {
    await openPeople({ organizations: [acme({ roles: ['member'] })] }, 'member');
    expect(screen.queryByRole('button', { name: 'Invite user' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^Actions for/ })).not.toBeInTheDocument();
  });

  it('lets an instance admin manage them without joining', async () => {
    await openPeople({ organizations: [acme({ roles: [] })] });
    expect(screen.getByRole('button', { name: 'Invite user' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'Actions for Wile Coyote' })).toBeInTheDocument();
  });

  it('turns inviting off once the licence lapses, and keeps disabling', async () => {
    const { api } = await openPeople({ license: { ...communityLicense(), state: 'lapsed' } });
    expect(screen.getByRole('button', { name: 'Invite user' })).toBeDisabled();
    expect(screen.getAllByText('Needs an enterprise licence').length).toBeGreaterThan(0);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Actions for Wile Coyote' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Disable' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Disable' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/users/u-wile')).toHaveLength(1),
    );
  });

  it('keeps its status filter and search in the address', async () => {
    const { api, app } = await openPeople();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'All statuses' }));
    await user.click(await screen.findByRole('menuitemradio', { name: 'Invited' }));
    await waitFor(() => expect(app.location().search).toMatchObject({ status: 'invited' }));
    await waitFor(() =>
      expect(api.find('GET', '/api/v1/organizations/acme/users').at(-1)!.query.get('status')).toBe(
        'invited',
      ),
    );
    expect(app.location().search).toMatchObject({ tab: 'people' });
  });
});

describe("an organization's people under the pseudolocale", () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders both sections from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme?tab=people');
    await screen.findByRole('cell', { name: /Wile Coyote/ });
    expectNoEnglish();
  });
});
