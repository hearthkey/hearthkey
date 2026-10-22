// @vitest-environment jsdom
import { afterAll, afterEach, beforeAll, describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, renderApp } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import { expectNoEnglish } from '@/test/pseudolocale';
import { communityLicense, fakeOrganizations } from '@/test/organizations';
import type { FakeOrganizationsOptions, FakeOrganization } from '@/test/organizations';

afterEach(() => localStorage.clear());

const acme = (over: Partial<FakeOrganization> = {}): FakeOrganization => ({
  id: 'org-acme',
  slug: 'acme',
  name: 'Acme',
  roles: ['admin'],
  users: [
    {
      id: 'u-ext',
      email: 'eve@contractor.example',
      firstName: 'Eve',
      lastName: 'External',
      external: true,
    },
  ],
  memberships: [{ id: 'om-eve', type: 'user', subjectId: 'u-ext', roles: [{ role: 'member' }] }],
  guardrails: [
    {
      slug: 'prod-human-only',
      name: 'Production is for people',
      appliesTo: 'identities',
      permissions: [
        {
          subject: 'secrets',
          action: ['readValue'],
          inverted: true,
          conditions: { environment: 'prod' },
        },
      ],
    },
  ],
  ...over,
});

/** The session signed in with a second step, so turning two-step on does not shut it out. */
function withSecondStep(api: FakeApi) {
  api.account.sessions = api.account.sessions.map((s) =>
    s.current ? { ...s, authMethods: ['pwd', 'otp'] } : s,
  );
}

async function openPolicy(
  options: FakeOrganizationsOptions = {},
  setUp: (api: FakeApi) => void = () => {},
  instanceRole: 'admin' | 'member' = 'admin',
) {
  const api = fakeApi({ signedIn: true, session: { instanceRole } });
  setUp(api);
  const orgs = fakeOrganizations(api, { organizations: [acme()], ...options });
  const app = renderApp(api, '/admin/organizations/acme?tab=policy');
  await screen.findByRole('heading', { name: 'Two-step verification' });
  return { api, orgs, app };
}

const section = (heading: string) =>
  screen.getByRole('heading', { name: heading }).closest('section')!;

