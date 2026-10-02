// @vitest-environment jsdom
/**
 * One render of every page under the pseudolocale. Under en-XA every letter
 * the catalogue owns is accented, so a plain English sentence still on screen
 * is a sentence that never reached messages/en.json. This is the check that
 * catches what the lint rule cannot see: prose that arrives through a prop
 * (aria-label, placeholder, title), which is why the scan reads those
 * attributes off the DOM as well as the text.
 */
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { m } from '@/paraglide/messages';
import { overwriteGetLocale } from '@/paraglide/runtime';
import { fakeApi, groupsPath, renderApp, secretsPath } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import en from '../../messages/en.json';

/** The runs of text a message owns, with its parameters and tags taken out. */
function literals(message: unknown): string[] {
  if (typeof message === 'string') return message.split(/\{[^}]*\}|<[^>]*>/);
  if (Array.isArray(message)) {
    return message.flatMap((variant: { match: Record<string, string> }) =>
      Object.values(variant.match).flatMap(literals),
    );
  }
  return [];
}

/**
 * Every English sentence long enough to be prose rather than a label or a
 * scrap of punctuation. Short words are left out on purpose: "Edit" or "ok"
 * would collide with test data and with the browser's own strings.
 */
const englishSentences = Object.entries(en)
  .filter(([key]) => key !== '$schema')
  .flatMap(([, message]) => literals(message))
  .map((s) => s.trim())
  .filter((s) => s.length >= 12 && s.includes(' ') && /^[\x20-\x7e]+$/.test(s));

/** Everything a person can read on the page: its text, and its prose props. */
function readable(): string {
  const root = document.body;
  const attributes = [...root.querySelectorAll('[aria-label],[placeholder],[title]')].flatMap(
    (el) => ['aria-label', 'placeholder', 'title'].map((name) => el.getAttribute(name) ?? ''),
  );
  return [root.textContent ?? '', ...attributes].join('\n');
}

function expectNoEnglish() {
  const text = readable();
  // The pseudolocale brackets every message, so a page that shows none of them
  // rendered nothing and would pass the real check for the wrong reason.
  expect(text).toMatch(/\[[^\]]*[À-ӿ]/);
  const escaped = englishSentences.filter((sentence) => text.includes(sentence));
  expect(escaped).toEqual([]);
}

const signedIn = () => {
  const api = fakeApi({ signedIn: true });
  api.secrets.push({
    key: 'DB_PASSWORD',
    comment: 'the database password',
    versions: ['one', 'two'],
    updatedAt: '2026-09-12T09:00:00.000Z',
  });
  api.identities.push({
    id: 'id-1',
    name: 'jellyfin',
    clientId: 'client-1',
    lastLoginAt: '2026-09-12T08:00:00.000Z',
  });
  api.cliLogins.push({
    id: 'req-1',
    label: 'laptop',
    userCode: 'BCDF-GHJK',
    startedFrom: '192.0.2.10',
    status: 'pending',
  });
  return api;
};

async function open(api: FakeApi, path: string, heading: RegExp, level?: number) {
  const app = renderApp(api, path);
  await screen.findByRole('heading', { name: heading, level });
  return app;
}

