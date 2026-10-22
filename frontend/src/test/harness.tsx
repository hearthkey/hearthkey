/**
 * Test harness: a fake Hearthkey API behind `fetch`, and the real router
 * rendered at a path. Each test gets fresh state; nothing touches the network.
 */
import { Profiler } from 'react';
import type { ReactElement } from 'react';
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { UserEvent } from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import {
  RouterProvider,
  createBrowserHistory,
  createMemoryHistory,
  createRouter,
} from '@tanstack/react-router';
import { DirectionProvider } from '@base-ui/react/direction-provider';
import { expect, vi } from 'vitest';
import { projectColors, RouteError, RouteNotFound } from '@/components/platform';
import { routeTree } from '@/routeTree.gen';
import { directionFor } from '@/lib/direction';
import { forgetSession } from '@/lib/guard';
import { clearLinkTokens } from '@/lib/linkToken';
import { clearSignInNotice } from '@/lib/signInNotice';
import { can, matchGlob } from '@/lib/can';
import type {
  AccountSession,
  AdminProject,
  AdminUser,
  CliLoginStatus,
  Environment,
  ErrorBody,
  Folder,
  Group,
  GroupMember,
  GroupRef,
  GroupSource,
  GroupSubject,
  HiddenBy,
  Identity,
  InstancePrivilege,
  InstancePrivilegeKind,
  InstanceRole,
  IssuedLink,
  IssuedSession,
  MemberKind,
  Membership,
  OrganizationRef,
  OrganizationStanding,
  Overview,
  Passkey,
  UserRef,
  Principal,
  Privilege,
  Project,
  RequireMfa,
  ProjectColor,
  SecretOverwrite,
  Role,
  RoleAssignment,
  Rule,
  Secret,
  SessionKind,
  Subject,
  UserStatus,
} from '@/lib/api';

export interface FakeSecret {
  key: string;
  comment: string;
  versions: string[];
  updatedAt: string;
  /** Who wrote the current version; a name, as the server resolves one. */
  updatedByName?: string;
  /** The caller may see that this key exists but not read its value. */
  hidden?: boolean;
  /** Where it lives. Left out, a secret sits at the root of the first project's first environment. */
  project?: string;
  env?: string;
  path?: string;
}

/**
 * A folder row. Folders are one tree per project, shared by every
 * environment; the root is implied, so a test lists only the folders it
 * makes, and `path` is absolute, as the server stores it.
 */
export interface FakeFolder {
  path: string;
  description?: string;
  updatedAt?: string;
  /** As for a secret: left out, it sits in the first project. */
  project?: string;
}

export interface FakeEnvironment {
  id: string;
  name: string;
  slug: string;
  /** Roles and privileges that would need rewriting on a slug change, to
   * exercise the `environment_slug_in_use` confirmation; the organization's
   * own (`organizationRoles`, `organizationPrivileges`, `guardrails`) refuse
   * the change even with `rewriteRules`, as the server does. */
  refs?: {
    roles: number;
    privileges: number;
    organizationRoles?: number;
    organizationPrivileges?: number;
    guardrails?: number;
  };
}

export interface FakeProject {
  id: string;
  name: string;
  slug: string;
  description: string;
  /** Default `teal`. */
  color?: ProjectColor;
  environments: FakeEnvironment[];
  /** The caller's role slugs here. */
  roles: string[];
  viaGroups?: string[];
  /** The caller's rules here, when they differ from the ones every project gets. */
  permissions?: Rule[];
  /** The organization that owns it; default none (instance-level). */
  organization?: OrganizationRef | null;
  /** Default null: the level whose two-step requirement applies to the caller here. */
  mfaRequiredBy?: Project['mfaRequiredBy'];
  /** Default false: the session signed in without the second step its organization requires. */
  mfaRequired?: boolean;
  /** Default `warn`: what a PUT with `add` does when the key is there. */
  secretOverwrite?: SecretOverwrite;
  /** Slugs a new secret starts in; default none. */
  defaultEnvironments?: string[];
  /** Makes `:leave` answer `last_admin`, for a project the caller is the only admin of. */
  lastAdmin?: boolean;
  /** Default true: whether the signed-in user is a member of this project. */
  isMember?: boolean;
  /** Set to give it a deletion date; admin.projects lists it struck through with Restore. */
  deletedAt?: string | null;
  /** Names shown in admin.projects's Admins column (an instance-admin-only view). */
  admins?: string[];
}

/** Who besides an instance admin may create a project. */
export interface FakeInstancePrivilege {
  id: string;
  subject: Subject<InstancePrivilegeKind>;
  /** Default `project: create`. */
  permissions?: Rule[];
  /** The range it was granted for, as the create call sent it. */
  temporaryRange?: string | null;
  /** Unset or null: no expiry. */
  temporaryAccessEndTime?: string | null;
  expired?: boolean;
}

export interface FakeInstanceSettings {
  requireMfa: RequireMfa;
  hiddenBuiltInRoles: string[];
  usersWithoutMfa: number;
  hiddenRoleAssignments: Record<string, number>;
}

export interface FakeIdentity {
  id: string;
  name: string;
  clientId: string;
  lastLoginAt: string | null;
  organization?: OrganizationRef | null;
}

export interface Call {
  method: string;
  path: string;
  query: URLSearchParams;
  body: unknown;
}

export interface FakeCliLogin {
  id: string;
  label: string;
  /** The code the CLI printed; approving needs it. */
  userCode: string;
  startedFrom: string;
  status: CliLoginStatus;
}

export interface FakeSession {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName: string;
  instanceRole: InstanceRole | null;
  photoUrl: string | null;
  canCreateProjects: boolean;
  /** `/auth/me`'s owner: an organization owns this user. Default none. */
  organization?: OrganizationRef | null;
  /** `/auth/me`'s organization memberships. Default none. */
  organizations?: OrganizationStanding[];
  /** `/auth/me`'s: at the instance or in any organization. Default true. */
  canCreateIdentities?: boolean;
  /**
   * `identity: create` at the instance alone, which `/account`'s user carries
   * for an instance-level person and `POST /identities` with no
   * `organizationId` needs. Default `canCreateIdentities`. One naming an
   * organization needs that organization's standing to allow it.
   */
  instanceCanCreateIdentities?: boolean;
  canCreateOrganizations?: boolean;
}

export interface FakeInvitation {
  token: string;
  email: string;
  invitedByName: string;
  status: 'pending' | 'used' | 'expired';
  /** Answer the accept call with a step still to take, instead of a session. */
  mfaEnrollmentRequired?: boolean;
}

export interface FakePasswordReset {
  token: string;
  status: 'pending' | 'used' | 'expired';
}

export interface FakeAccountSession {
  id: string;
  kind: SessionKind;
  label: string;
  userAgent: string;
  createdFrom: string;
  authMethods: string[];
  /** Defaults to false; exactly one row should be true, the one this test drives. */
  current?: boolean;
  createdAt: string;
  lastUsedAt: string | null;
  expiresAt: string;
}

/** One registered passkey, as `GET /account/mfa` lists it. */
export interface FakePasskey {
  id: string;
  name: string;
  /** The credential's backup state: true for one that follows its owner
   * between devices, false for one that stays on the one it was made on. */
  synced?: boolean;
  createdAt?: string;
  lastUsedAt?: string | null;
}

/**
 * Two-step verification: what the Security card on `/account`
 * reads, and what the routes that add or remove a factor change. Its defaults
 * come from `account.mfa`, so a fixture that only wants the two-step badge
 * keeps working and gets a card that agrees with it.
 */
/**
 * The half-finished sign-in between the password step and the second one:
 * a token that is not a session and cannot be presented as one. It is
 * created by `/auth/login` or by accepting an invitation, spent by the call
 * that succeeds, and burnt by five wrong codes.
 */
export interface FakeChallenge {
  token: string;
  purpose: 'mfa_login' | 'mfa_enroll';
  /** The session this becomes once the second step goes through. */
  session: FakeSession;
  /** The password the account was created with, kept for the same reason. */
  password: string;
}

export interface FakeMfaState {
  totp: { confirmedAt: string; lastUsedAt: string | null } | null;
  passkeys: FakePasskey[];
  recoveryCodesRemaining: number;
  /** The one recovery code `/auth/mfa/recovery` accepts. */
  recoveryCode: string;
  /** Internal: the live sign-in challenge, put there by signing in. */
  challenge: FakeChallenge | null;
  /** Internal: the live `POST /auth/passkey/options` challenge. */
  passkeyChallengeId: string | null;
  /** False makes the page grey the passkeys row with the server's reason. */
  passkeysAvailable: boolean;
  requiredByPolicy: boolean;
  /** The one code `…/totp:confirm` and `/auth/step-up` accept. */
  code: string;
  /** What `mfa_code_invalid` reports, counted down by each wrong code. */
  attemptsLeft: number;
  /** An unconfirmed secret, from `POST /account/mfa/totp`. */
  pendingSecret: string | null;
  /**
   * True makes every route that changes a factor, the password or the email
   * answer 403 `step_up_required` until `POST /auth/step-up` has gone
   * through, the way the server does outside the ten-minute window.
   */
  stepUpRequired: boolean;
  steppedUp: boolean;
}

export interface FakeMfaOptions extends Partial<Omit<FakeMfaState, 'passkeys'>> {
  passkeys?: FakePasskey[];
}

export type FakeAccountGroup = GroupRef;

export interface FakeAccountProject {
  id: string;
  slug: string;
  name: string;
  /** Default `teal`. */
  color?: ProjectColor;
  organization?: OrganizationRef | null;
  viaGroups?: string[];
  roles: { role: string; temporaryAccessEndTime?: string | null }[];
}

/** `/account`'s own state: the fields `users.locale`, `mail_configured` and the
 * rest of the account page add beside the session fields every area already carries. */
export interface FakeAccountState {
  locale: string | null;
  mailConfigured: boolean;
  passwordChangedAt: string;
  mfa: { totp: boolean; passkeys: number };
  pendingEmail: { email: string; expiresAt: string } | null;
  pendingEmailToken: string;
  groups: FakeAccountGroup[];
  projects: FakeAccountProject[];
  sessions: FakeAccountSession[];
  /** A `photo_*` code `PUT /account/photo` answers instead of accepting the
   * bytes, for the refusals only the server can make. */
  photoUploadError: string | null;
}

export interface FakeAccountOptions {
  locale?: string | null;
  mailConfigured?: boolean;
  passwordChangedAt?: string;
  mfa?: { totp?: boolean; passkeys?: number };
  pendingEmail?: { email: string; expiresAt: string } | null;
  pendingEmailToken?: string;
  groups?: FakeAccountGroup[];
  projects?: FakeAccountProject[];
  sessions?: FakeAccountSession[];
  photoUploadError?: string | null;
}

// Access: who reaches a project, and as what. One option, `access`, holds the
// directory, the instance groups, the project's roles and its memberships,
// because the access page reads all four together.

/** A person as the directory and a member row know one. */
export interface FakePerson {
  id: string;
  name: string;
  email: string;
  photoUrl?: string | null;
  status?: UserStatus;
}

export interface FakeGroupRole {
  id: string;
  role: string;
  customRoleSlug?: string | null;
  isTemporary?: boolean;
  temporaryAccessEndTime?: string | null;
  expired?: boolean;
}

/** A project this group reaches, for its read-only Reaches list. */
export interface FakeGroupReach {
  id: string;
  slug: string;
  name: string;
  roles: FakeGroupRole[];
  /** Through the group's membership of the organization that owns the project. */
  inherited?: boolean;
  organization?: OrganizationRef | null;
}

/** A group, for the `/admin/groups` page and for picking one on
 * another admin page (invitations). `members` is the list that page edits; a
 * fixture that only needs a count gives `memberCount` instead. */
export interface FakeGroup {
  id: string;
  slug: string;
  name: string;
  description?: string;
  source?: GroupSource;
  instanceRole?: InstanceRole | null;
  /** Each entry is one user id or one identity id; a pair is unique. */
  members?: Principal[];
  memberCount?: number;
  projects?: FakeGroupReach[];
  /** The organization that owns it; none by default. */
  organization?: OrganizationRef | null;
}

/** A role assignable in the project. Built-ins carry their documents too. */
export interface FakeRole {
  slug: string;
  name: string;
  description?: string;
  builtIn?: boolean;
  permissions: Rule[];
  hidden?: boolean;
  hiddenBy?: HiddenBy | null;
  /** Set for a custom role the project's organization defines (read-only here). */
  organization?: OrganizationRef | null;
  /** Who holds it, for the role editor's "Assigned to" tab. */
  assignedTo?: FakeRoleAssignee[];
  /** Which project holds it. Left out, the first one. */
  project?: string;
}

/** One role held by a membership. `endsAt` makes it temporary. */
export interface FakeRoleAssignment {
  /** A built-in slug, or a custom role's slug. */
  role: string;
  temporaryRange?: string;
  /** When the window closes; already past means expired. */
  endsAt?: string;
}

export interface FakePrivilege {
  slug: string;
  permissions: Rule[];
  temporaryRange?: string;
  endsAt?: string;
}

export interface FakeMembership {
  id: string;
  type: MemberKind;
  /** The id of the person, identity or group it belongs to. */
  subjectId: string;
  roles: FakeRoleAssignment[];
  /** What the principal also holds through groups, as the server resolves it;
   * `organization` when the group reaches the project through its organization. */
  viaGroups?: { slug: string; roles: string[]; organization?: OrganizationRef | null }[];
  privileges?: FakePrivilege[];
  /** Makes this an inherited row: an organization membership whose project
   * roles reach this project. Its `roles` are those project roles. */
  inheritedFrom?: OrganizationRef;
  /** An instance-level principal's membership in an organization's project. */
  external?: boolean;
}

/** A forbid-only rule list the project's organization binds to everyone in it. */
export interface FakeGuardrail {
  /** The organization's slug. */
  organization: string;
  slug: string;
  permissions: Rule[];
}

export interface FakeAccess {
  people: FakePerson[];
  groups: FakeGroup[];
  roles: FakeRole[];
  memberships: FakeMembership[];
  /** Applied to every membership the explainer resolves. Default none. */
  guardrails?: FakeGuardrail[];
}

/** An ISO time a number of minutes from now, for a temporary grant's window. */
export const fromNow = (minutes: number) => new Date(Date.now() + minutes * 60_000).toISOString();

/** One membership that holds a role, for the role editor's "Assigned to" tab. */
export interface FakeRoleAssignee {
  /** The membership the assignment sits on; two roles may share one. */
  membershipId: string;
  kind: MemberKind;
  name: string;
  /** Set to make the assignment a temporary one. */
  endsAt?: string | null;
  expired?: boolean;
}

/** Someone besides the signed-in session, as `/admin/users` lists
 * them. The signed-in user is always in the list too, synthesised from
 * `session`, the way a real instance always includes the caller. */
export interface FakeUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  displayName?: string;
  status: UserStatus;
  /** Null for a person an organization owns, who then names it in `organization`. */
  instanceRole: InstanceRole | null;
  organization?: OrganizationRef | null;
  photoUrl?: string | null;
  mfa?: { totp?: boolean; passkeys?: number };
  /** Group ids, resolved against `groups` when the row is shaped. */
  groups?: string[];
  inviteExpiresAt?: string | null;
  lastLoginAt?: string | null;
}

export interface FakeApi {
  fetch: typeof fetch;
  calls: Call[];
  /** The signed-in user, or null. */
  session: FakeSession | null;
  password: string;
  setupRequired: boolean;
  /** The token POST /setup asks for; empty means it asks for none. */
  setupToken: string;
  projects: FakeProject[];
  /** The caller's own resolved rules, the same set in every project. */
  permissions: Rule[];
  folders: FakeFolder[];
  secrets: FakeSecret[];
  identities: FakeIdentity[];
  cliLogins: FakeCliLogin[];
  invitations: FakeInvitation[];
  passwordResets: FakePasswordReset[];
  account: FakeAccountState;
  /** Two-step verification, its own area. */
  mfa: FakeMfaState;
  access: FakeAccess;
  /** The folders the first project has, for the role editor's glob fields. */
  folderPaths: string[];
  /** Administration: users beyond the signed-in one, and the instance's own
   * two-step policy and hidden built-in project roles. */
  users: FakeUser[];
  /**
   * The most rows any list answers in one page, whatever `limit` asks for;
   * null for the server's own (`limit`, default 100, at most 1000). Lets a
   * test see a whole-list read follow `nextCursor` without a thousand rows.
   */
  pageCap: number | null;
  requireMfa: RequireMfa;
  hiddenBuiltInRoles: string[];
  instancePrivileges: FakeInstancePrivilege[];
  instanceSettings: FakeInstanceSettings;
  /** The GET /status fields about how this server is configured, other than
   * `mailConfigured`, which the account area already owns. */
  serverFacts: { publicUrl: string; passkeysAvailable: boolean };
  /** When true every request fails as the browser reports an unreachable server. */
  outage: boolean;
  /**
   * One route this server refuses, so a test can fail a single read while the
   * rest of the page still answers: `api.fails('GET', '/api/v1/groups')`, with
   * the same full path `find` takes. Defaults to 404 `route_not_found`, which
   * is what a server without that route yet answers. Returns the undo, for a
   * test that then asks the page to try again. `params` are the error's own,
   * for a code that names something (an organization's door names it).
   */
  fails(
    method: string,
    path: string,
    status?: number,
    code?: string,
    params?: Record<string, unknown>,
  ): () => void;
  /** Find the calls to one method and path. */
  find(method: string, path: string): Call[];
}