describe("an organization's policy", () => {
  it('shows each setting, the instance ceilings, and what is present from outside', async () => {
    await openPolicy();
    expect(screen.getByRole('radio', { name: /Not required/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
    const caps = section('Sessions and tokens');
    expect(
      within(caps).getByText('At most 12 hours, this server’s limit.'.replace('’', "'")),
    ).toBeInTheDocument();
    expect(within(caps).getByText("At most 30 days, this server's limit.")).toBeInTheDocument();
    expect(within(caps).getByText("At most 1 hour, this server's limit.")).toBeInTheDocument();
    const external = section('Members from outside');
    expect(within(external).getByText('1 membership held from outside')).toBeInTheDocument();
    expect(await within(external).findByText('Eve External')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Production is for people' })).toBeInTheDocument();
  });

  it('says turning two-step on would shut this session out, and shows the refusal', async () => {
    const { api } = await openPolicy();
    const user = userEvent.setup();
    await user.click(screen.getByRole('radio', { name: /Required for everyone/ }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/this would shut you out/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Change' }));
    expect(
      await within(dialog).findByText(
        'Acme requires two-step verification, and this session signed in with a password only.',
      ),
    ).toBeInTheDocument();
    expect(api.find('PATCH', '/api/v1/organizations/acme/policy')[0]!.body).toEqual({
      requireMfa: 'everyone',
    });
  });

  it('turns two-step on from a session that took a second step', async () => {
    await openPolicy({}, withSecondStep);
    const user = userEvent.setup();
    await user.click(screen.getByRole('radio', { name: /Required for its admins/ }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).queryByText(/this would shut you out/)).not.toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Change' }));
    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(screen.getByRole('radio', { name: /Required for its admins/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
  });

  it('shortens a cap in seconds, refuses one past the ceiling, and goes back to the instance', async () => {
    const { api } = await openPolicy();
    const user = userEvent.setup();
    const caps = section('Sessions and tokens');
    const [change] = within(caps).getAllByRole('button', { name: 'Change' });
    await user.click(change!);
    const amount = within(caps).getByRole('textbox', { name: 'Idle sign-out' });
    await user.clear(amount);
    await user.type(amount, '13');
    expect(
      within(caps).getByText('That is longer than this server allows. The most is 12 hours.'),
    ).toBeInTheDocument();
    expect(within(caps).getByRole('button', { name: 'Save' })).toBeDisabled();
    await user.clear(amount);
    await user.type(amount, '2');
    await user.click(within(caps).getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/policy')[0]!.body).toEqual({
        sessionIdleTimeout: 7200,
      }),
    );
    expect(await within(caps).findByText('2 hours')).toBeInTheDocument();
    await user.click(within(caps).getByRole('button', { name: "Use the server's" }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/policy')[1]!.body).toEqual({
        sessionIdleTimeout: null,
      }),
    );
  });

  it('stops members from outside without removing any, and removes one on request', async () => {
    const { api } = await openPolicy();
    const user = userEvent.setup();
    const external = section('Members from outside');
    await user.click(
      within(external).getByRole('switch', { name: 'Allow members from outside the organization' }),
    );
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByText(/Nobody is removed/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Turn off' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/policy')[0]!.body).toEqual({
        allowExternalMembers: false,
      }),
    );
    expect(within(external).getByText('Eve External')).toBeInTheDocument();
    await user.click(within(external).getByRole('button', { name: 'Remove' }));
    const confirm = await screen.findByRole('alertdialog');
    await user.click(within(confirm).getByRole('button', { name: 'Remove' }));
    await waitFor(() =>
      expect(api.find('DELETE', '/api/v1/organizations/acme/memberships/om-eve')).toHaveLength(1),
    );
  });

  it('hides a built-in project role in every project it owns', async () => {
    const { api } = await openPolicy();
    const user = userEvent.setup();
    await user.click(
      within(section('Built-in project roles')).getByRole('switch', { name: 'Viewer' }),
    );
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Hide' }));
    await waitFor(() =>
      expect(api.find('PATCH', '/api/v1/organizations/acme/policy')[0]!.body).toEqual({
        hiddenRoles: ['viewer'],
      }),
    );
  });

  it('shows a member the policy and nothing to change', async () => {
    await openPolicy({ organizations: [acme({ roles: ['member'] })] }, () => {}, 'member');
    expect(screen.getByRole('radio', { name: /Not required/ })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(screen.queryByRole('button', { name: 'New guardrail' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Change' })).not.toBeInTheDocument();
  });

  it('turns every change off once the licence lapses, and keeps the ways out', async () => {
    await openPolicy({ license: { ...communityLicense(), state: 'lapsed' } });
    expect(screen.getAllByText('Needs an enterprise licence').length).toBeGreaterThan(0);
    expect(screen.getByRole('radio', { name: /Required for everyone/ })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    expect(
      screen.getByRole('switch', { name: 'Allow members from outside the organization' }),
    ).toHaveAttribute('data-disabled');
    expect(screen.queryByRole('button', { name: 'New guardrail' })).not.toBeInTheDocument();
    const external = section('Members from outside');
    expect(await within(external).findByRole('button', { name: 'Remove' })).toBeEnabled();
    expect(
      screen.getByRole('button', { name: 'Actions for Production is for people' }),
    ).toBeInTheDocument();
  });
});

describe('a guardrail', () => {
  it('is made from the policy tab and opens in the forbid-only editor', async () => {
    const { api, app } = await openPolicy();
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'New guardrail' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByLabelText('Name'), 'No env deletes');
    await user.click(within(dialog).getByRole('button', { name: 'Create guardrail' }));
    await waitFor(() =>
      expect(app.location().pathname).toBe('/admin/organizations/acme/guardrails/no-env-deletes'),
    );
    expect(api.find('POST', '/api/v1/organizations/acme/guardrails')[0]!.body).toEqual({
      slug: 'no-env-deletes',
      name: 'No env deletes',
      appliesTo: 'all',
      permissions: [],
    });
    await screen.findByRole('heading', { name: 'No env deletes', level: 1 });
    await user.click(screen.getByRole('button', { name: 'Add rule' }));
    // A guardrail's rule forbids, and the choice is not offered.
    const effect = screen.getByRole('radiogroup', { name: /effect/i });
    expect(within(effect).getByRole('radio', { name: /Forbid/ })).toHaveAttribute(
      'aria-checked',
      'true',
    );
  });

  it('points at the rule the server says allows something', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    api.fails(
      'PATCH',
      '/api/v1/organizations/acme/guardrails/prod-human-only',
      400,
      'guardrail_allows',
      {
        index: 0,
      },
    );
    const app = renderApp(api, '/admin/organizations/acme/guardrails/prod-human-only');
    await screen.findByRole('heading', { name: 'Production is for people', level: 1 });
    const user = userEvent.setup();
    const name = screen.getByLabelText('Name');
    await user.type(name, '!');
    await user.click(screen.getByRole('button', { name: 'Save guardrail' }));
    expect(
      await screen.findByText('Rule 1 allows something. A guardrail can only forbid.'),
    ).toBeInTheDocument();
    expect(app.location().pathname).toBe('/admin/organizations/acme/guardrails/prod-human-only');
  });
});

describe('the policy under the pseudolocale', () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the policy tab from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme?tab=policy');
    await screen.findByText('Eve External');
    expectNoEnglish();
  });

  it('renders a guardrail from the catalogue', async () => {
    const api = fakeApi({ signedIn: true });
    fakeOrganizations(api, { organizations: [acme()] });
    renderApp(api, '/admin/organizations/acme/guardrails/prod-human-only');
    await screen.findByRole('heading', { name: 'Production is for people', level: 1 });
    expectNoEnglish();
  });
});