// Every page title is bracketed under en-XA, which is enough to wait on
// without naming the accented text in each case.
const anyTitle = /^\[/;

describe('under the pseudolocale, no page shows an English sentence', () => {
  beforeAll(() => overwriteGetLocale(() => 'en-XA'));
  afterAll(() => overwriteGetLocale(() => 'en'));

  it('renders the home page and what it asks attention for from the catalogue', async () => {
    const api = signedIn();
    api.identities.push({ id: 'i1', name: 'ci', clientId: 'c1', lastLoginAt: null });
    api.instanceSettings.usersWithoutMfa = 2;
    await open(api, '/', anyTitle, 1);
    // The attention list is there too: the loader has already read the account.
    expect(screen.getAllByRole('heading', { level: 2 })).toHaveLength(4);
    expectNoEnglish();
  });

  it("renders a project's secrets from the catalogue", async () => {
    await open(signedIn(), secretsPath(), anyTitle);
    expectNoEnglish();
  });

  it('renders the project picker from the catalogue', async () => {
    await open(signedIn(), '/secrets?project=nonesuch', anyTitle, 1);
    expectNoEnglish();
  });

  it('renders a folder, its row menu and its dialogs from the catalogue', async () => {
    const api = signedIn();
    api.folders.push({ path: '/jellyfin' }, { path: '/jellyfin/db' });
    api.secrets.push({
      key: 'DB_ROOT_PASSWORD',
      comment: '',
      versions: ['one'],
      updatedAt: '2026-09-12T09:00:00.000Z',
      hidden: true,
      path: '/jellyfin',
    });
    await open(api, secretsPath('homelab', 'jellyfin'), anyTitle);
    expectNoEnglish();
    const user = userEvent.setup();
    await user.click(screen.getAllByRole('button', { name: /db/ })[0]);
    await screen.findByRole('menu');
    expectNoEnglish();
  });

  it('renders the project list from the catalogue', async () => {
    await open(signedIn(), '/projects', anyTitle);
    expectNoEnglish();
  });

  it('renders the new project dialog from the catalogue', async () => {
    await open(signedIn(), '/projects?new=true', anyTitle);
    await screen.findByRole('dialog');
    expectNoEnglish();
  });

  it("renders a project's settings from the catalogue", async () => {
    // level: 1 keeps this to the page's own title: General, Environments and
    // Danger zone are section headings of their own, also bracketed.
    await open(signedIn(), '/project-settings?project=homelab', anyTitle, 1);
    expectNoEnglish();
  });

  it("renders a project's access page from the catalogue", async () => {
    await open(signedIn(), '/access?project=homelab', anyTitle);
    expectNoEnglish();
  });

  it('renders the administration pages from the catalogue', async () => {
    await open(signedIn(), '/admin/users', anyTitle);
    expectNoEnglish();
  });

  it.each([
    'mfa_required_by_organization',
    'organization_session_expired',
    'organization_token_expired',
  ])("renders the organization door's %s page from the catalogue", async (code) => {
    const api = signedIn();
    api.fails('GET', '/api/v1/projects/homelab', 403, code, {
      organizationId: 'o1',
      organizationSlug: 'acme',
      organizationName: 'Acme',
    });
    renderApp(api, '/project-settings?project=homelab');
    await screen.findByRole('heading', { name: anyTitle });
    expectNoEnglish();
  });

  it("renders a failed page's own error screen from the catalogue", async () => {
    // The router's defaultErrorComponent, which has no page title of its own:
    // its sentence comes from the error's code, and its two buttons from the
    // shared words. Without it the library's hardcoded English is what shows.
    const api = signedIn();
    renderApp(api, '/access/roles/nonesuch?project=homelab');
    await screen.findByRole('alert');
    expectNoEnglish();
  });

  it('renders a group and its members from the catalogue', async () => {
    const api = signedIn();
    api.access.people.push({
      id: 'u1',
      name: 'Dana Okafor',
      email: 'dana@example.com',
      status: 'invited',
    });
    api.access.groups.push({
      id: 'g1',
      name: 'Platform',
      slug: 'platform',
      description: 'Everyone who runs shared infrastructure.',
      members: [
        { type: 'user', id: 'u1' },
        { type: 'identity', id: 'id-1' },
      ],
      projects: [
        {
          id: 'p1',
          slug: 'homelab',
          name: 'Homelab',
          roles: [{ id: 'r1', role: 'viewer' }],
        },
      ],
    });
    // This page carries several headings at once (the list pane, the group,
    // its Members and Reaches cards), unlike every other page here, so the
    // shared `open` helper's single-heading wait does not fit; any of them
    // appearing is enough to know the suspense boundary has resolved.
    renderApp(api, groupsPath('platform'));
    await screen.findAllByRole('heading');
    expectNoEnglish();
  });

  it('renders /admin/settings from the catalogue', async () => {
    // Its own open(), not the shared helper: this page's cards add h2s of
    // their own, so more than one heading starts with the pseudolocale's [.
    const api = signedIn();
    api.instanceSettings.usersWithoutMfa = 3;
    api.instanceSettings.hiddenRoleAssignments = { viewer: 2 };
    renderApp(api, '/admin/settings');
    await screen.findByRole('heading', { name: anyTitle, level: 1 });
    expectNoEnglish();
  });

  it('renders /admin/projects from the catalogue', async () => {
    const api = signedIn();
    api.projects[0]!.admins = ['Erik Steinke'];
    api.access.groups.push({ id: 'g1', slug: 'platform', name: 'Platform', memberCount: 5 });
    api.instancePrivileges.push({ id: 'priv-1', subject: { type: 'group', id: 'g1' } });
    renderApp(api, '/admin/projects');
    await screen.findByRole('heading', { name: anyTitle, level: 1 });
    expectNoEnglish();
  });

  it('renders the project switcher from the catalogue', async () => {
    await open(signedIn(), secretsPath(), anyTitle);
    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: /Homelab/ }));
    await screen.findByRole('menu');
    expectNoEnglish();
  });

  it('renders /identities from the catalogue', async () => {
    await open(signedIn(), '/identities', anyTitle);
    expectNoEnglish();
  });

  it('renders /account from the catalogue', async () => {
    const api = signedIn();
    api.account.pendingEmail = {
      email: 'ada@newdomain.example',
      expiresAt: '2026-09-13T10:00:00.000Z',
    };
    api.mfa.totp = { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null };
    api.mfa.passkeys = [{ id: 'pk-1', name: 'ThinkPad' }];
    api.mfa.recoveryCodesRemaining = 8;
    api.account.projects = [
      { id: 'p1', slug: 'homelab', name: 'Homelab', viaGroups: [], roles: [{ role: 'admin' }] },
    ];
    api.account.groups = [{ id: 'g1', slug: 'ops', name: 'Ops' }];
    renderApp(api, '/account');
    // Six section cards, each its own heading, unlike every other page here.
    await screen.findAllByRole('heading', { name: anyTitle });
    expectNoEnglish();
  });

  it("renders /account's security dialogs from the catalogue", async () => {
    // The authenticator dialog and the recovery codes, which no other case
    // reaches: they are the strings a person reads exactly once.
    renderApp(signedIn(), '/account');
    await screen.findAllByRole('heading', { name: anyTitle });
    const user = userEvent.setup();
    await user.click(
      screen.getByRole('button', { name: m.account_security_authenticator_set_up() }),
    );
    const dialog = await screen.findByRole('dialog');
    expectNoEnglish();

    await user.type(within(dialog).getByRole('textbox'), '492031');
    await user.click(within(dialog).getByRole('button', { name: m.totp_setup_turn_on() }));
    await screen.findByRole('dialog', { name: m.recovery_codes_title() });
    expectNoEnglish();
  });

  it('renders /cli-login from the catalogue', async () => {
    await open(signedIn(), '/cli-login?id=req-1', anyTitle);
    expectNoEnglish();
  });

  it('renders /login from the catalogue', async () => {
    await open(fakeApi(), '/login', anyTitle);
    expectNoEnglish();
  });

  it("renders /login's second step from the catalogue", async () => {
    const api = fakeApi({
      mfa: {
        totp: { confirmedAt: '2026-09-12T10:00:00.000Z', lastUsedAt: null },
        recoveryCodesRemaining: 10,
        passkeysAvailable: false,
      },
      serverFacts: { passkeysAvailable: false },
    });
    const user = userEvent.setup();
    await open(api, '/login', anyTitle);
    await user.type(screen.getByLabelText(m.login_email()), 'admin@example.com');
    await user.type(screen.getByLabelText(m.login_password()), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: m.login_submit() }));
    await screen.findByRole('heading', { name: m.sign_in_second_step_title() });
    expectNoEnglish();
    // The recovery-code way in, which has a field and a hint of its own.
    await user.click(screen.getByRole('button', { name: m.sign_in_use_recovery() }));
    expectNoEnglish();
  });

  it("renders /login's required set-up from the catalogue", async () => {
    const api = fakeApi({ requireMfa: 'everyone', serverFacts: { passkeysAvailable: false } });
    const user = userEvent.setup();
    await open(api, '/login', anyTitle);
    await user.type(screen.getByLabelText(m.login_email()), 'admin@example.com');
    await user.type(screen.getByLabelText(m.login_password()), 'correct horse battery');
    await user.click(screen.getByRole('button', { name: m.login_submit() }));
    await screen.findByRole('heading', { name: m.sign_in_enrol_title() });
    expectNoEnglish();
    await user.click(
      screen.getByRole('button', { name: (name) => name.includes(m.sign_in_enrol_totp()) }),
    );
    await screen.findByRole('heading', { name: m.totp_setup_title() });
    expectNoEnglish();
  });

  it('renders /setup from the catalogue', async () => {
    await open(fakeApi({ setupRequired: true }), '/setup', anyTitle);
    expectNoEnglish();
  });

  it('renders /invite/$token from the catalogue', async () => {
    const api = fakeApi();
    api.invitations.push({
      token: 'hki_1',
      email: 'dana@example.com',
      invitedByName: 'Erik Steinke',
      status: 'pending',
    });
    await open(api, '/invite/hki_1', anyTitle);
    expectNoEnglish();
  });

  it('renders /forgot-password from the catalogue', async () => {
    await open(fakeApi(), '/forgot-password', anyTitle);
    expectNoEnglish();
  });

  it('renders /reset-password/$token from the catalogue', async () => {
    const api = fakeApi();
    api.passwordResets.push({ token: 'hkr_1', status: 'pending' });
    await open(api, '/reset-password/hkr_1', anyTitle);
    expectNoEnglish();
  });

  it('renders /account/email/confirm/$token from the catalogue', async () => {
    const api = fakeApi({
      account: {
        pendingEmail: { email: 'ada@newdomain.example', expiresAt: '2026-09-13T10:00:00.000Z' },
        pendingEmailToken: 'hke_1',
      },
    });
    await open(api, '/account/email/confirm/hke_1', anyTitle);
    expectNoEnglish();
  });
});