const user: FakeSession = {
  id: 'u1',
  email: 'admin@example.com',
  firstName: 'Ada',
  lastName: 'Lovelace',
  displayName: 'Ada Lovelace',
  instanceRole: 'admin',
  photoUrl: null,
  canCreateProjects: true,
  organization: null,
  organizations: [],
  canCreateIdentities: true,
  canCreateOrganizations: false,
};
const now = '2026-09-12T10:00:00.000Z';

/** What the server resolves for a project admin: every action on every subject. */
export const adminPermissions: Rule[] = [
  { subject: 'secrets', action: ['describeSecret', 'readValue', 'create', 'edit', 'delete'] },
  { subject: 'secret-folders', action: ['read', 'create', 'edit', 'delete'] },
  { subject: 'environments', action: ['read', 'create', 'edit', 'delete'] },
  { subject: 'member', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
  { subject: 'identity', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
  { subject: 'groups', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
  { subject: 'role', action: ['read', 'create', 'edit', 'delete'] },
  { subject: 'project', action: ['edit', 'delete'] },
  { subject: 'audit-logs', action: ['read'] },
];

/**
 * The four roles the server ships, with their documents. A test
 * that needs a custom role adds it to this list.
 */
export const builtInRoles = (): FakeRole[] => [
  {
    slug: 'admin',
    name: 'Admin',
    builtIn: true,
    description: 'Every action on every subject.',
    permissions: adminPermissions,
  },
  {
    slug: 'member',
    name: 'Developer',
    builtIn: true,
    description: 'Everything on secrets and folders; read on the rest.',
    permissions: [
      { subject: 'secrets', action: ['describeSecret', 'readValue', 'create', 'edit', 'delete'] },
      { subject: 'secret-folders', action: ['read', 'create', 'edit', 'delete'] },
      { subject: 'environments', action: ['read'] },
      { subject: 'member', action: ['read'] },
      { subject: 'identity', action: ['read'] },
      { subject: 'groups', action: ['read'] },
      { subject: 'role', action: ['read'] },
    ],
  },
  {
    slug: 'viewer',
    name: 'Viewer',
    builtIn: true,
    description: 'Describe and read secrets; read on everything else.',
    permissions: [
      { subject: 'secrets', action: ['describeSecret', 'readValue'] },
      { subject: 'secret-folders', action: ['read'] },
      { subject: 'environments', action: ['read'] },
      { subject: 'member', action: ['read'] },
      { subject: 'identity', action: ['read'] },
      { subject: 'groups', action: ['read'] },
      { subject: 'role', action: ['read'] },
    ],
  },
  { slug: 'no-access', name: 'No access', builtIn: true, description: 'Nothing.', permissions: [] },
];

/** A project nobody has joined yet: the four built-in roles and no members. */
export const defaultAccess = (): FakeAccess => ({
  people: [],
  groups: [],
  roles: builtInRoles(),
  memberships: [],
});

/** One project with the three environments a new one is created with. */
export const defaultProjects = (): FakeProject[] => [
  {
    id: 'p1',
    name: 'Homelab',
    slug: 'homelab',
    description: 'Everything on the rack.',
    roles: ['admin'],
    environments: [
      { id: 'e1', name: 'Development', slug: 'dev' },
      { id: 'e2', name: 'Staging', slug: 'staging' },
      { id: 'e3', name: 'Production', slug: 'prod' },
    ],
  },
];

function json(status: number, body?: unknown) {
  return status === 204
    ? new Response(null, { status })
    : new Response(JSON.stringify(body), {
        status,
        headers: { 'Content-Type': 'application/json' },
      });
}

/**
 * Every call but the photo upload sends JSON. That one sends the image bytes,
 * which are recorded as the `Blob` they are so a test can assert on
 * their type and size rather than on a string that would not parse.
 */
function parseBody(raw: BodyInit | null | undefined): unknown {
  if (raw === undefined || raw === null) return undefined;
  return typeof raw === 'string' ? JSON.parse(raw) : raw;
}

const fail = (status: number, code: string, message: string, params?: Record<string, unknown>) =>
  json(status, { error: params ? { code, message, params } : { code, message } });

/** For an area's fake built on top of this one (`organizations.ts`): the same answers and paging. */
export { fail as fakeFail, json as fakeJson, paged as fakePaged, matchesSearch as fakeMatches };

/** The fake server's key policy: a colon is set to warn, so it must be acknowledged. */
const keyWarnings = (key: string): ErrorBody[] =>
  key.includes(':')
    ? [{ code: 'key_colon', message: 'key must not contain a colon', params: { found: ':' } }]
    : [];

let nextId = 1;

/** One session, this device, signed in with a password: the default `/account`
 * ships so a test that only cares about something else does not have to set
 * one up. */
const defaultAccountSessions = (): FakeAccountSession[] => [
  {
    id: 'sess-1',
    kind: 'browser',
    label: '',
    userAgent: 'Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0',
    createdFrom: '10.0.0.23',
    authMethods: ['pwd'],
    current: true,
    createdAt: now,
    lastUsedAt: now,
    expiresAt: '2026-10-12T10:00:00.000Z',
  },
];

const passkeyRow = (p: FakePasskey): Passkey => ({
  id: p.id,
  name: p.name,
  synced: p.synced ?? false,
  createdAt: p.createdAt ?? now,
  lastUsedAt: p.lastUsedAt ?? null,
});

/** The ten codes the server makes, shown once. Fixed so a test can read them
 * back off the screen and assert where they did, and did not, end up. */
export const fakeRecoveryCodes = () =>
  Array.from({ length: 10 }, (_, i) => `c${i}k2-m9qx-c4vd-8rt${i}`);

/**
 * `GET /account` carries a two-step summary of its own (the `mfa` field of
 * the user shape) and `GET /account/mfa` carries the detail. They are the
 * same fact, so the summary is kept from the one store rather than set twice.
 */
function syncMfaSummary(state: FakeApi) {
  state.account.mfa = { totp: state.mfa.totp !== null, passkeys: state.mfa.passkeys.length };
}

/**
 * What the password step answers when a session is not the whole answer:
 * `mfaRequired` for an account that has a factor, `mfaEnrollmentRequired`
 * where policy asks for one and the account has none, and null when the
 * session is the answer. Either way it creates the challenge and sets nothing
 * else: no session exists until the step that finishes it.
 *
 * The fake keeps one set of factors, `state.mfa`, so they are this account's
 * whoever is signing in — which is all one signed-in person needs.
 */
function loginResult(
  state: FakeApi,
  who: FakeSession,
  password: string,
  enrolmentRequired = false,
) {
  const hasFactor = state.mfa.totp !== null || state.mfa.passkeys.length > 0;
  const enforced =
    enrolmentRequired ||
    state.requireMfa === 'everyone' ||
    (state.requireMfa === 'admins' && who.instanceRole === 'admin');
  if (!hasFactor && !enforced) return null;

  state.mfa.challenge = {
    token: `hkm_${nextId++}`,
    purpose: hasFactor ? 'mfa_login' : 'mfa_enroll',
    session: who,
    password,
  };
  // Strongest first, and never a method the account has not got.
  const methods: string[] = [];
  if (state.mfa.passkeysAvailable && (!hasFactor || state.mfa.passkeys.length > 0)) {
    methods.push('passkey');
  }
  if (!hasFactor || state.mfa.totp !== null) methods.push('totp');
  if (hasFactor && state.mfa.recoveryCodesRemaining > 0) methods.push('recovery');

  const answer = { mfaToken: state.mfa.challenge.token, methods, expiresIn: 300 };
  return hasFactor ? { mfaRequired: true, ...answer } : { mfaEnrollmentRequired: true, ...answer };
}

/**
 * What a test may set up, one field per area of the API, so a later page adds
 * its own area rather than changing what other tests rely on. Everything has a
 * working default: one signed-out visitor, one project with three
 * environments, and the permissions of a project admin.
 */
export interface FakeApiOptions {
  signedIn?: boolean;
  setupRequired?: boolean;
  /** Makes setup ask for this token, as HEARTHKEY_REQUIRE_SETUP_TOKEN does. */
  setupToken?: string;
  /** Overrides for the signed-in user, for instance `{instanceRole: 'member'}`. */
  session?: Partial<FakeSession>;
  projects?: FakeProject[];
  permissions?: Rule[];
  folders?: FakeFolder[];
  secrets?: FakeSecret[];
  identities?: FakeIdentity[];
  cliLogins?: FakeCliLogin[];
  invitations?: FakeInvitation[];
  passwordResets?: FakePasswordReset[];
  account?: FakeAccountOptions;
  /** Two-step verification; left out, it follows `account.mfa`. */
  mfa?: FakeMfaOptions;
  /** The directory, the groups, the project's roles and its memberships. */
  access?: Partial<FakeAccess>;
  /** The project's roles, the same list as `access.roles`. Left out, the four built-ins. */
  roles?: FakeRole[];
  /** The folders a glob field in the role editor is checked against. */
  folderPaths?: string[];
  /** Administration: everyone but the signed-in user, and the instance's own settings. */
  users?: FakeUser[];
  /** Caps every list's page at this many rows, to test a whole-list read following the cursor. */
  pageCap?: number;
  /** The instance's groups, the same list as `access.groups`. */
  groups?: FakeGroup[];
  /** Whether the server can send mail, which `/status` and the account page also read. */
  mailConfigured?: boolean;
  requireMfa?: RequireMfa;
  hiddenBuiltInRoles?: string[];
  instancePrivileges?: FakeInstancePrivilege[];
  instanceSettings?: Partial<FakeInstanceSettings>;
  serverFacts?: Partial<FakeApi['serverFacts']> & { mailConfigured?: boolean };
}

/**
 * A role states who holds it (`assignedTo`), which is how the role editor's
 * fixtures read; the access page keeps the same fact as a membership. They are
 * one store, so the roles page's fixture is turned into memberships here and
 * `…/memberships` is served from one place.
 */
function seedAssignees(state: FakeApi) {
  for (const role of state.access.roles) {
    for (const a of role.assignedTo ?? []) {
      let membership = state.access.memberships.find((m) => m.id === a.membershipId);
      if (!membership) {
        const subjectId = `subject-${a.membershipId}`;
        membership = { id: a.membershipId, type: a.kind, subjectId, roles: [] };
        state.access.memberships.push(membership);
        if (a.kind === 'user') {
          state.access.people.push({ id: subjectId, name: a.name, email: `${subjectId}@test` });
        }
        if (a.kind === 'identity') {
          state.identities.push({
            id: subjectId,
            name: a.name,
            clientId: subjectId,
            lastLoginAt: null,
          });
        }
        if (a.kind === 'group') {
          state.access.groups.push({
            id: subjectId,
            slug: subjectId,
            name: a.name,
            memberCount: 0,
          });
        }
      }
      membership.roles.push({ role: role.slug, endsAt: a.endsAt ?? undefined });
    }
  }
}

/**
 * The role editor checks a path glob against the project's real folders. They
 * are the secrets pages' `folders`, so a `folderPaths` fixture is folded into
 * that one store rather than answering its own route.
 */
function seedFolderPaths(state: FakeApi) {
  for (const path of state.folderPaths) {
    if (path === '/') continue;
    if (state.folders.some((f) => f.path === path)) continue;
    state.folders.push({ path });
  }
}

/** Builds the fake API. Pass `signedIn: true` for a session the cookie would carry. */
export function fakeApi(opts: FakeApiOptions = {}): FakeApi {
  /** The routes `fails()` has been told to refuse, and what each answers. */
  const failures = new Map<
    string,
    { status: number; code: string; params?: Record<string, unknown> }
  >();
  const state: FakeApi = {
    calls: [],
    session: opts.signedIn ? { ...user, ...opts.session } : null,
    password: 'correct horse battery',
    setupRequired: opts.setupRequired ?? false,
    setupToken: opts.setupToken ?? '',
    projects: opts.projects ?? defaultProjects(),
    permissions: opts.permissions ?? adminPermissions,
    folders: opts.folders ?? [],
    secrets: opts.secrets ?? [],
    identities: opts.identities ?? [],
    cliLogins: opts.cliLogins ?? [],
    invitations: opts.invitations ?? [],
    passwordResets: opts.passwordResets ?? [],
    account: {
      locale: opts.account?.locale ?? null,
      mailConfigured:
        opts.mailConfigured ??
        opts.serverFacts?.mailConfigured ??
        opts.account?.mailConfigured ??
        true,
      passwordChangedAt: opts.account?.passwordChangedAt ?? now,
      mfa: { totp: opts.account?.mfa?.totp ?? false, passkeys: opts.account?.mfa?.passkeys ?? 0 },
      pendingEmail: opts.account?.pendingEmail ?? null,
      pendingEmailToken: opts.account?.pendingEmailToken ?? 'hke_test',
      groups: opts.account?.groups ?? [],
      projects: opts.account?.projects ?? [],
      sessions: opts.account?.sessions ?? defaultAccountSessions(),
      photoUploadError: opts.account?.photoUploadError ?? null,
    },
    mfa: {
      totp:
        opts.mfa?.totp !== undefined
          ? opts.mfa.totp
          : opts.account?.mfa?.totp
            ? { confirmedAt: now, lastUsedAt: now }
            : null,
      passkeys:
        opts.mfa?.passkeys ??
        Array.from({ length: opts.account?.mfa?.passkeys ?? 0 }, (_, i) => ({
          id: `pk-${i + 1}`,
          name: `Passkey ${i + 1}`,
        })),
      recoveryCodesRemaining: opts.mfa?.recoveryCodesRemaining ?? 0,
      recoveryCode: opts.mfa?.recoveryCode ?? fakeRecoveryCodes()[0]!,
      challenge: null,
      passkeyChallengeId: null,
      passkeysAvailable: opts.mfa?.passkeysAvailable ?? opts.serverFacts?.passkeysAvailable ?? true,
      requiredByPolicy: opts.mfa?.requiredByPolicy ?? false,
      code: opts.mfa?.code ?? '492031',
      attemptsLeft: opts.mfa?.attemptsLeft ?? 5,
      pendingSecret: opts.mfa?.pendingSecret ?? null,
      stepUpRequired: opts.mfa?.stepUpRequired ?? false,
      steppedUp: opts.mfa?.steppedUp ?? false,
    },
    access: {
      ...defaultAccess(),
      ...opts.access,
      ...(opts.roles ? { roles: opts.roles } : {}),
      ...(opts.groups ? { groups: opts.groups } : {}),
    },
    folderPaths: opts.folderPaths ?? [],
    users: opts.users ?? [],
    pageCap: opts.pageCap ?? null,
    requireMfa: opts.requireMfa ?? 'off',
    hiddenBuiltInRoles: opts.hiddenBuiltInRoles ?? [],
    instancePrivileges: opts.instancePrivileges ?? [],
    instanceSettings: {
      requireMfa: opts.requireMfa ?? 'off',
      hiddenBuiltInRoles: opts.hiddenBuiltInRoles ?? [],
      usersWithoutMfa: 0,
      hiddenRoleAssignments: {},
      ...opts.instanceSettings,
    },
    serverFacts: {
      publicUrl: opts.serverFacts?.publicUrl ?? 'https://hearthkey.example',
      passkeysAvailable: opts.serverFacts?.passkeysAvailable ?? true,
    },
    outage: false,
    fails: (method, path, status = 404, code = 'route_not_found', params) => {
      failures.set(`${method} ${path}`, { status, code, params });
      return () => failures.delete(`${method} ${path}`);
    },
    find: (method, path) => state.calls.filter((c) => c.method === method && c.path === path),
    fetch: async (input, init) => {
      const url = new URL(typeof input === 'string' ? input : (input as Request).url, 'http://ui');
      const method = init?.method ?? 'GET';
      const body = parseBody(init?.body);
      state.calls.push({ method, path: url.pathname, query: url.searchParams, body });
      if (state.outage) throw new TypeError('Failed to fetch');
      // Refused before the dispatcher sees it, so one route can fail while
      // every other one on the page still answers as it would.
      const refusal = failures.get(`${method} ${url.pathname}`);
      if (refusal) return fail(refusal.status, refusal.code, refusal.code, refusal.params);
      return handle(state, method, url.pathname, url.searchParams, body);
    },
  };
  seedAssignees(state);
  seedFolderPaths(state);
  syncMfaSummary(state);
  return state;
}

/**
 * Paging over rows a handler has already filtered and put in order:
 * `limit` (default 100, at most 1000, else 400 `limit_invalid`), a keyset
 * cursor that names a row's sort key and the filters it was issued under
 * (400 `cursor_invalid` with any other filters, or when it is not one),
 * `totalCount`, every row the query matches across all pages, `offset`, the
 * rows before this page's first, and `prevCursor`, the page ending just before
 * this one. `keyOf` is the row's sort key, in the route's order; `extra` rides
 * along in the answer.
 */
function paged<T>(
  state: FakeApi,
  q: URLSearchParams,
  plural: string,
  rows: T[],
  keyOf: (row: T, index: number) => string,
  extra: Record<string, unknown> = {},
): Response {
  const page = pageRows(state, q, rows, keyOf);
  if (page instanceof Response) return page;
  return json(200, {
    ...extra,
    [plural]: page.rows,
    nextCursor: page.nextCursor,
    prevCursor: page.prevCursor,
    offset: page.offset,
    totalCount: page.totalCount,
  });
}

/** One page as `paged` answers it, before it is an answer. */
interface FakePage<T> {
  rows: T[];
  nextCursor: string | null;
  prevCursor: string | null;
  offset: number;
  totalCount: number;
}

/**
 * `paged` before it is an answer: one page of `rows`, or the refusal. A
 * cursor is one of three: `after` a key (Next), `before` a key (Previous: the
 * `limit` rows just before it, fewer when they are the first rows), or the
 * start ending before a key, which is what a previous page that holds the
 * first rows is given, so it answers exactly the rows before and no more.
 */
function pageRows<T>(
  state: FakeApi,
  q: URLSearchParams,
  rows: T[],
  keyOf: (row: T, index: number) => string,
): Response | FakePage<T> {
  const span = pageWindow(state, q);
  if (span instanceof Response) return span;
  const keyed = rows.map((row, i) => ({ row, key: keyOf(row, i) }));
  keyed.sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0));
  let from: number;
  let to: number;
  const at = span.at;
  if (at === null) {
    from = 0;
    to = Math.min(keyed.length, span.limit);
  } else if (at.after !== undefined) {
    from = keyed.filter((r) => r.key <= at.after!).length;
    to = Math.min(keyed.length, from + span.limit);
  } else {
    to = keyed.filter((r) => r.key < at.before!).length;
    from = at.start ? 0 : Math.max(0, to - span.limit);
    if (at.start) to = Math.min(to, span.limit);
  }
  const page = keyed.slice(from, to);
  const first = page[0];
  const last = page[page.length - 1];
  // Where this page starts: its first row, or, for a page a delete emptied,
  // just past the key its cursor named (the smallest string after it).
  const boundary = first ? first.key : at?.after !== undefined ? `${at.after}\u0000` : null;
  let prevCursor: string | null = null;
  if (from > 0 && boundary !== null) {
    prevCursor = span.cursor(
      from <= span.limit ? { start: true, before: boundary } : { before: boundary },
    );
  }
  return {
    rows: page.map((r) => r.row),
    nextCursor: to < keyed.length && last ? span.cursor({ after: last.key }) : null,
    prevCursor,
    offset: from,
    totalCount: rows.length,
  };
}

/** A row's place in a list the route keeps in the order it was made, as a sort key. */
const inOrder = (_row: unknown, index: number) => String(index).padStart(8, '0');

/** Where a fake cursor points: after a key, before one, or from the start up to one. */
interface FakeCursorAt {
  after?: string;
  before?: string;
  start?: boolean;
}

/** Where one page starts and how long it is, or the refusal for a bad one. */
function pageWindow(
  state: FakeApi,
  q: URLSearchParams,
): Response | { limit: number; at: FakeCursorAt | null; cursor: (at: FakeCursorAt) => string } {
  const raw = q.get('limit');
  let limit = 100;
  if (raw !== null) {
    limit = /^[0-9]+$/.test(raw) ? Number(raw) : 0;
    if (limit < 1 || limit > 1000) {
      return fail(400, 'limit_invalid', 'limit must be between 1 and 1000', { max: 1000 });
    }
  }
  if (state.pageCap) limit = Math.min(limit, state.pageCap);
  // Everything but the page itself: a cursor is good only with these.
  const filters = [...q.entries()]
    .filter(([name]) => name !== 'limit' && name !== 'cursor')
    .map(([name, value]) => `${name}=${value}`)
    .sort()
    .join('&');
  let at: FakeCursorAt | null = null;
  const cursor = q.get('cursor');
  if (cursor) {
    try {
      const parsed = JSON.parse(atob(cursor)) as {
        k?: unknown;
        b?: unknown;
        s?: unknown;
        f?: unknown;
      };
      if (parsed.f !== filters) throw new Error('mismatch');
      if (typeof parsed.k === 'string') at = { after: parsed.k };
      else if (typeof parsed.b === 'string') at = { before: parsed.b, start: parsed.s === 1 };
      else throw new Error('not a cursor');
    } catch {
      return fail(400, 'cursor_invalid', 'that cursor is not valid for this query');
    }
  }
  return {
    limit,
    at,
    cursor: (to) =>
      btoa(
        JSON.stringify(
          to.after !== undefined
            ? { k: to.after, f: filters }
            : { b: to.before, ...(to.start ? { s: 1 } : {}), f: filters },
        ),
      ),
  };
}

/** Whether `needle` (case-insensitive, empty for everything) is in any of `words`. */
const matchesSearch = (needle: string | null, ...words: (string | null | undefined)[]) => {
  const n = (needle ?? '').toLowerCase();
  return n === '' || words.some((w) => (w ?? '').toLowerCase().includes(n));
};

/** Where one secret sits: a project slug, an environment slug and a folder path. */
interface Where {
  project: string;
  env: string;
  path: string;
}

const secretRow = (s: FakeSecret, where: Where): Secret => ({
  id: `s-${where.project}-${where.env}-${where.path}-${s.key}`,
  key: s.key,
  path: where.path,
  comment: s.comment,
  version: s.versions.length,
  secretValueHidden: s.hidden ?? false,
  updatedBy: { type: 'user', id: user.id },
  updatedByName: s.updatedByName ?? 'Admin',
  createdAt: now,
  updatedAt: s.updatedAt,
});

/** The folder one level up; the root is its own parent, as on the server. */
const parentOf = (path: string) => {
  const cut = path.lastIndexOf('/');
  return cut <= 0 ? '/' : path.slice(0, cut);
};

const childOf = (parent: string, name: string) =>
  parent === '/' ? `/${name}` : `${parent}/${name}`;

/** Everything a path covers: the folder itself and its whole subtree. */
const under = (path: string, other: string) => other === path || other.startsWith(path + '/');

/** Where a row sits: what it says, else the first project's first environment, at the root. */
function whereOf(state: FakeApi, row: { project?: string; env?: string; path?: string }): Where {
  const first = state.projects[0];
  return {
    project: row.project ?? first?.slug ?? '',
    env: row.env ?? first?.environments[0]?.slug ?? '',
    path: row.path ?? '/',
  };
}

const sameWhere = (a: Where, b: Where) =>
  a.project === b.project && a.env === b.env && a.path === b.path;

/** Ids are derived, so a folder keeps one across a rename in this fake. */
const folderId = (project: string, path: string) => `f-${project}-${path}`;

/** Which project a row belongs to: what it says, else the first project. */
const projectOf = (state: FakeApi, row: { project?: string }) =>
  row.project ?? state.projects[0]?.slug ?? '';

/** The caller's rules in one project: its own, else the instance-wide set. */
const rulesIn = (state: FakeApi, project: string) =>
  state.projects.find((p) => p.slug === project)?.permissions ?? state.permissions;

/**
 * Whether the caller may describe a secret. The listings and the overview
 * hide one they may not, as the server's scoped queries do.
 */
const describable = (state: FakeApi, s: FakeSecret) => {
  const w = whereOf(state, s);
  return can(rulesIn(state, w.project), 'secrets', 'describeSecret', {
    environment: w.env,
    secretPath: w.path,
    secretName: s.key,
  });
};

/**
 * One folder as the server answers it: the project's, in no environment, with
 * the secrets directly in it counted across every environment.
 */
function folderRow(state: FakeApi, folder: FakeFolder, projectId: string): Folder {
  const project = projectOf(state, folder);
  const path = folder.path;
  return {
    id: folderId(project, path),
    name: path.slice(path.lastIndexOf('/') + 1),
    path,
    parentId: path === '/' ? null : folderId(project, parentOf(path)),
    projectId,
    description: folder.description ?? '',
    secretCount: state.secrets.filter((s) => {
      const w = whereOf(state, s);
      return w.project === project && w.path === path && describable(state, s);
    }).length,
    folderCount: state.folders.filter(
      (f) => projectOf(state, f) === project && f.path !== '/' && parentOf(f.path) === path,
    ).length,
    createdAt: now,
    updatedAt: folder.updatedAt ?? now,
  };
}

const identityRow = (i: FakeIdentity): Identity => ({
  ...i,
  organization: i.organization ?? null,
  createdBy: null,
  createdAt: now,
  updatedAt: now,
});

const groupRef = (id: string, groups: FakeGroup[]): GroupRef | null => {
  const g = groups.find((x) => x.id === id);
  return g ? { id: g.id, slug: g.slug, name: g.name } : null;
};

/** How many principals a group holds: its members when a test lists them, else the count it gave. */
const memberCountOf = (g: FakeGroup) => (g.members ? g.members.length : (g.memberCount ?? 0));

/** A group named as the subject of a membership or a grant (the server's GroupSubject). */
const groupSubjectRow = (g: FakeGroup): GroupSubject => ({
  id: g.id,
  slug: g.slug,
  name: g.name,
  memberCount: memberCountOf(g),
});

const groupRow = (g: FakeGroup): Group => ({
  id: g.id,
  name: g.name,
  slug: g.slug,
  description: g.description ?? '',
  instanceRole: g.instanceRole ?? null,
  canCreateProjects: g.instanceRole === 'admin',
  source: g.source ?? 'local',
  memberCount: memberCountOf(g),
  organization: g.organization ?? null,
  createdAt: now,
  updatedAt: now,
});

const userRow = (u: FakeUser, groups: FakeGroup[]): AdminUser => ({
  id: u.id,
  email: u.email,
  firstName: u.firstName,
  lastName: u.lastName,
  displayName: u.displayName ?? '',
  name: u.displayName || `${u.firstName} ${u.lastName}`.trim(),
  photoUrl: u.photoUrl ?? null,
  status: u.status,
  instanceRole: u.instanceRole,
  organization: u.organization ?? null,
  canCreateProjects: u.instanceRole === 'admin',
  canCreateIdentities: u.instanceRole === 'admin',
  mfa: { totp: u.mfa?.totp ?? false, passkeys: u.mfa?.passkeys ?? 0 },
  groups: (u.groups ?? []).map((id) => groupRef(id, groups)).filter((g) => g !== null),
  inviteExpiresAt: u.inviteExpiresAt ?? null,
  lastLoginAt: u.lastLoginAt ?? null,
  createdAt: now,
  updatedAt: now,
});

/** The signed-in user, shaped as their own row: a real instance always lists
 * the caller too, and this is the only way this fake ever gets to be one. */
const selfUserRow = (session: FakeSession): AdminUser => ({
  id: session.id,
  email: session.email,
  firstName: session.firstName,
  lastName: session.lastName,
  displayName: session.displayName,
  name: session.displayName || `${session.firstName} ${session.lastName}`.trim(),
  photoUrl: session.photoUrl,
  status: 'active',
  // Only an instance-level user reaches the users page, so the self row is one.
  instanceRole: session.instanceRole ?? 'member',
  organization: null,
  canCreateProjects: session.canCreateProjects,
  canCreateIdentities: session.canCreateIdentities ?? false,
  mfa: { totp: false, passkeys: 0 },
  groups: [],
  inviteExpiresAt: null,
  lastLoginAt: now,
  createdAt: now,
  updatedAt: now,
});

/** Whether `role` on `id` would leave the instance with no admin at all,
 * counting the synthesised session row alongside `state.users`. */
function wouldLeaveNoAdmin(state: FakeApi, id: string, currentRole: InstanceRole | null): boolean {
  if (currentRole !== 'admin') return false;
  const isSessionAdmin = state.session?.instanceRole === 'admin';
  const otherAdmins = state.users.filter(
    (u) => u.id !== id && u.instanceRole === 'admin' && u.status !== 'disabled',
  ).length;
  const admins = otherAdmins + (isSessionAdmin && state.session?.id !== id ? 1 : 0);
  return admins === 0;
}

let linkTokenSeq = 1;
const linkResult = (state: FakeApi, prefix: string, body: { sendMail?: boolean }): IssuedLink => ({
  link: `${prefix}${linkTokenSeq++}`,
  linkExpiresAt: '2026-09-23T10:00:00.000Z',
  mailSent: state.account.mailConfigured && body.sendMail !== false,
});

const groupMemberId = (member: Principal) => `${member.type}:${member.id}`;

function groupMemberRow(state: FakeApi, member: Principal): GroupMember {
  if (member.type === 'user') {
    const u = state.access.people.find((x) => x.id === member.id);
    return {
      id: groupMemberId(member),
      user: u ? userRefRow(u) : null,
      identity: null,
      createdAt: now,
    };
  }
  const i = state.identities.find((x) => x.id === member.id);
  return {
    id: groupMemberId(member),
    user: null,
    identity: i ? { id: i.id, name: i.name } : null,
    createdAt: now,
  };
}

const environmentRow = (e: FakeEnvironment, index: number): Environment => ({
  id: e.id,
  name: e.name,
  slug: e.slug,
  position: index,
  createdAt: now,
  updatedAt: now,
});

const projectRow = (p: FakeProject): Project => ({
  id: p.id,
  name: p.name,
  slug: p.slug,
  description: p.description,
  color: p.color ?? 'teal',
  organization: p.organization ?? null,
  mfaRequiredBy: p.mfaRequiredBy ?? null,
  mfaRequired: p.mfaRequired ?? false,
  secretOverwrite: p.secretOverwrite ?? 'warn',
  defaultEnvironments: p.environments
    .map((e) => e.slug)
    .filter((slug) => (p.defaultEnvironments ?? []).includes(slug)),
  environments: p.environments.map(environmentRow),
  roles: p.roles,
  viaGroups: p.viaGroups ?? [],
  isMember: p.isMember ?? true,
  deletedAt: p.deletedAt ?? null,
  createdAt: now,
  updatedAt: now,
});

/** The instance-admin `?all=true` view: the one listing the server adds `admins` to. */
const adminProjectRow = (p: FakeProject): AdminProject => ({
  ...projectRow(p),
  admins: (p.admins ?? []).map((name, i) => ({
    id: `admin-${p.id}-${i}`,
    email: `admin-${p.id}-${i}@example.com`,
    name,
    photoUrl: null,
    status: 'active',
  })),
});

/** The maximum is up to the server; the fake picks one so
 * `too_many_environments` can be exercised. */
const maxEnvironments = 20;

const slugGrammar = /^[a-z0-9]+(-[a-z0-9]+)*$/;

/** A slug the caller did not type: derived from the name, same rule as the server's. */
const fakeSlugify = (name: string) =>
  name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64) || 'x';
/**
 * The overview's response: what is directly in `path`, across every
 * environment of `project`, filtered the way the server's scoped queries
 * filter it. The folders are the project's own tree, every one the
 * caller may read, with a count per environment: 0 where an environment holds
 * nothing there, null where the caller has no access to it. The keys are those
 * at the path in any environment, present, missing, or null where the caller
 * may not describe that key there.
 */
function overviewRow(
  state: FakeApi,
  project: FakeProject,
  path: string,
): Pick<Overview, 'path' | 'environments' | 'folders' | 'keys'> {
  const perms = rulesIn(state, project.slug);
  const rows = state.secrets.filter((s) => projectOf(state, s) === project.slug);
  const envOf = (s: FakeSecret) => whereOf(state, s).env;
  const pathOf = (s: FakeSecret) => whereOf(state, s).path;

  const environments = project.environments.map((e) => ({
    slug: e.slug,
    name: e.name,
    access: can(perms, 'secrets', 'describeSecret', { environment: e.slug }),
  }));
  const access = new Map(environments.map((e) => [e.slug, e.access]));

  const folders = state.folders
    .filter(
      (f) =>
        projectOf(state, f) === project.slug &&
        f.path !== '/' &&
        parentOf(f.path) === path &&
        can(perms, 'secret-folders', 'read', { secretPath: f.path }),
    )
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0))
    .map((f) => {
      const name = f.path.slice(f.path.lastIndexOf('/') + 1);
      const folderPath = childOf(path, name);
      const counts: Record<string, number | null> = {};
      for (const e of project.environments) {
        counts[e.slug] = access.get(e.slug)
          ? rows.filter(
              (s) => pathOf(s) === folderPath && envOf(s) === e.slug && describable(state, s),
            ).length
          : null;
      }
      return {
        id: folderId(project.slug, folderPath),
        name,
        description: f.description ?? '',
        counts,
      };
    });

  const keyNames = new Set(
    rows
      .filter((s) => pathOf(s) === path && access.get(envOf(s)) && describable(state, s))
      .map((s) => s.key),
  );
  const keys = [...keyNames].sort().map((key) => {
    const present: Record<string, boolean | null> = {};
    for (const e of project.environments) {
      present[e.slug] = can(perms, 'secrets', 'describeSecret', {
        environment: e.slug,
        secretPath: path,
        secretName: key,
      })
        ? rows.some((s) => pathOf(s) === path && s.key === key && envOf(s) === e.slug)
        : null;
    }
    return { key, present };
  });

  return { path, environments, folders, keys };
}

/**
 * `secrets:overview` as the server pages it: `search` narrows folders by name and
 * keys by key; `env` (repeatable, slugs the project lacks ignored) keeps a key
 * only where one of those environments holds it, and leaves folder rows alone;
 * the folders come first, by name, then the keys, one sequence cut into pages,
 * with `folderCount` and `keyCount` across every page.
 */
function overviewPage(state: FakeApi, project: FakeProject, q: URLSearchParams): Response {
  const whole = overviewRow(state, project, q.get('path') || '/');
  const envs = q.getAll('env').filter((slug) => project.environments.some((e) => e.slug === slug));
  const search = q.get('search');
  const folders = whole.folders.filter((f) => matchesSearch(search, f.name));
  const keys = whole.keys.filter(
    (k) =>
      matchesSearch(search, k.key) &&
      (envs.length === 0 ? Object.values(k.present) : envs.map((e) => k.present[e])).includes(true),
  );
  type Row = { folder: (typeof folders)[number] } | { key: (typeof keys)[number] };
  const rows: Row[] = [...folders.map((folder) => ({ folder })), ...keys.map((key) => ({ key }))];
  const page = pageRows(state, q, rows, (row) =>
    'folder' in row ? `0${row.folder.name}` : `1${row.key.key}`,
  );
  if (page instanceof Response) return page;
  return json(200, {
    path: whole.path,
    environments: whole.environments,
    folders: page.rows.flatMap((row) => ('folder' in row ? [row.folder] : [])),
    keys: page.rows.flatMap((row) => ('key' in row ? [row.key] : [])),
    folderCount: folders.length,
    keyCount: keys.length,
    totalCount: page.totalCount,
    nextCursor: page.nextCursor,
    prevCursor: page.prevCursor,
    offset: page.offset,
  });
}

const isExpired = (endsAt?: string) => endsAt !== undefined && Date.parse(endsAt) <= Date.now();

const roleAssignmentRow = (
  a: FakeRoleAssignment,
  membershipId: string,
  index: number,
): RoleAssignment => {
  const builtIn = ['admin', 'member', 'viewer', 'no-access'].includes(a.role);
  return {
    id: `ra-${membershipId}-${index}`,
    role: builtIn ? a.role : 'custom',
    customRoleId: builtIn ? null : `cr-${a.role}`,
    customRoleSlug: builtIn ? null : a.role,
    isTemporary: a.endsAt !== undefined,
    temporaryMode: a.endsAt === undefined ? '' : 'relative',
    temporaryRange: a.temporaryRange ?? '',
    temporaryAccessStartTime: a.endsAt === undefined ? null : now,
    temporaryAccessEndTime: a.endsAt ?? null,
    expired: isExpired(a.endsAt),
  };
};

const privilegeRow = (p: FakePrivilege, membershipId: string): Privilege => ({
  id: `pv-${membershipId}-${p.slug}`,
  slug: p.slug,
  permissions: p.permissions,
  isTemporary: p.endsAt !== undefined,
  temporaryMode: p.endsAt === undefined ? '' : 'relative',
  temporaryRange: p.temporaryRange ?? '',
  temporaryAccessStartTime: p.endsAt === undefined ? null : now,
  temporaryAccessEndTime: p.endsAt ?? null,
  expired: isExpired(p.endsAt),
  target: 'scope',
});

/**
 * `PATCH /projects/{project}` with `organizationId`: into one of the caller's
 * organizations where they may create projects, or out with null. A project
 * in one organization goes to another by way of none. Out is refused, with
 * the counts, while principals the organization owns are direct members
 * (`external` false); in, every direct member becomes an external one. The
 * project's memberships are the one `access.memberships` store.
 */
function moveProject(state: FakeApi, found: FakeProject, to: unknown): Response | null {
  const from = found.organization ?? null;
  if (to === null) {
    if (!from) return fail(400, 'nothing_to_change', 'nothing to change');
    const owned = state.access.memberships.filter((m) => !m.inheritedFrom && !m.external);
    if (owned.length > 0) {
      const count = (type: MemberKind) => owned.filter((m) => m.type === type).length;
      return fail(400, 'principal_out_of_scope', 'members the organization owns remain', {
        users: count('user'),
        identities: count('identity'),
        groups: count('group'),
      });
    }
    found.organization = null;
    state.access.memberships = state.access.memberships
      .filter((m) => !m.inheritedFrom)
      .map((m) => ({ ...m, external: false }));
    return null;
  }
  if (from) {
    if (from.id === to) return fail(400, 'nothing_to_change', 'nothing to change');
    return fail(400, 'principal_out_of_scope', 'move the project out of its organization first');
  }
  const standing = (state.session?.organizations ?? []).find((o) => o.id === to);
  if (!standing?.canCreateProjects) {
    return fail(403, 'permission_denied', 'you do not have permission to do this', {
      subject: 'project',
      action: 'create',
    });
  }
  found.organization = { id: standing.id, slug: standing.slug, name: standing.name };
  for (const m of state.access.memberships) m.external = true;
  return null;
}

/** A person as anyone but an instance admin sees them. */
const userRefRow = (p: FakePerson): UserRef => ({
  id: p.id,
  email: p.email,
  name: p.name,
  photoUrl: p.photoUrl ?? null,
  status: p.status ?? 'active',
});

/** The four slugs a custom role may not take. */
const reservedSlugs = ['admin', 'member', 'viewer', 'no-access'];

const roleRow = (r: FakeRole): Role => ({
  id: r.builtIn ? null : `cr-${r.slug}`,
  slug: r.slug,
  name: r.name,
  description: r.description ?? '',
  builtIn: r.builtIn ?? false,
  permissions: r.permissions,
  assignedCount: r.assignedTo?.length ?? 0,
  hidden: r.hidden ?? false,
  hiddenBy: r.hiddenBy ?? null,
  scope: 'project',
  organization: r.organization ?? null,
  createdAt: now,
  updatedAt: now,
});

function membershipRow(state: FakeApi, m: FakeMembership): Membership {
  const person = state.access.people.find((p) => p.id === m.subjectId);
  const identity = state.identities.find((i) => i.id === m.subjectId);
  const group = state.access.groups.find((g) => g.id === m.subjectId);
  return {
    id: m.id,
    subject: { type: m.type, id: m.subjectId },
    user: m.type === 'user' && person ? userRefRow(person) : null,
    identity: m.type === 'identity' && identity ? { id: identity.id, name: identity.name } : null,
    group: m.type === 'group' && group ? groupSubjectRow(group) : null,
    roles: m.roles.map((a, i) => roleAssignmentRow(a, m.id, i)),
    privilegeCount: (m.privileges ?? []).length,
    viaGroups: (m.viaGroups ?? []).map((g) => ({ ...g, organization: g.organization ?? null })),
    scope: m.inheritedFrom ? 'organization' : 'project',
    organization: m.inheritedFrom ?? null,
    inherited: m.inheritedFrom !== undefined,
    external: m.external ?? false,
    projectRoles: [],
    createdAt: now,
  };
}

/** Every rule this membership carries, with where it comes from. */
function resolvedRules(state: FakeApi, m: FakeMembership) {
  const out: {
    source: 'role' | 'privilege' | 'guardrail';
    slug: string;
    via: string;
    ruleIndex: number;
    rule: Rule;
  }[] = [];
  const fromRole = (slug: string, via: string) => {
    const role = state.access.roles.find((r) => r.slug === slug);
    for (const [ruleIndex, rule] of (role?.permissions ?? []).entries()) {
      out.push({ source: 'role', slug, via, ruleIndex, rule });
    }
  };
  const own = m.inheritedFrom ? `organization:${m.inheritedFrom.slug}` : 'direct';
  for (const a of m.roles) if (!isExpired(a.endsAt)) fromRole(a.role, own);
  for (const g of m.viaGroups ?? []) {
    const via = g.organization
      ? `organization:${g.organization.slug} group:${g.slug}`
      : `group:${g.slug}`;
    for (const slug of g.roles) fromRole(slug, via);
  }
  for (const p of m.privileges ?? []) {
    if (isExpired(p.endsAt)) continue;
    for (const [ruleIndex, rule] of p.permissions.entries()) {
      out.push({ source: 'privilege', slug: p.slug, via: own, ruleIndex, rule });
    }
  }
  for (const g of state.access.guardrails ?? []) {
    for (const [ruleIndex, rule] of g.permissions.entries()) {
      const via = `guardrail:${g.organization}/${g.slug}`;
      out.push({ source: 'guardrail', slug: g.slug, via, ruleIndex, rule });
    }
  }
  return out;
}

/** The same test the server makes: all conditions of a rule must hold. */
function ruleApplies(rule: Rule, on: string, action: string, where: Record<string, string>) {
  if (rule.subject !== on) return false;
  const actions = Array.isArray(rule.action) ? rule.action : [rule.action];
  if (!actions.includes(action)) return false;
  for (const [field, condition] of Object.entries(rule.conditions ?? {})) {
    const value = where[field];
    if (value === undefined) return false;
    if (typeof condition === 'string') {
      if (condition !== value) return false;
      continue;
    }
    if (condition.$eq !== undefined && condition.$eq !== value) return false;
    if (condition.$neq !== undefined && condition.$neq === value) return false;
    if (condition.$in !== undefined && !condition.$in.includes(value)) return false;
    if (condition.$glob !== undefined && !matchGlob(condition.$glob, value)) return false;
  }
  return true;
}

/** Memberships, privileges, roles and permissions:check, under one project. */
function handleAccess(
  state: FakeApi,
  method: string,
  rest: string,
  q: URLSearchParams,
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  body: any,
): Response | null {
  if (rest === '/permissions:check' && method === 'POST') {
    const member = state.access.memberships.find(
      (m) => m.type === body.subject?.type && m.subjectId === body.subject?.id,
    );
    if (!member) return fail(404, 'membership_not_found', 'no such membership');
    const where: Record<string, string> = {};
    for (const field of ['environment', 'secretPath', 'secretName'] as const) {
      if (typeof body[field] === 'string' && body[field] !== '') where[field] = body[field];
    }
    const matched = resolvedRules(state, member)
      .filter((r) => ruleApplies(r.rule, body.on, body.action, where))
      .map((r) => ({ ...r, effect: r.rule.inverted ? 'forbid' : 'allow' }));
    const forbidden = matched.some((r) => r.effect === 'forbid');
    const allowed = !forbidden && matched.some((r) => r.effect === 'allow');
    return json(200, {
      allowed,
      reason: forbidden ? 'forbidden' : allowed ? 'allowed' : 'no_rule',
      matched,
    });
  }

  if (rest === '/memberships' && method === 'GET') {
    // The access page asks one kind at a time; the role editor's "Assigned to"
    // tab asks for all of them, which is what no `type` at all means.
    const type = q.get('type');
    const role = q.get('role');
    const rows = state.access.memberships
      .filter((m) => !type || m.type === type)
      .map((m) => membershipRow(state, m))
      .filter((row) => {
        // A role held directly or through a group (`viaGroups`), as the
        // table's own filter counts it; an unknown slug simply matches none.
        const holds =
          !role ||
          row.roles.some((r) => (r.customRoleSlug ?? r.role) === role) ||
          row.viaGroups.some((g) => g.roles.includes(role));
        const email = row.user && state.access.people.find((p) => p.id === row.user!.id)?.email;
        return (
          holds &&
          matchesSearch(
            q.get('search'),
            row.user?.name,
            email,
            row.identity?.name,
            row.group?.name,
            row.group?.slug,
          )
        );
      });
    // One sequence: the project's own rows, then the ones its organization grants.
    const ordered = [...rows.filter((r) => !r.inherited), ...rows.filter((r) => r.inherited)];
    return paged(state, q, 'memberships', ordered, inOrder);
  }
  if (rest === '/memberships' && method === 'POST') {
    const subject = body.subject ?? {};
    if (state.access.memberships.some((m) => m.type === subject.type && m.subjectId === subject.id))
      return fail(409, 'membership_exists', 'that principal is already a member');
    const hidden = (body.roles ?? []).find((r: { role: string }) =>
      state.access.roles.some((x) => x.slug === r.role && x.hidden),
    );
    if (hidden) return fail(409, 'role_hidden', 'that role is hidden', { role: hidden.role });
    const created: FakeMembership = {
      id: `mb-${nextId++}`,
      type: subject.type,
      subjectId: subject.id,
      roles: (body.roles ?? []).map((r: { role: string; temporaryRange?: string }) => ({
        role: r.role,
        temporaryRange: r.temporaryRange,
        endsAt: r.temporaryRange ? fromNow(60) : undefined,
      })),
    };
    state.access.memberships.push(created);
    return json(201, membershipRow(state, created));
  }

  const membership = /^\/memberships\/([^/]+)(\/privileges(?:\/([^/]+))?)?$/.exec(rest);
  if (membership) {
    const found = state.access.memberships.find((m) => m.id === decodeURIComponent(membership[1]));
    if (!found) return fail(404, 'membership_not_found', 'no such membership');
    // The organization's row is changed in the organization, never here.
    if (found.inheritedFrom && method !== 'GET') {
      return fail(409, 'membership_inherited', 'this membership comes from the organization', {
        organizationId: found.inheritedFrom.id,
        organizationSlug: found.inheritedFrom.slug,
        organizationName: found.inheritedFrom.name,
      });
    }

    if (!membership[2]) {
      if (method === 'PATCH') {
        const wanted: { role: string; temporaryRange?: string }[] = body.roles ?? [];
        // A hidden role the membership already holds may stay; it may not be added.
        const added = wanted.find(
          (r) =>
            state.access.roles.some((x) => x.slug === r.role && x.hidden) &&
            !found.roles.some((a) => a.role === r.role),
        );
        if (added) return fail(409, 'role_hidden', 'that role is hidden', { role: added.role });
        found.roles = wanted.map((r) => {
          const held = found.roles.find((a) => a.role === r.role);
          return r.temporaryRange
            ? {
                role: r.role,
                temporaryRange: r.temporaryRange,
                endsAt: held?.endsAt ?? fromNow(60),
              }
            : { role: r.role };
        });
        return json(200, membershipRow(state, found));
      }
      if (method === 'DELETE') {
        const admins = state.access.memberships.filter(
          (m) =>
            m.type !== 'identity' &&
            m.roles.some((a) => a.role === 'admin' && a.endsAt === undefined),
        );
        if (admins.length === 1 && admins[0] === found)
          return fail(409, 'last_admin', 'a project must keep an administrator');
        state.access.memberships = state.access.memberships.filter((m) => m !== found);
        return json(204);
      }
    }

    const privileges = (found.privileges ??= []);
    if (membership[2] && !membership[3]) {
      if (method === 'GET') {
        return json(200, { privileges: privileges.map((p) => privilegeRow(p, found.id)) });
      }
      if (method === 'POST') {
        const created: FakePrivilege = {
          slug: body.slug,
          permissions: body.permissions ?? [],
          temporaryRange: body.temporaryRange,
          endsAt: body.temporaryRange ? fromNow(60) : undefined,
        };
        privileges.push(created);
        return json(201, privilegeRow(created, found.id));
      }
    }
    if (membership[3] && method === 'DELETE') {
      const slug = decodeURIComponent(membership[3]);
      found.privileges = privileges.filter((p) => p.slug !== slug);
      return json(204);
    }
  }
  return null;
}

/**
 * The validation a permission document gets here: the condition
 * operators it knows and nothing else, since an unknown one would silently widen a
 * rule. Unknown subjects and actions are kept.
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
function invalidRule(permissions: any): { index: number; reason: string } | null {
  if (!Array.isArray(permissions)) return { index: 0, reason: 'not_a_list' };
  const known = ['$eq', '$neq', '$in', '$glob'];
  for (const [index, rule] of permissions.entries()) {
    if (!rule || typeof rule !== 'object') return { index, reason: 'not_an_object' };
    if (typeof rule.subject !== 'string') return { index, reason: 'subject_missing' };
    for (const condition of Object.values(rule.conditions ?? {})) {
      if (typeof condition === 'string') continue;
      if (!condition || typeof condition !== 'object') return { index, reason: 'unknown_operator' };
      for (const operator of Object.keys(condition)) {
        if (!known.includes(operator)) return { index, reason: 'unknown_operator' };
      }
    }
  }
  return null;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function handle(state: FakeApi, method: string, path: string, q: URLSearchParams, body: any) {
  const p = path.replace(/^\/api\/v1/, '');
  /** What a sign-in answers with: the server's short user, without the
   * instance role and the rest of what only `/auth/me` says. */
  const session = (): IssuedSession => {
    const { id, email, firstName, lastName, displayName, photoUrl } = state.session!;
    return {
      expiresAt: '2026-10-12T10:00:00.000Z',
      user: {
        id,
        email,
        firstName,
        lastName,
        displayName,
        photoUrl,
        createdAt: now,
        updatedAt: now,
      },
    };
  };
  const needSession = () =>
    state.session
      ? null
      : fail(
          401,
          'unauthorized',
          'a bearer token or session cookie is required, or the one given is invalid, expired or revoked',
        );
  /**
   * Step-up: adding or removing a factor, making new recovery
   * codes and changing the password or the email are refused until the
   * session has re-proved itself. `mfa.stepUpRequired` is what puts a test
   * outside that window; signing in never counts, as on the server.
   */
  const needStepUp = () =>
    state.mfa.stepUpRequired && !state.mfa.steppedUp
      ? fail(403, 'step_up_required', 'confirm it is you first', {
          methods: ['password'],
          totpRequired: state.mfa.totp !== null,
        })
      : null;

  if (p === '/status') {
    return json(200, {
      name: 'hearthkey',
      version: 'test',
      commit: 'none',
      date: now,
      uptime: '1s',
      database: 'ok',
      ui: 'test',
      mail: 'log',
      setupRequired: state.setupRequired,
      setupTokenRequired: state.setupToken !== '',
      dataKeyVersion: 1,
      publicUrl: state.serverFacts.publicUrl,
      mailConfigured: state.account.mailConfigured,
      passkeysAvailable: state.serverFacts.passkeysAvailable,
      // A community server: no licence, so no licensed feature.
      licensed: false,
      features: { organizations: false },
    });
  }
  if (p === '/auth/me') {
    return state.session
      ? json(200, {
          type: 'user',
          ...state.session,
          locale: state.account.locale,
          name: state.session.displayName || `${state.session.firstName} ${state.session.lastName}`,
          authMethods: state.account.sessions.find((s) => s.current)?.authMethods ?? ['pwd'],
          tokenExpiresAt: now,
        })
      : fail(
          401,
          'unauthorized',
          'a bearer token or session cookie is required, or the one given is invalid, expired or revoked',
        );
  }
  if (p === '/setup' && method === 'POST') {
    if (state.setupToken && body.setupToken !== state.setupToken) {
      return fail(401, 'setup_token_invalid', 'the setup token is missing or incorrect');
    }
    if (!state.setupRequired)
      return fail(409, 'setup_complete', 'setup has already been completed');
    if (!String(body.firstName ?? '').trim()) {
      return fail(400, 'first_name_empty', 'first name must not be empty');
    }
    if (!String(body.lastName ?? '').trim()) {
      return fail(400, 'last_name_empty', 'last name must not be empty');
    }
    state.setupRequired = false;
    state.session = {
      ...user,
      email: body.email,
      firstName: body.firstName,
      lastName: body.lastName,
      displayName: '',
    };
    state.password = body.password;
    return json(201, session());
  }
  if (p === '/auth/login' && method === 'POST') {
    if (body.email !== user.email || body.password !== state.password) {
      return fail(401, 'invalid_credentials', 'the credentials are incorrect');
    }
    // One of three shapes. A second step or a required set-up sets no
    // cookie and no session: only the call that finishes it does.
    const pending = loginResult(state, user, state.password);
    if (pending) return json(200, pending);
    state.session = user;
    return json(200, session());
  }
  // The second step, and the set-up a server that requires two-step
  // verification asks for inside the sign-in. None of these is
  // behind a session: each carries the `mfaToken` the password step answered
  // with, and the one that succeeds is what makes the session.
  if (p.startsWith('/auth/mfa/') || p === '/auth/passkey' || p === '/auth/passkey/options') {
    const held = (purpose: FakeChallenge['purpose']) => {
      const challenge = state.mfa.challenge;
      return challenge?.purpose === purpose && challenge.token === String(body?.mfaToken ?? '')
        ? challenge
        : null;
    };
    const invalidToken = () =>
      fail(400, 'mfa_token_invalid', 'that sign-in can no longer be finished');
    /** A wrong code counts against the challenge; the fifth burns it, and
     * every answer after that is `mfa_token_invalid`. */
    const wrongCode = (code: 'mfa_code_invalid' | 'recovery_code_invalid') => {
      state.mfa.attemptsLeft = Math.max(0, state.mfa.attemptsLeft - 1);
      if (state.mfa.attemptsLeft === 0) state.mfa.challenge = null;
      return fail(400, code, 'that code is not right', { attemptsLeft: state.mfa.attemptsLeft });
    };
    /** The session the first step withheld. The challenge is spent by it. */
    const signIn = (challenge: FakeChallenge) => {
      state.mfa.challenge = null;
      state.session = challenge.session;
      state.password = challenge.password;
      return session();
    };
    const passkeyOptions = (email: string) => ({
      challenge: 'Y2hhbGxlbmdl',
      rpId: 'hearthkey.example',
      userVerification: 'required',
      allowCredentials: [],
      user: { id: 'dTE', name: email, displayName: email },
    });
    const unavailable = () => fail(409, 'passkeys_unavailable', 'passkeys are off on this server');

    if (p === '/auth/mfa/totp' && method === 'POST') {
      const challenge = held('mfa_login');
      if (!challenge) return invalidToken();
      if (state.mfa.totp === null) {
        return fail(409, 'mfa_method_unavailable', 'there is no authenticator to use');
      }
      if (String(body?.code ?? '') !== state.mfa.code) return wrongCode('mfa_code_invalid');
      return json(200, signIn(challenge));
    }
    if (p === '/auth/mfa/recovery' && method === 'POST') {
      const challenge = held('mfa_login');
      if (!challenge) return invalidToken();
      if (state.mfa.recoveryCodesRemaining === 0) {
        return fail(409, 'mfa_method_unavailable', 'there are no recovery codes left');
      }
      if (String(body?.code ?? '') !== state.mfa.recoveryCode) {
        return wrongCode('recovery_code_invalid');
      }
      state.mfa.recoveryCodesRemaining -= 1;
      return json(200, {
        ...signIn(challenge),
        recoveryCodesRemaining: state.mfa.recoveryCodesRemaining,
      });
    }
    if (p === '/auth/mfa/passkey/options' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      const challenge = held('mfa_login');
      if (!challenge) return invalidToken();
      return json(200, { publicKey: passkeyOptions(challenge.session.email) });
    }
    if (p === '/auth/mfa/passkey' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      const challenge = held('mfa_login');
      if (!challenge) return invalidToken();
      if (!body?.credential) return fail(400, 'passkey_assertion_failed', 'that passkey failed');
      return json(200, signIn(challenge));
    }
    // Passkey first: no email, no password, no second step. Its `challengeId`
    // is the counterpart of an `mfaToken` and fails the same way.
    if (p === '/auth/passkey/options' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      state.mfa.passkeyChallengeId = `pkc-${nextId++}`;
      return json(200, {
        challengeId: state.mfa.passkeyChallengeId,
        publicKey: passkeyOptions(user.email),
      });
    }
    if (p === '/auth/passkey' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      if (!state.mfa.passkeyChallengeId || body?.challengeId !== state.mfa.passkeyChallengeId) {
        return invalidToken();
      }
      if (!body?.credential) return fail(400, 'passkey_assertion_failed', 'that passkey failed');
      state.mfa.passkeyChallengeId = null;
      state.session = user;
      return json(200, session());
    }

    // Enrolment inside the sign-in: the same two flows the account page has,
    // against a challenge instead of a session, ending in the session and the
    // ten recovery codes at once.
    if (p === '/auth/mfa/enroll/totp' && method === 'POST') {
      const challenge = held('mfa_enroll');
      if (!challenge) return invalidToken();
      state.mfa.pendingSecret = 'JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E';
      return json(200, {
        secret: state.mfa.pendingSecret,
        otpauthUri: `otpauth://totp/Hearthkey:${encodeURIComponent(challenge.session.email)}?secret=${state.mfa.pendingSecret}&issuer=Hearthkey`,
      });
    }
    if (p === '/auth/mfa/enroll/totp:confirm' && method === 'POST') {
      const challenge = held('mfa_enroll');
      if (!challenge) return invalidToken();
      if (!state.mfa.pendingSecret) {
        return fail(409, 'totp_not_pending', 'no set-up is in progress');
      }
      if (String(body?.code ?? '') !== state.mfa.code) return wrongCode('mfa_code_invalid');
      state.mfa.pendingSecret = null;
      state.mfa.totp = { confirmedAt: now, lastUsedAt: null };
      state.mfa.recoveryCodesRemaining = 10;
      const signedIn = signIn(challenge);
      syncMfaSummary(state);
      return json(200, { ...signedIn, recoveryCodes: fakeRecoveryCodes() });
    }
    if (p === '/auth/mfa/enroll/passkey/options' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      const challenge = held('mfa_enroll');
      if (!challenge) return invalidToken();
      return json(200, { publicKey: passkeyOptions(challenge.session.email) });
    }
    if (p === '/auth/mfa/enroll/passkey' && method === 'POST') {
      if (!state.mfa.passkeysAvailable) return unavailable();
      const challenge = held('mfa_enroll');
      if (!challenge) return invalidToken();
      if (!body?.credential) {
        return fail(400, 'passkey_registration_failed', 'that passkey could not be added');
      }
      state.mfa.passkeys.push({
        id: `pk-${nextId++}`,
        name: String(body.name ?? ''),
        synced: false,
      });
      state.mfa.recoveryCodesRemaining = 10;
      const signedIn = signIn(challenge);
      syncMfaSummary(state);
      return json(200, { ...signedIn, recoveryCodes: fakeRecoveryCodes() });
    }
  }
  if (p === '/auth/password' && method === 'PUT') {
    if (!state.session) return fail(401, 'unauthorized', 'a session cookie is required');
    const stalled = needStepUp();
    if (stalled) return stalled;
    if (body.currentPassword !== state.password) {
      return fail(401, 'current_password_incorrect', 'current password is incorrect');
    }
    state.password = body.newPassword;
    return json(204);
  }

  // Signed-out links: reachable with no session, and never distinguish why a
  // token fails, so every reason answers the one code for its kind.
  const invitation = /^\/invitations\/([^/]+?)(:accept)?$/.exec(p);
  if (invitation) {
    const token = decodeURIComponent(invitation[1]);
    const invite = state.invitations.find((i) => i.token === token);
    if (method === 'GET' && !invitation[2]) {
      if (!invite || invite.status !== 'pending') {
        return fail(400, 'invitation_invalid', 'this link no longer works');
      }
      return json(200, {
        email: invite.email,
        invitedByName: invite.invitedByName,
        expiresAt: '2026-09-15T10:00:00.000Z',
      });
    }
    if (method === 'POST' && invitation[2] === ':accept') {
      if (!invite || invite.status !== 'pending') {
        return fail(400, 'invitation_invalid', 'this link no longer works');
      }
      if (!String(body.firstName ?? '').trim()) {
        return fail(400, 'first_name_empty', 'first name must not be empty');
      }
      if (!String(body.lastName ?? '').trim()) {
        return fail(400, 'last_name_empty', 'last name must not be empty');
      }
      invite.status = 'used';
      const joined: FakeSession = {
        ...user,
        id: `u-${nextId++}`,
        email: invite.email,
        firstName: body.firstName,
        lastName: body.lastName,
        displayName: '',
        instanceRole: 'member',
        canCreateProjects: false,
      };
      // Accepting answers a login result like any other, so a server
      // that requires a second factor asks for it here too.
      const pending = loginResult(state, joined, body.password, invite.mfaEnrollmentRequired);
      if (pending) return json(200, pending);
      state.session = joined;
      state.password = body.password;
      return json(200, session());
    }
  }
  if (p === '/auth/password/forgot' && method === 'POST') {
    return json(202, {});
  }
  if (p === '/auth/password/reset' && method === 'POST') {
    const reset = state.passwordResets.find((r) => r.token === body.token);
    if (!reset || reset.status !== 'pending') {
      return fail(400, 'reset_token_invalid', 'this link no longer works');
    }
    reset.status = 'used';
    state.password = body.newPassword;
    return json(204);
  }
  // Reachable signed in or not: the link goes to whichever browser has
  // the new address's inbox open, which may not be the one with the session.
  if (p === '/account/email:confirm' && method === 'POST') {
    if (!state.account.pendingEmail || body.token !== state.account.pendingEmailToken) {
      return fail(400, 'email_change_invalid', 'this link no longer works');
    }
    if (state.session) state.session.email = state.account.pendingEmail.email;
    state.account.pendingEmail = null;
    return json(204);
  }

  const denied = needSession();
  if (denied) return denied;

  // The caller's own record and everything on /account. Every route
  // here answers about `state.session`, which the check above guarantees.
  if (p.startsWith('/account')) {
    const me = state.session;
    if (!me) return fail(401, 'unauthorized', 'a session cookie is required');
    const accountUser = () => ({
      id: me.id,
      email: me.email,
      firstName: me.firstName,
      lastName: me.lastName,
      displayName: me.displayName,
      name: me.displayName || `${me.firstName} ${me.lastName}`,
      photoUrl: me.photoUrl,
      instanceRole: me.instanceRole,
      canCreateProjects: me.canCreateProjects,
      canCreateIdentities: me.instanceCanCreateIdentities ?? me.canCreateIdentities ?? true,
      mfa: state.account.mfa,
    });
    // GET and PATCH answer the same shape.
    const accountBody = () => ({
      user: accountUser(),
      locale: state.account.locale,
      pendingEmail: state.account.pendingEmail,
      passwordChangedAt: state.account.passwordChangedAt,
      groups: state.account.groups,
      projects: state.account.projects.map((ap) => ({
        ...ap,
        color: ap.color ?? 'teal',
        organization: ap.organization ?? null,
      })),
      organization: me.organization ?? null,
      organizations: me.organizations ?? [],
    });
    if (p === '/account' && method === 'GET') {
      return json(200, accountBody());
    }
    if (p === '/account' && method === 'PATCH') {
      if (body.firstName !== undefined) me.firstName = body.firstName;
      if (body.lastName !== undefined) me.lastName = body.lastName;
      if (body.displayName !== undefined) me.displayName = body.displayName;
      if (body.locale !== undefined) state.account.locale = body.locale || null;
      return json(200, accountBody());
    }
    if (p === '/account/photo' && method === 'PUT') {
      // The one route that takes bytes rather than JSON. Only the
      // server can tell that they are not an image it decodes, so a test that
      // wants that answer sets `account.photoUploadError`.
      const refused = state.account.photoUploadError;
      if (refused) {
        return fail(refused === 'photo_too_large' ? 413 : 400, refused, 'the photo was refused');
      }
      me.photoUrl = `/api/v1/users/${me.id}/photo?v=test${nextId++}`;
      return json(200, { photoUrl: me.photoUrl });
    }
    if (p === '/account/photo' && method === 'DELETE') {
      me.photoUrl = null;
      return json(204);
    }
    if (p === '/account/email' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (!state.account.mailConfigured) {
        return fail(409, 'mail_not_configured', 'this server cannot send mail');
      }
      if (body.currentPassword !== state.password) {
        return fail(401, 'current_password_incorrect', 'current password is incorrect');
      }
      state.account.pendingEmailToken = `hke_${nextId++}`;
      state.account.pendingEmail = { email: body.newEmail, expiresAt: '2026-09-13T10:00:00.000Z' };
      return json(202, { pendingEmail: state.account.pendingEmail });
    }
    if (p === '/account/email' && method === 'DELETE') {
      state.account.pendingEmail = null;
      return json(204);
    }
    if (p === '/account/sessions' && method === 'GET') {
      const sessions: AccountSession[] = state.account.sessions.map((s) => ({
        current: false,
        ...s,
      }));
      return json(200, { sessions });
    }
    if (p === '/account/sessions:revoke-others' && method === 'POST') {
      const before = state.account.sessions.length;
      state.account.sessions = state.account.sessions.filter((s) => s.current);
      return json(200, { revoked: before - state.account.sessions.length });
    }
    const sessionRow = /^\/account\/sessions\/([^/]+)$/.exec(p);
    if (sessionRow && method === 'DELETE') {
      const before = state.account.sessions.length;
      const id = decodeURIComponent(sessionRow[1]);
      state.account.sessions = state.account.sessions.filter((s) => s.id !== id);
      if (state.account.sessions.length === before) {
        return fail(404, 'session_not_found', 'no such session');
      }
      return json(204);
    }

    // Two-step verification: the Security card and everything that changes a
    // factor. The ten recovery codes are handed out when the
    // first factor lands and never again, so a test can prove they came from
    // the one response the dialog holds.
    const hasFactor = () => state.mfa.totp !== null || state.mfa.passkeys.length > 0;
    const firstFactorCodes = () => {
      if (hasFactor()) return null;
      state.mfa.recoveryCodesRemaining = 10;
      return fakeRecoveryCodes();
    };

    if (p === '/account/mfa' && method === 'GET') {
      return json(200, {
        enabled: hasFactor(),
        requiredByPolicy: state.mfa.requiredByPolicy,
        passkeysAvailable: state.mfa.passkeysAvailable,
        totp: state.mfa.totp,
        passkeys: state.mfa.passkeys.map(passkeyRow),
        recoveryCodesRemaining: state.mfa.recoveryCodesRemaining,
      });
    }
    if (p === '/account/mfa/totp' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (state.mfa.totp) {
        return fail(409, 'totp_already_enabled', 'an authenticator is already set up');
      }
      // Starting twice replaces the pending secret rather than adding a second.
      state.mfa.pendingSecret = 'JBSWY3DPEHPK3PXP6QTM2ZLA7RNCVX4E';
      return json(200, {
        secret: state.mfa.pendingSecret,
        otpauthUri: `otpauth://totp/Hearthkey:${encodeURIComponent(me.email)}?secret=${state.mfa.pendingSecret}&issuer=Hearthkey`,
      });
    }
    if (p === '/account/mfa/totp:confirm' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (!state.mfa.pendingSecret) {
        return fail(409, 'totp_not_pending', 'no set-up is in progress');
      }
      if (String(body?.code ?? '') !== state.mfa.code) {
        state.mfa.attemptsLeft = Math.max(0, state.mfa.attemptsLeft - 1);
        return fail(400, 'mfa_code_invalid', 'that code is not right', {
          attemptsLeft: state.mfa.attemptsLeft,
        });
      }
      const recoveryCodes = firstFactorCodes();
      state.mfa.pendingSecret = null;
      state.mfa.totp = { confirmedAt: now, lastUsedAt: null };
      syncMfaSummary(state);
      return json(200, { recoveryCodes });
    }
    if (p === '/account/mfa/totp' && method === 'DELETE') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (state.mfa.requiredByPolicy && state.mfa.passkeys.length === 0) {
        return fail(409, 'mfa_required_by_policy', 'this server requires two-step verification');
      }
      // 204 whether or not there was one, and it takes the recovery codes
      // with it when it removes the last factor.
      state.mfa.totp = null;
      state.mfa.pendingSecret = null;
      if (state.mfa.passkeys.length === 0) state.mfa.recoveryCodesRemaining = 0;
      syncMfaSummary(state);
      return json(204);
    }
    if (p === '/account/mfa/recovery-codes:regenerate' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (!hasFactor()) {
        return fail(409, 'mfa_method_unavailable', 'there is no factor to recover');
      }
      state.mfa.recoveryCodesRemaining = 10;
      return json(200, { recoveryCodes: fakeRecoveryCodes() });
    }
    if (p === '/account/passkeys' && method === 'GET') {
      return json(200, { passkeys: state.mfa.passkeys.map(passkeyRow) });
    }
    if (p === '/account/passkeys/options' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (!state.mfa.passkeysAvailable) {
        return fail(409, 'passkeys_unavailable', 'passkeys are off on this server');
      }
      return json(200, {
        publicKey: {
          challenge: 'Y2hhbGxlbmdl',
          rp: { id: 'hearthkey.example', name: 'Hearthkey' },
          user: { id: 'dTE', name: me.email, displayName: me.firstName },
          pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
          excludeCredentials: state.mfa.passkeys.map((k) => ({ type: 'public-key', id: k.id })),
        },
      });
    }
    if (p === '/account/passkeys' && method === 'POST') {
      const stalled = needStepUp();
      if (stalled) return stalled;
      if (!body?.credential) {
        return fail(400, 'passkey_registration_failed', 'that passkey could not be added');
      }
      const recoveryCodes = firstFactorCodes();
      const created: FakePasskey = {
        id: `pk-${nextId++}`,
        name: String(body.name ?? ''),
        synced: false,
      };
      state.mfa.passkeys.push(created);
      syncMfaSummary(state);
      return json(201, { passkey: passkeyRow(created), recoveryCodes });
    }
    const passkey = /^\/account\/passkeys\/([^/]+)$/.exec(p);
    if (passkey) {
      const stalled = needStepUp();
      if (stalled) return stalled;
      const id = decodeURIComponent(passkey[1]);
      const found = state.mfa.passkeys.find((k) => k.id === id);
      if (!found) return fail(404, 'passkey_not_found', 'no such passkey');
      if (method === 'PATCH') {
        if (!String(body?.name ?? '').trim()) return fail(400, 'name_empty', 'a name is required');
        found.name = String(body.name);
        return json(200, passkeyRow(found));
      }
      if (method === 'DELETE') {
        if (
          state.mfa.requiredByPolicy &&
          state.mfa.totp === null &&
          state.mfa.passkeys.length === 1
        )
          return fail(409, 'mfa_required_by_policy', 'this server requires two-step verification');
        state.mfa.passkeys = state.mfa.passkeys.filter((k) => k !== found);
        if (!hasFactor()) state.mfa.recoveryCodesRemaining = 0;
        syncMfaSummary(state);
        return json(204);
      }
    }
  }

  // Step-up itself: the password, plus a code where an authenticator is
  // enrolled. Signing in does not set it; only this route does.
  if (p === '/auth/step-up' && method === 'POST') {
    if (String(body?.password ?? '') !== state.password) {
      return fail(401, 'current_password_incorrect', 'current password is incorrect');
    }
    if (state.mfa.totp !== null) {
      const code = String(body?.code ?? '');
      // No code where one is enrolled has no challenge to count against, so
      // it answers with no params at all.
      if (code === '') return fail(400, 'mfa_code_invalid', 'a code is required');
      if (code !== state.mfa.code) {
        state.mfa.attemptsLeft = Math.max(0, state.mfa.attemptsLeft - 1);
        return fail(400, 'mfa_code_invalid', 'that code is not right', {
          attemptsLeft: state.mfa.attemptsLeft,
        });
      }
    }
    state.mfa.steppedUp = true;
    return json(200, { steppedUpUntil: '2026-09-12T10:10:00.000Z' });
  }

  // Behind the session check, as on the server: a logout with no session is a 401.
  if (p === '/auth/logout' && method === 'POST') {
    state.session = null;
    return json(204);
  }

  const cli = /^\/auth\/cli\/([^/]+)(\/approve|\/deny)?$/.exec(p);
  if (cli) {
    const request = state.cliLogins.find((r) => r.id === decodeURIComponent(cli[1]));
    if (!request) return fail(404, 'login_request_not_found', 'no such login request');
    if (method === 'GET') {
      return json(200, {
        id: request.id,
        label: request.label,
        status: request.status,
        startedFrom: request.startedFrom,
        viewedFrom: '192.0.2.20',
        createdAt: now,
        expiresAt: '2026-09-12T10:10:00.000Z',
      });
    }
    if (request.status !== 'pending') {
      return fail(409, 'already_decided', 'this login request has already been decided');
    }
    if (method === 'POST' && cli[2] === '/approve') {
      const typed = String(body?.userCode ?? '')
        .toUpperCase()
        .replace(/[\s-]/g, '');
      if (typed !== request.userCode.replace('-', '')) {
        return fail(400, 'user_code_mismatch', 'the code does not match this login request');
      }
      request.status = 'approved';
      return json(204);
    }
    if (method === 'POST' && cli[2] === '/deny') {
      request.status = 'denied';
      return json(204);
    }
  }

  // Projects, their environments and the caller's own permissions in them.
  if (p === '/projects' && method === 'GET') {
    // ?all=true (instance admin, admin.projects): every project, deleted ones
    // included. A plain listing never shows one that has been deleted.
    const all = q.get('all') === 'true';
    const rows = (all ? state.projects : state.projects.filter((x) => !x.deletedAt)).filter((x) =>
      matchesSearch(q.get('search'), x.name, x.slug),
    );
    return paged(state, q, 'projects', rows.map(all ? adminProjectRow : projectRow), inOrder);
  }
  if (p === '/projects' && method === 'POST') {
    if (!state.session?.canCreateProjects) {
      return fail(403, 'permission_denied', 'you are not allowed to do that', {
        subject: 'project',
        action: 'create',
      });
    }
    const name = String(body.name ?? '').trim();
    if (!name) return fail(400, 'name_empty', 'a name is required');
    const slug = String(body.slug ?? fakeSlugify(name));
    if (!slugGrammar.test(slug)) return fail(400, 'slug_invalid', 'that is not a valid slug');
    if (state.projects.some((p2) => p2.slug === slug)) {
      return fail(409, 'project_slug_taken', 'a project with that slug already exists');
    }
    let environments: FakeEnvironment[];
    if (body.environmentsFrom) {
      const from = state.projects.find(
        (p2) => p2.id === body.environmentsFrom || p2.slug === body.environmentsFrom,
      );
      if (!from) return fail(404, 'project_not_found', 'no such project');
      environments = from.environments.map((e) => ({
        id: `e-${nextId++}`,
        name: e.name,
        slug: e.slug,
      }));
    } else if (Array.isArray(body.environments)) {
      if (body.environments.length > maxEnvironments) {
        return fail(400, 'too_many_environments', 'too many environments', {
          max: maxEnvironments,
        });
      }
      const seen = new Set<string>();
      for (const e of body.environments as { name: string; slug: string }[]) {
        if (seen.has(e.slug)) {
          return fail(409, 'environment_slug_taken', 'duplicate environment slug');
        }
        seen.add(e.slug);
      }
      environments = body.environments.map((e: { name: string; slug: string }) => ({
        id: `e-${nextId++}`,
        name: e.name,
        slug: e.slug,
      }));
    } else {
      environments = [
        { id: `e-${nextId++}`, name: 'Development', slug: 'dev' },
        { id: `e-${nextId++}`, name: 'Staging', slug: 'staging' },
        { id: `e-${nextId++}`, name: 'Production', slug: 'prod' },
      ];
    }
    const created: FakeProject = {
      id: `p-${nextId++}`,
      name,
      slug,
      description: String(body.description ?? ''),
      // The server picks one of the ten at random; the fake picks the first.
      color: body.color ?? 'red',
      roles: ['admin'],
      environments,
    };
    state.projects.push(created);
    return json(201, projectRow(created));
  }

  // Instance-admin project actions. Checked ahead of the generic
  // /projects/{ref} match below. Leaving is the project's own route, handled
  // with the rest of a project's writes.
  const projectAction = /^\/projects\/([^/:]+):(join|restore)$/.exec(p);
  if (projectAction) {
    const ref = decodeURIComponent(projectAction[1]!);
    const found = state.projects.find((x) => x.id === ref || x.slug === ref);
    if (!found) return fail(404, 'project_not_found', 'no such project');
    if (method !== 'POST') return fail(405, 'method_not_allowed', 'method not allowed');
    if (projectAction[2] === 'join') {
      const name = `${state.session!.firstName} ${state.session!.lastName}`.trim();
      found.admins = [...new Set([...(found.admins ?? []), name])];
      found.roles = ['admin'];
      found.isMember = true;
      return json(204);
    }
    // :restore
    if (!found.deletedAt) return fail(400, 'nothing_to_change', 'this project is not deleted');
    if (body?.slug) {
      if (state.projects.some((x) => x !== found && x.slug === body.slug)) {
        return fail(409, 'project_slug_taken', 'that slug is already in use');
      }
      found.slug = body.slug;
    }
    found.deletedAt = null;
    return json(200, projectRow(found));
  }

  const project = /^\/projects\/([^/:]+)((?::[a-z-]+)?(?:\/.*)?)$/.exec(p);
  if (project) {
    const ref = decodeURIComponent(project[1]);
    const found = state.projects.find((x) => x.id === ref || x.slug === ref);
    // Not a member is indistinguishable from not existing, as on the server.
    if (!found) return fail(404, 'project_not_found', 'no such project');
    const rest = project[2] ?? '';
    if (rest === '' && method === 'GET') return json(200, projectRow(found));
    if (rest === '' && method === 'PATCH') {
      if (
        body.name === undefined &&
        body.slug === undefined &&
        body.description === undefined &&
        body.color === undefined &&
        body.organizationId === undefined &&
        body.secretOverwrite === undefined &&
        body.defaultEnvironments === undefined
      ) {
        return fail(400, 'nothing_to_change', 'nothing to change');
      }
      if (body.name !== undefined) {
        const name = String(body.name).trim();
        if (!name) return fail(400, 'name_empty', 'a name is required');
        found.name = name;
      }
      if (body.slug !== undefined) {
        const slug = String(body.slug);
        if (!slugGrammar.test(slug)) return fail(400, 'slug_invalid', 'that is not a valid slug');
        if (state.projects.some((p2) => p2 !== found && p2.slug === slug)) {
          return fail(409, 'project_slug_taken', 'a project with that slug already exists');
        }
        found.slug = slug;
      }
      if (body.description !== undefined) found.description = String(body.description);
      if (body.color !== undefined) {
        if (!projectColors.includes(body.color)) {
          return fail(400, 'setting_invalid', 'not a valid value', { setting: 'color' });
        }
        found.color = body.color;
      }
      if (body.organizationId !== undefined) {
        const refused = moveProject(state, found, body.organizationId);
        if (refused) return refused;
      }
      if (body.secretOverwrite !== undefined) {
        if (!['error', 'warn', 'overwrite'].includes(body.secretOverwrite)) {
          return fail(400, 'setting_invalid', 'not a valid value', { setting: 'secretOverwrite' });
        }
        found.secretOverwrite = body.secretOverwrite;
      }
      if (body.defaultEnvironments !== undefined) {
        const slugs = body.defaultEnvironments as string[];
        if (slugs.some((s) => !found.environments.some((e) => e.slug === s))) {
          return fail(400, 'setting_invalid', 'not a valid value', {
            setting: 'defaultEnvironments',
          });
        }
        found.defaultEnvironments = slugs;
      }
      return json(200, projectRow(found));
    }
    if (rest === '' && method === 'DELETE') {
      const confirm = q.get('confirm');
      if (confirm !== found.slug) {
        return fail(400, 'confirmation_mismatch', 'that does not match');
      }
      state.projects = state.projects.filter((p2) => p2 !== found);
      return json(204);
    }
    if (rest === ':leave' && method === 'POST') {
      if (found.lastAdmin) return fail(409, 'last_admin', 'this project needs at least one admin');
      return json(204);
    }
    if (rest === '/permissions' && method === 'GET') {
      return json(200, { permissions: found.permissions ?? state.permissions, roles: found.roles });
    }
    if (rest === '/environments' && method === 'GET') {
      return json(200, { environments: found.environments.map(environmentRow) });
    }
    if (rest === '/environments' && method === 'POST') {
      if (found.environments.length >= maxEnvironments) {
        return fail(400, 'too_many_environments', 'too many environments', {
          max: maxEnvironments,
        });
      }
      const name = String(body.name ?? '').trim();
      if (!name) return fail(400, 'name_empty', 'a name is required');
      const slug = String(body.slug ?? '');
      if (!slugGrammar.test(slug)) return fail(400, 'slug_invalid', 'that is not a valid slug');
      if (found.environments.some((e) => e.slug === slug)) {
        return fail(409, 'environment_slug_taken', 'this project already has that slug');
      }
      const created: FakeEnvironment = { id: `e-${nextId++}`, name, slug };
      const position =
        typeof body.position === 'number' ? body.position : found.environments.length;
      found.environments.splice(
        Math.max(0, Math.min(position, found.environments.length)),
        0,
        created,
      );
      return json(201, environmentRow(created, found.environments.indexOf(created)));
    }
    const env = /^\/environments\/([^/]+)$/.exec(rest);
    if (env) {
      const envSlug = decodeURIComponent(env[1]);
      const existing = found.environments.find((e) => e.slug === envSlug);
      if (!existing) return fail(404, 'environment_not_found', 'no such environment');
      if (method === 'PATCH') {
        if (body.slug !== undefined && body.slug !== existing.slug) {
          const nextSlug = String(body.slug);
          if (!slugGrammar.test(nextSlug)) {
            return fail(400, 'slug_invalid', 'that is not a valid slug');
          }
          if (found.environments.some((e) => e !== existing && e.slug === nextSlug)) {
            return fail(409, 'environment_slug_taken', 'this project already has that slug');
          }
          const refs = existing.refs;
          const organizationRefs = refs
            ? (refs.organizationRoles ?? 0) +
              (refs.organizationPrivileges ?? 0) +
              (refs.guardrails ?? 0)
            : 0;
          if (refs && (!body.rewriteRules || organizationRefs > 0)) {
            return fail(409, 'environment_slug_in_use', 'roles and privileges name that slug', {
              roles: refs.roles,
              privileges: refs.privileges,
              organizationRoles: refs.organizationRoles ?? 0,
              organizationPrivileges: refs.organizationPrivileges ?? 0,
              guardrails: refs.guardrails ?? 0,
            });
          }
          existing.slug = nextSlug;
          existing.refs = undefined;
        }
        if (body.name !== undefined) existing.name = String(body.name);
        if (typeof body.position === 'number') {
          const from = found.environments.indexOf(existing);
          found.environments.splice(from, 1);
          const to = Math.max(0, Math.min(body.position, found.environments.length));
          found.environments.splice(to, 0, existing);
        }
        return json(200, environmentRow(existing, found.environments.indexOf(existing)));
      }
      if (method === 'DELETE') {
        const confirm = q.get('confirm');
        if (confirm !== existing.slug) {
          return fail(400, 'confirmation_mismatch', 'that does not match');
        }
        found.environments = found.environments.filter((e) => e !== existing);
        return json(204);
      }
    }

    // Folders: /folders[/{id}], one tree per project that every environment
    // shares. The root is implied here rather than listed; a path no row
    // names simply holds nothing. A folder holds each environment's own
    // secrets, so a rename, a move or a delete carries every environment's.
    const inFolders = /^\/folders(?:\/([^/]+))?$/.exec(rest);
    if (inFolders) {
      const perms = rulesIn(state, found.slug);
      const row = (f: FakeFolder) => folderRow(state, f, found.id);
      const mine = () => state.folders.filter((f) => projectOf(state, f) === found.slug);
      const at = (path: string) => mine().find((f) => f.path === path);
      const secretsUnder = (path: string) =>
        state.secrets.filter((s) => {
          const w = whereOf(state, s);
          return w.project === found.slug && under(path, w.path);
        });

      if (!inFolders[1] && method === 'GET') {
        const parent = q.get('path') ?? '/';
        const search = (q.get('search') ?? '').toLowerCase();
        // `recursive` is the whole subtree rather than one folder's children,
        // which is how the role editor checks a path glob against them all.
        const recursive = q.get('recursive') === 'true';
        const rows = mine()
          .filter((f) => {
            if (f.path === '/') return false;
            return recursive
              ? parent === '/' || under(parent, f.path)
              : parentOf(f.path) === parent;
          })
          .filter((f) => can(perms, 'secret-folders', 'read', { secretPath: f.path }))
          .filter((f) => row(f).name.toLowerCase().includes(search));
        return paged(state, q, 'folders', rows.map(row), (f) => f.path);
      }
      if (!inFolders[1] && method === 'POST') {
        const name = String(body?.name ?? '');
        if (name === '') return fail(400, 'name_empty', 'a name is required');
        if (name.includes('/') || name.includes('*')) {
          return fail(400, 'name_invalid', 'a name is one segment');
        }
        const path = childOf(String(body?.path ?? '/'), name);
        if (at(path)) return fail(409, 'folder_exists', 'that folder already exists', { path });
        const created: FakeFolder = {
          project: found.slug,
          path,
          description: body?.description ?? '',
          updatedAt: now,
        };
        state.folders.push(created);
        return json(201, row(created));
      }
      if (inFolders[1]) {
        const id = decodeURIComponent(inFolders[1]);
        const folder = mine().find((f) => row(f).id === id);
        if (!folder) return fail(404, 'folder_not_found', 'no such folder');
        const from = folder.path;
        if (method === 'PATCH') {
          const name = body?.name === undefined ? row(folder).name : String(body.name);
          if (name === '') return fail(400, 'name_empty', 'a name is required');
          if (name.includes('/') || name.includes('*')) {
            return fail(400, 'name_invalid', 'a name is one segment');
          }
          const parent = body?.parentPath === undefined ? parentOf(from) : String(body.parentPath);
          if (under(from, parent)) {
            return fail(409, 'folder_move_into_self', 'a folder cannot move into itself');
          }
          const to = childOf(parent, name);
          if (to !== from && at(to)) {
            return fail(409, 'folder_exists', 'that folder already exists', { path: to });
          }
          // A move rewrites the subtree's paths, and every environment's
          // secrets in it move with it.
          const rewrite = (path: string) => to + path.slice(from.length);
          for (const s of secretsUnder(from)) {
            const w = whereOf(state, s);
            s.project = w.project;
            s.env = w.env;
            s.path = rewrite(w.path);
          }
          for (const f of mine()) {
            if (under(from, f.path)) f.path = rewrite(f.path);
          }
          if (body?.description !== undefined) folder.description = String(body.description);
          return json(200, row(folder));
        }
        if (method === 'DELETE') {
          // Not empty is judged across every environment, not only the ones
          // the caller happens to be looking at.
          const holds =
            state.secrets.some((s) => {
              const w = whereOf(state, s);
              return w.project === found.slug && w.path === from;
            }) || row(folder).folderCount > 0;
          if (holds && q.get('recursive') !== 'true') {
            return fail(409, 'folder_not_empty', 'that folder is not empty');
          }
          const doomed = new Set(secretsUnder(from));
          state.secrets = state.secrets.filter((s) => !doomed.has(s));
          state.folders = state.folders.filter(
            (f) => !(projectOf(state, f) === found.slug && under(from, f.path)),
          );
          return json(204);
        }
      }
    }

    // `secrets:overview`, the secrets page's table: keys and folders directly in one path, compared
    // across every environment, filtered by the same permission document a
    // real describeSecret check would use. Never a value.
    if (rest === '/secrets:overview' && method === 'GET') {
      return overviewPage(state, found, q);
    }
    const access = handleAccess(state, method, rest, q, body);
    if (access) return access;

    // Secrets: /environments/{env}/secrets[/<folder…>/<KEY>[/versions]]
    const inEnv = /^\/environments\/([^/]+)\/secrets(:move)?(?:\/(.+?))?(\/versions)?$/.exec(rest);
    if (inEnv) {
      const envSlug = decodeURIComponent(inEnv[1]);
      if (!found.environments.some((e) => e.slug === envSlug)) {
        return fail(404, 'environment_not_found', 'no such environment');
      }
      const here = (path: string): Where => ({ project: found.slug, env: envSlug, path });
      const lives = (s: FakeSecret, w: Where) => sameWhere(whereOf(state, s), w);
      // The folder tree is the project's, so a folder exists for every environment.
      const folderExists = (path: string) =>
        path === '/' ||
        state.folders.some((f) => projectOf(state, f) === found.slug && f.path === path);

      if (inEnv[2] === ':move') {
        if (method !== 'POST') return fail(405, 'method_not_allowed', 'method not allowed');
        const to = String(body?.to ?? '');
        if (!folderExists(to)) return fail(404, 'folder_not_found', 'no such folder', { path: to });
        const from = here(String(body?.from ?? '/'));
        const keys: string[] = body?.keys ?? [];
        let moved = 0;
        for (const s of state.secrets) {
          if (!lives(s, from) || !keys.includes(s.key)) continue;
          s.project = from.project;
          s.env = from.env;
          s.path = to;
          moved++;
        }
        return json(200, { moved });
      }

      if (!inEnv[3]) {
        if (method !== 'GET') return fail(405, 'method_not_allowed', 'method not allowed');
        const where = here(q.get('path') ?? '/');
        const search = (q.get('search') ?? '').toLowerCase();
        const rows = state.secrets.filter(
          (s) => lives(s, where) && s.key.toLowerCase().includes(search),
        );
        return paged(
          state,
          q,
          'secrets',
          rows.map((s) => secretRow(s, where)),
          (s) => s.key,
        );
      }

      // Everything before the last segment is the folder, the last is the key.
      const segments = inEnv[3].split('/').map(decodeURIComponent);
      const key = segments.pop() ?? '';
      const where = here(segments.length ? '/' + segments.join('/') : '/');
      const existing = state.secrets.find((s) => lives(s, where) && s.key === key);

      if (method === 'GET' && inEnv[4]) {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret');
        return json(200, {
          key,
          path: where.path,
          currentVersion: existing.versions.length,
          versions: existing.versions
            .map((_, i) => ({
              version: i + 1,
              createdBy: { type: 'user', id: user.id },
              createdByName: 'Admin',
              createdAt: now,
            }))
            .reverse(),
        });
      }
      if (method === 'GET') {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret');
        const version = Number(q.get('version') ?? existing.versions.length);
        return json(200, {
          ...secretRow(existing, where),
          // A value the caller may not read is left out.
          value: existing.hidden ? undefined : existing.versions[version - 1],
          version,
          currentVersion: existing.versions.length,
          createdBy: { type: 'user', id: user.id },
          versionAt: now,
        });
      }
      if (method === 'PUT') {
        // A write never creates a folder unless it asks to, which the web UI
        // never does: it always writes into the folder it is looking at.
        if (!folderExists(where.path) && !body.createFolders) {
          return fail(404, 'folder_not_found', 'no such folder', { path: where.path });
        }
        const warnings = keyWarnings(key);
        // An add of a key that is there: the project's setting answers.
        if (existing && body.add) {
          const params = { path: where.path, key };
          const overwrite = found.secretOverwrite ?? 'warn';
          if (overwrite === 'error') {
            return fail(409, 'secret_exists', 'a secret with that key is already there', params);
          }
          if (overwrite === 'warn') {
            warnings.push({ code: 'secret_exists', message: 'already there', params });
          }
        }
        if (warnings.length && !body.acknowledgeWarnings) {
          return fail(400, 'key_acknowledgement_required', 'flagged', { warnings });
        }
        const withWarnings = (row: ReturnType<typeof secretRow>) =>
          warnings.length ? { ...row, warnings } : row;
        if (existing) {
          if (existing.versions.at(-1) !== body.value) existing.versions.push(body.value);
          if (body.comment !== undefined) existing.comment = body.comment;
          return json(200, withWarnings(secretRow(existing, where)));
        }
        const created: FakeSecret = {
          ...where,
          key,
          comment: body.comment ?? '',
          versions: [body.value],
          updatedAt: now,
        };
        state.secrets.push(created);
        return json(201, withWarnings(secretRow(created, where)));
      }
      if (method === 'DELETE') {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret');
        state.secrets = state.secrets.filter((s) => s !== existing);
        return json(204);
      }
    }

    // Roles: the built-ins the server ships and this project's custom ones.
    const inThisProject = (r: FakeRole) => (r.project ?? state.projects[0]?.slug) === found.slug;
    const roles = () => state.access.roles.filter(inThisProject);
    const role = /^\/roles(?:\/([^/]+))?$/.exec(rest);
    if (role) {
      const slug = role[1] ? decodeURIComponent(role[1]) : null;
      if (slug === null) {
        if (method === 'GET') {
          // The built-ins first, in their fixed order, then the custom roles
          // by slug: one sequence that `limit` cuts wherever it falls.
          const rows = roles()
            .filter((r) => matchesSearch(q.get('search'), r.name, r.slug))
            .map(roleRow);
          return paged(state, q, 'roles', rows, (r) => {
            const fixed = reservedSlugs.indexOf(r.slug);
            return r.builtIn ? `0${fixed < 0 ? 9 : fixed}` : `1${r.slug}`;
          });
        }
        if (method === 'POST') {
          if (reservedSlugs.includes(body.slug)) {
            return fail(409, 'role_slug_reserved', 'that slug belongs to a built-in role');
          }
          if (roles().some((r) => r.slug === body.slug)) {
            return fail(409, 'role_slug_taken', 'a role with that slug already exists');
          }
          if (!String(body.name ?? '').trim())
            return fail(400, 'name_empty', 'name must not be empty');
          const invalid = invalidRule(body.permissions);
          if (invalid) return fail(400, 'permissions_invalid', 'a rule is not valid', invalid);
          const created: FakeRole = {
            slug: body.slug,
            name: body.name,
            description: body.description ?? '',
            permissions: body.permissions ?? [],
            project: found.slug,
          };
          state.access.roles.push(created);
          return json(201, roleRow(created));
        }
      } else {
        const existing = roles().find((r) => r.slug === slug);
        if (!existing) return fail(404, 'role_not_found', 'no such role');
        if (method === 'GET') return json(200, roleRow(existing));
        if (method === 'PATCH' && existing.builtIn) {
          // The only field a built-in accepts; the instance's list is a ceiling.
          if (body.hidden === undefined) {
            return fail(400, 'role_slug_reserved', 'a built-in role cannot be edited');
          }
          if (existing.slug === 'admin') {
            return fail(400, 'role_cannot_be_hidden', 'the admin role cannot be hidden');
          }
          if (!body.hidden && existing.hiddenBy === 'instance') {
            return fail(409, 'role_hidden', 'the instance hides that role', {
              role: existing.slug,
            });
          }
          existing.hidden = body.hidden;
          existing.hiddenBy = body.hidden ? 'project' : null;
          return json(200, roleRow(existing));
        }
        if (method === 'PATCH') {
          if (body.permissions !== undefined) {
            const invalid = invalidRule(body.permissions);
            if (invalid) return fail(400, 'permissions_invalid', 'a rule is not valid', invalid);
            existing.permissions = body.permissions;
          }
          if (body.name !== undefined) {
            if (!String(body.name).trim()) return fail(400, 'name_empty', 'name must not be empty');
            existing.name = body.name;
          }
          if (body.slug !== undefined) existing.slug = body.slug;
          if (body.description !== undefined) existing.description = body.description;
          return json(200, roleRow(existing));
        }
        if (method === 'DELETE') {
          if (existing.builtIn) {
            return fail(409, 'role_slug_reserved', 'a built-in role cannot be deleted');
          }
          const count = existing.assignedTo?.length ?? 0;
          if (count > 0) return fail(409, 'role_in_use', 'the role is assigned', { count });
          state.access.roles = state.access.roles.filter((r) => r !== existing);
          return json(204);
        }
      }
    }
  }

  // The directory is a search, never a listing, and is the one route that
  // answers with an email address.
  if (p === '/directory/users' && method === 'GET') {
    const query = (q.get('query') ?? '').toLowerCase();
    const hits = state.access.people.filter(
      (person) =>
        query !== '' &&
        (person.name.toLowerCase().includes(query) || person.email.toLowerCase().includes(query)),
    );
    return json(200, {
      users: hits.slice(0, 10).map(userRefRow),
    });
  }
  if (p === '/groups' && method === 'GET') {
    const rows = state.access.groups.filter((g) => matchesSearch(q.get('search'), g.name, g.slug));
    return paged(state, q, 'groups', rows.map(groupRow), inOrder);
  }

  if (p === '/identities' && method === 'GET') {
    // By name, then id, which is what the cursor names.
    const rows = state.identities.filter((i) => matchesSearch(q.get('search'), i.name));
    return paged(state, q, 'identities', rows.map(identityRow), (i) => `${i.name}\u0000${i.id}`);
  }
  if (p === '/identities' && method === 'POST') {
    const me = state.session;
    const owner =
      typeof body.organizationId === 'string' ? body.organizationId : me?.organization?.id;
    const standing = (me?.organizations ?? []).find((o) => o.id === owner);
    // In an organization its standing decides; a fixture that gives none
    // falls back to the caller's own `canCreateIdentities`.
    const allowed = owner
      ? (standing?.canCreateIdentities ?? me?.canCreateIdentities !== false)
      : (me?.instanceCanCreateIdentities ?? me?.canCreateIdentities) !== false;
    if (!allowed) {
      return fail(403, 'permission_denied', 'you do not have permission to do this', {
        subject: 'identity',
        action: 'create',
      });
    }
    if (state.identities.some((i) => i.name === body.name)) {
      return fail(409, 'identity_name_taken', 'an identity with that name already exists');
    }
    const placed = owner ? (standing ?? me?.organization) : null;
    const created: FakeIdentity = {
      id: `id-${nextId++}`,
      name: body.name,
      clientId: `client-${nextId++}`,
      lastLoginAt: null,
      organization: placed ? { id: placed.id, slug: placed.slug, name: placed.name } : null,
    };
    state.identities.push(created);
    return json(201, { ...identityRow(created), clientSecret: `secret-${created.id}` });
  }
  const identity = /^\/identities\/([^/]+)(\/rotate)?$/.exec(p);
  if (identity) {
    const existing = state.identities.find((i) => i.id === identity[1]);
    if (!existing) return fail(404, 'identity_not_found', 'no such identity');
    if (method === 'PATCH') {
      if (body.name !== undefined) existing.name = body.name;
      return json(200, identityRow(existing));
    }
    if (method === 'POST' && identity[2]) {
      return json(200, { ...identityRow(existing), clientSecret: `rotated-${existing.id}` });
    }
    if (method === 'DELETE') {
      state.identities = state.identities.filter((i) => i !== existing);
      return json(204);
    }
  }

  // Administration: users, invitations by another name, groups (read) and
  // the instance's two-step policy and hidden built-in roles.
  if (p === '/users' && method === 'GET') {
    const rows = state.session
      ? [selfUserRow(state.session), ...state.users.map((u) => userRow(u, state.access.groups))]
      : [];
    const status = q.get('status');
    const role = q.get('role');
    const matching = rows.filter(
      (u) =>
        (!status || u.status === status) &&
        (!role || u.instanceRole === role) &&
        matchesSearch(q.get('search'), u.name, u.email),
    );
    return paged(state, q, 'users', matching, inOrder);
  }
  if (p === '/users' && method === 'POST') {
    const email = String(body.email ?? '').trim();
    if (!email) return fail(400, 'email_invalid', 'that is not a valid email address');
    if (email === state.session?.email || state.users.some((u) => u.email === email)) {
      return fail(409, 'email_taken', 'that email already has an account');
    }
    const created: FakeUser = {
      id: `u-${nextId++}`,
      email,
      firstName: '',
      lastName: '',
      status: 'invited',
      instanceRole: body.instanceRole === 'admin' ? 'admin' : 'member',
      mfa: { totp: false, passkeys: 0 },
      groups: Array.isArray(body.groups) ? body.groups : [],
      inviteExpiresAt: '2026-09-23T10:00:00.000Z',
      lastLoginAt: null,
    };
    state.users.push(created);
    return json(201, {
      user: userRow(created, state.access.groups),
      ...linkResult(state, 'hki_', body),
    });
  }
  // The id excludes ':' so the greedy [^/]+ cannot swallow the action suffix.
  const userMatch = /^\/users\/([^/:]+)(:resend-invite|:reset-password|:reset-mfa|\/photo)?$/.exec(
    p,
  );
  if (userMatch) {
    const id = decodeURIComponent(userMatch[1]!);
    const suffix = userMatch[2] ?? '';
    const isSelf = state.session?.id === id;
    const existing = state.users.find((u) => u.id === id);

    if (suffix === '' && method === 'PATCH') {
      if (!existing && !isSelf) return fail(404, 'user_not_found', 'no such user');
      const currentRole = isSelf ? state.session!.instanceRole : existing!.instanceRole;
      if (body.status !== undefined) {
        if (isSelf)
          return fail(403, 'cannot_modify_self', 'you cannot do that to your own account');
        existing!.status = body.status;
      }
      if (body.instanceRole !== undefined && body.instanceRole !== currentRole) {
        if (wouldLeaveNoAdmin(state, id, currentRole)) {
          return fail(409, 'last_admin', 'the instance needs at least one admin');
        }
        if (isSelf) state.session!.instanceRole = body.instanceRole;
        else existing!.instanceRole = body.instanceRole;
      }
      return json(
        200,
        isSelf ? selfUserRow(state.session!) : userRow(existing!, state.access.groups),
      );
    }
    if (suffix === '' && method === 'DELETE') {
      if (isSelf) return fail(403, 'cannot_modify_self', 'you cannot do that to your own account');
      if (!existing) return fail(404, 'user_not_found', 'no such user');
      if (wouldLeaveNoAdmin(state, id, existing.instanceRole)) {
        return fail(409, 'last_admin', 'the instance needs at least one admin');
      }
      if (q.get('confirm') !== existing.email) {
        return fail(400, 'confirmation_mismatch', 'that did not match');
      }
      state.users = state.users.filter((u) => u !== existing);
      return json(204);
    }
    if ((suffix === ':resend-invite' || suffix === ':reset-password') && method === 'POST') {
      if (!existing && !isSelf) return fail(404, 'user_not_found', 'no such user');
      const prefix = suffix === ':resend-invite' ? 'hki_' : 'hkr_';
      return json(200, linkResult(state, prefix, body ?? {}));
    }
    if (suffix === ':reset-mfa' && method === 'POST') {
      if (!existing && !isSelf) return fail(404, 'user_not_found', 'no such user');
      if (existing) existing.mfa = { totp: false, passkeys: 0 };
      return json(204);
    }
    if (suffix === '/photo' && method === 'DELETE') {
      if (!existing && !isSelf) return fail(404, 'user_not_found', 'no such user');
      if (existing) existing.photoUrl = null;
      else if (state.session) state.session.photoUrl = null;
      return json(204);
    }
  }

  if (p === '/groups' && method === 'POST') {
    if (!String(body.name ?? '').trim()) return fail(400, 'name_empty', 'a name is required');
    const slug = String(body.slug ?? '').trim();
    if (!slug) return fail(400, 'slug_invalid', 'a slug is required');
    if (state.access.groups.some((g) => g.slug === slug)) {
      return fail(409, 'group_slug_taken', 'a group with that slug already exists');
    }
    const created: FakeGroup = {
      id: `g-${nextId++}`,
      name: body.name,
      slug,
      description: body.description ?? '',
      source: 'local',
      instanceRole: body.instanceRole ?? null,
      members: [],
      projects: [],
    };
    state.access.groups.push(created);
    return json(201, groupRow(created));
  }
  const group = /^\/groups\/([^/]+)(\/.*)?$/.exec(p);
  if (group) {
    const found = state.access.groups.find((g) => g.id === decodeURIComponent(group[1]));
    if (!found) return fail(404, 'group_not_found', 'no such group');
    const rest = group[2] ?? '';
    const readOnly = () =>
      (found.source ?? 'local') !== 'local'
        ? fail(409, 'group_read_only', 'this group is synced and cannot be changed here')
        : null;

    if (rest === '' && method === 'GET') {
      return json(200, {
        ...groupRow(found),
        projects: (found.projects ?? []).map((r) => ({
          ...r,
          inherited: r.inherited ?? false,
          organization: r.organization ?? null,
        })),
      });
    }
    if (rest === '' && method === 'PATCH') {
      const blocked = readOnly();
      if (blocked) return blocked;
      if (
        body.name === undefined &&
        body.slug === undefined &&
        body.description === undefined &&
        body.instanceRole === undefined
      ) {
        return fail(400, 'nothing_to_change', 'nothing to change');
      }
      if (body.name !== undefined) {
        if (!String(body.name).trim()) return fail(400, 'name_empty', 'a name is required');
        found.name = body.name;
      }
      if (body.slug !== undefined) {
        if (state.access.groups.some((g) => g !== found && g.slug === body.slug)) {
          return fail(409, 'group_slug_taken', 'a group with that slug already exists');
        }
        found.slug = body.slug;
      }
      if (body.description !== undefined) found.description = body.description;
      if (body.instanceRole !== undefined) found.instanceRole = body.instanceRole;
      return json(200, groupRow(found));
    }
    if (rest === '' && method === 'DELETE') {
      const blocked = readOnly();
      if (blocked) return blocked;
      state.access.groups = state.access.groups.filter((g) => g !== found);
      return json(204);
    }
    if (rest === '/members' && method === 'GET') {
      const rows = (found.members ?? [])
        .map((mem) => groupMemberRow(state, mem))
        .filter((row) => {
          const person = row.user && state.access.people.find((x) => x.id === row.user!.id);
          return matchesSearch(q.get('search'), row.user?.name, person?.email, row.identity?.name);
        });
      return paged(state, q, 'members', rows, inOrder);
    }
    if (rest === '/members' && method === 'POST') {
      const blocked = readOnly();
      if (blocked) return blocked;
      const subject = body.subject ?? {};
      if (subject.type === 'user' && !state.access.people.some((u) => u.id === subject.id)) {
        return fail(404, 'user_not_found', 'no such user');
      }
      if (subject.type === 'identity' && !state.identities.some((i) => i.id === subject.id)) {
        return fail(404, 'identity_not_found', 'no such identity');
      }
      found.members ??= [];
      if (found.members.some((mem) => mem.type === subject.type && mem.id === subject.id)) {
        return fail(409, 'membership_exists', 'that subject is already a member');
      }
      const member = { type: subject.type, id: subject.id };
      found.members.push(member);
      return json(201, groupMemberRow(state, member));
    }
    const member = /^\/members\/([^/]+)$/.exec(rest);
    if (member && method === 'DELETE') {
      const blocked = readOnly();
      if (blocked) return blocked;
      const memberId = decodeURIComponent(member[1]);
      const before = found.members?.length ?? 0;
      found.members = (found.members ?? []).filter((mem) => groupMemberId(mem) !== memberId);
      if (found.members.length === before) {
        return fail(404, 'membership_not_found', 'no such membership');
      }
      return json(204);
    }
  }
  // Instance settings: two-step verification policy and hidden built-in roles.
  if (p === '/instance/settings') {
    if (method === 'GET') return json(200, state.instanceSettings);
    if (method === 'PATCH') {
      if (body.requireMfa !== undefined) state.instanceSettings.requireMfa = body.requireMfa;
      if (body.hiddenBuiltInRoles !== undefined) {
        state.instanceSettings.hiddenBuiltInRoles = body.hiddenBuiltInRoles;
      }
      return json(200, state.instanceSettings);
    }
  }

  const privilegeRow = (fp: FakeInstancePrivilege): InstancePrivilege => {
    const directoryUser = state.access.people.find((u) => u.id === fp.subject.id);
    const group = state.access.groups.find((g) => g.id === fp.subject.id);
    const isTemporary = fp.temporaryAccessEndTime != null;
    return {
      id: fp.id,
      subject: fp.subject,
      user: fp.subject.type === 'user' && directoryUser ? userRefRow(directoryUser) : null,
      group: fp.subject.type === 'group' && group ? groupSubjectRow(group) : null,
      permissions: fp.permissions ?? [{ subject: 'project', action: ['create'] }],
      isTemporary,
      temporaryMode: isTemporary ? 'relative' : '',
      temporaryRange: isTemporary ? (fp.temporaryRange ?? '') : '',
      temporaryAccessStartTime: isTemporary ? now : null,
      temporaryAccessEndTime: fp.temporaryAccessEndTime ?? null,
      expired: fp.expired ?? false,
      createdBy: {
        id: user.id,
        email: user.email,
        name: 'Ada Lovelace',
        photoUrl: null,
        status: 'active',
      },
      createdAt: now,
    };
  };

  // Who besides an instance admin may create a project.
  if (p === '/instance/privileges' && method === 'GET') {
    return paged(state, q, 'privileges', state.instancePrivileges.map(privilegeRow), inOrder);
  }
  if (p === '/instance/privileges' && method === 'POST') {
    if (
      body.subject?.type === 'user' &&
      !state.access.people.some((u) => u.id === body.subject.id)
    ) {
      return fail(404, 'user_not_found', 'no such user');
    }
    if (
      body.subject?.type === 'group' &&
      !state.access.groups.some((g) => g.id === body.subject.id)
    ) {
      return fail(404, 'group_not_found', 'no such group');
    }
    const created: FakeInstancePrivilege = {
      id: `priv-${nextId++}`,
      subject: body.subject,
      permissions: body.permissions,
      temporaryRange: body.temporaryRange ?? null,
      temporaryAccessEndTime: body.temporaryRange ? '2026-09-27T10:00:00.000Z' : null,
      expired: false,
    };
    state.instancePrivileges.push(created);
    return json(201, privilegeRow(created));
  }
  const privilege = /^\/instance\/privileges\/([^/]+)$/.exec(p);
  if (privilege && method === 'DELETE') {
    const before = state.instancePrivileges.length;
    state.instancePrivileges = state.instancePrivileges.filter((x) => x.id !== privilege[1]);
    if (state.instancePrivileges.length === before) {
      return fail(404, 'instance_privilege_not_found', 'no such instance privilege');
    }
    return json(204);
  }

  return fail(404, 'route_not_found', 'no such route');
}

/**
 * Renders the application at `path` against `api`. Returns the router, so a
 * test can read where it ended up.
 */
export function renderApp(api: FakeApi, path: string) {
  forgetSession();
  clearLinkTokens();
  clearSignInNotice();
  vi.stubGlobal('fetch', api.fetch);
  // `staleTime` as `src/main.tsx` has it, because caching is part of what is
  // under test: with 0, every query is stale the moment it lands, so a second
  // observer of one — a loader that runs again, a component that mounts twice
  // behind a pending state — fetches again where the real app reads the cache,
  // and a test that counts calls then passes or fails on how fast the machine
  // is. `retry` is the one deliberate difference: a test must not wait out a
  // retry to see a failure.
  const queryClient = new QueryClient({
    defaultOptions: { queries: { staleTime: 5_000, retry: false } },
  });
  const router = createRouter({
    routeTree,
    context: { queryClient },
    history: createMemoryHistory({ initialEntries: [path] }),
    // As `src/main.tsx` has them: a route with no error screen of its own
    // must show the app's, not the library's.
    defaultErrorComponent: RouteError,
    defaultNotFoundComponent: RouteNotFound,
  });
  // Every commit the application makes, for a test that asserts a page settles
  // rather than re-rendering itself forever. A loop that renders on a timer or
  // an effect never throws, so counting is the only way to see it.
  let commits = 0;
  const result = render(
    (
      <Profiler id="app" onRender={() => (commits += 1)}>
        <QueryClientProvider client={queryClient}>
          <DirectionProvider direction={directionFor('en')}>
            <RouterProvider router={router} />
          </DirectionProvider>
        </QueryClientProvider>
      </Profiler>
    ) as ReactElement,
  );
  // queryClient is exposed so a test can assert on the cache itself — for
  // instance, that a one-time secret never lingers in it after its dialog closes.
  return {
    ...result,
    router,
    queryClient,
    location: () => router.state.location,
    commits: () => commits,
  };
}

/** Lets anything already scheduled run, so `commits()` reads a settled tree. */
export async function settle(ms = 60) {
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, ms));
  });
}

/**
 * The browser history of the last `renderAppInBrowser`, kept so the next one
 * can undo its patch of `window.history` first: each instance wraps
 * `pushState` and `replaceState`, and stacking them would leave a router that
 * is already unmounted listening to the new test's navigations.
 */
let lastBrowserHistory: ReturnType<typeof createBrowserHistory> | null = null;

/**
 * `renderApp` on jsdom's own history instead of a memory one. A route that
 * reads or rewrites the URL or `history.state` must be tested here: a browser
 * history watches `pushState` and `replaceState` on the real `window`, so the
 * router re-matches after a rewrite exactly as a browser does, while a memory
 * history never sees one and passes whatever the page did.
 */
export function renderAppInBrowser(api: FakeApi, path: string) {
  lastBrowserHistory?.destroy();
  lastBrowserHistory = null;
  forgetSession();
  clearLinkTokens();
  clearSignInNotice();
  vi.stubGlobal('fetch', api.fetch);
  // Where the browser is before the app boots, as opening the link would be.
  window.history.pushState(null, '', path);
  const history = createBrowserHistory();
  lastBrowserHistory = history;
  const queryClient = new QueryClient({
    defaultOptions: { queries: { staleTime: 5_000, retry: false } },
  });
  // `scrollRestoration` as `src/main.tsx` has it: it keys what it puts in
  // sessionStorage off the location, so it is one of the things a token in a
  // path could leak into, and a browser-faithful render should include it.
  const router = createRouter({
    routeTree,
    context: { queryClient },
    history,
    scrollRestoration: true,
    defaultErrorComponent: RouteError,
    defaultNotFoundComponent: RouteNotFound,
  });
  const result = render(
    (
      <QueryClientProvider client={queryClient}>
        <DirectionProvider direction={directionFor('en')}>
          <RouterProvider router={router} />
        </DirectionProvider>
      </QueryClientProvider>
    ) as ReactElement,
  );
  return { ...result, router, queryClient, history, location: () => router.state.location };
}

/**
 * A browser that can do WebAuthn, for the pages that offer a passkey. jsdom
 * has none, which is how the controls are absent everywhere else; this is the
 * other half of that test. The credential it hands back carries `toJSON`, as
 * a current browser's does, so `src/lib/webauthn.ts` serialises it the way it
 * would there.
 *
 * Returns the two spies (a test reads the `mediation` autofill asks for, and
 * can make either of them refuse) and `restore`, for an `afterEach`.
 */
export function stubPasskeys(options: { conditionalMediation?: boolean } = {}) {
  const credential = {
    id: 'cred-1',
    type: 'public-key',
    rawId: 'cred-1',
    response: { clientDataJSON: 'e30' },
    clientExtensionResults: {},
  };
  const made = { ...credential, toJSON: () => credential };
  const get = vi.fn<(init?: CredentialRequestOptions) => Promise<typeof made>>(() =>
    Promise.resolve(made),
  );
  const create = vi.fn<(init?: CredentialCreationOptions) => Promise<typeof made>>(() =>
    Promise.resolve(made),
  );
  // A function, because that is what the feature detection looks for; the
  // statics hang off it as they do on the real constructor.
  const constructor = function PublicKeyCredential() {} as unknown as {
    isConditionalMediationAvailable: () => Promise<boolean>;
  };
  constructor.isConditionalMediationAvailable = () =>
    Promise.resolve(options.conditionalMediation ?? false);
  vi.stubGlobal('PublicKeyCredential', constructor);
  const had = Object.getOwnPropertyDescriptor(navigator, 'credentials');
  Object.defineProperty(navigator, 'credentials', { value: { get, create }, configurable: true });
  return {
    get,
    create,
    credential,
    restore() {
      vi.unstubAllGlobals();
      if (had) Object.defineProperty(navigator, 'credentials', had);
      else delete (navigator as { credentials?: unknown }).credentials;
    },
  };
}

/**
 * Chooses how many rows a page of a table holds, through that table's own
 * control. The choice is stored for every table, so a test that makes one
 * clears `localStorage` afterwards.
 */
export async function choosePageSize(user: UserEvent, size: number, nav?: HTMLElement) {
  const pages = nav ?? screen.getByRole('navigation', { name: 'Pages' });
  await user.click(within(pages).getByRole('combobox', { name: 'Rows per page' }));
  await user.click(await screen.findByRole('option', { name: String(size) }));
}

/**
 * Everything this browser has put away, as one string: a test asserts that a
 * single-use link token appears in none of it.
 */
export function storedText(): string {
  const out: string[] = [];
  for (const store of [localStorage, sessionStorage]) {
    for (let i = 0; i < store.length; i++) {
      const key = store.key(i);
      if (key !== null) out.push(key, store.getItem(key) ?? '');
    }
  }
  return out.join('\n');
}

/**
 * The address of one project's secrets at one folder (`jellyfin/db`, the root
 * by default), every environment shown: the page the app opens on. Tests that
 * only need "a signed-in page" use it with the defaults.
 */
export function secretsPath(project = 'homelab', folder = '') {
  return `/secrets${folder ? `/${folder}` : ''}?project=${project}`;
}

/** The address of the groups admin page, or one group's by slug. */
export function groupsPath(slug?: string) {
  return slug ? `/admin/groups/${slug}` : '/admin/groups';
}

/** The paging control under the table on screen. */
export const pagesControl = () => screen.findByRole('navigation', { name: 'Pages' });

/** The browser's address as the router last wrote it, for asserting on its parameters. */
export const addressParams = () => new URLSearchParams(window.location.search);

/** The browser's address, path and query, as a reload would open it. */
export const currentAddress = () => window.location.pathname + window.location.search;

/** The browser's Back (or, with `delta` 1, Forward) button, and a moment for the router to follow. */
export async function historyGo(delta = -1) {
  await act(async () => {
    window.history.go(delta);
    await new Promise((resolve) => setTimeout(resolve, 30));
  });
}

/**
 * A table's paging by its address, on a browser history, for a table
 * of three pages whose ranges are `ranges`: Next pushes an entry naming the
 * page with `cursor`; a reload onto the third page's address shows its rows,
 * and Previous walks back from there without the cursors a visit collected,
 * the first page's address with no cursor at all; Back returns to the page
 * before. The page size must already be stored; returns the last render.
 */
export async function expectPagingByAddress(
  api: FakeApi,
  path: string,
  ranges: [string, string, string],
) {
  const user = userEvent.setup();
  let app = renderAppInBrowser(api, path);
  let pages = await pagesControl();
  await waitFor(() => expect(pages).toHaveTextContent(ranges[0]));
  const entries = window.history.length;

  await user.click(within(pages).getByRole('button', { name: 'Next page' }));
  await waitFor(() => expect(pages).toHaveTextContent(ranges[1]));
  expect(addressParams().get('cursor')).toBeTruthy();
  expect(window.history.length).toBe(entries + 1);
  await user.click(within(pages).getByRole('button', { name: 'Next page' }));
  await waitFor(() => expect(pages).toHaveTextContent(ranges[2]));
  expect(window.history.length).toBe(entries + 2);
  const third = currentAddress();
  app.unmount();

  // A reload onto the third page: its rows, and the way back without a visit.
  app = renderAppInBrowser(api, third);
  pages = await pagesControl();
  await waitFor(() => expect(pages).toHaveTextContent(ranges[2]));
  await user.click(within(pages).getByRole('button', { name: 'Previous page' }));
  await waitFor(() => expect(pages).toHaveTextContent(ranges[1]));
  expect(addressParams().get('cursor')).toBeTruthy();
  await user.click(within(pages).getByRole('button', { name: 'Previous page' }));
  await waitFor(() => expect(pages).toHaveTextContent(ranges[0]));
  // The first page's address is clean.
  await waitFor(() => expect(addressParams().has('cursor')).toBe(false));
  expect(within(pages).getByRole('button', { name: 'Previous page' })).toBeDisabled();

  // Back is the page before.
  await historyGo(-1);
  await waitFor(() => expect(pages).toHaveTextContent(ranges[1]));
  expect(addressParams().get('cursor')).toBeTruthy();
  return app;
}

/**
 * Typing in a table's search box on a browser history, from its second page:
 * once it settles, the address holds the text and no cursor, in the entry
 * that was showing rather than a new one; Back then shows the entry before,
 * with the box following the address, and Forward the search again.
 */
export async function expectSearchReplaces(
  api: FakeApi,
  path: string,
  box: () => HTMLElement,
  text: string,
  ranges: { first: string; second: string; found: string },
) {
  const user = userEvent.setup();
  const app = renderAppInBrowser(api, path);
  const pages = await pagesControl();
  await waitFor(() => expect(pages).toHaveTextContent(ranges.first));
  await user.click(within(pages).getByRole('button', { name: 'Next page' }));
  await waitFor(() => expect(pages).toHaveTextContent(ranges.second));
  const entries = window.history.length;

  await user.type(box(), text);
  await waitFor(() => expect(pages).toHaveTextContent(ranges.found));
  await waitFor(() => expect(addressParams().get('search')).toBe(text));
  expect(addressParams().has('cursor')).toBe(false);
  expect(window.history.length).toBe(entries);
  expect(box()).toHaveValue(text);

  await historyGo(-1);
  await waitFor(() => expect(pages).toHaveTextContent(ranges.first));
  expect(box()).toHaveValue('');
  await historyGo(1);
  await waitFor(() => expect(pages).toHaveTextContent(ranges.found));
  expect(box()).toHaveValue(text);
  return app;
}

/**
 * An address whose cursor the server refuses: the table's first page, not the
 * error screen, and the cursor gone from the address.
 */
export async function expectBadCursorDropped(api: FakeApi, path: string, firstRange: string) {
  const joiner = path.includes('?') ? '&' : '?';
  const app = renderAppInBrowser(api, `${path}${joiner}cursor=not-a-cursor`);
  const pages = await pagesControl();
  await waitFor(() => expect(pages).toHaveTextContent(firstRange));
  expect(addressParams().has('cursor')).toBe(false);
  expect(screen.queryByRole('button', { name: 'Try again' })).not.toBeInTheDocument();
  return app;
}
