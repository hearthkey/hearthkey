/**
 * The organization routes on top of the fake API (`src/test/harness`):
 * the licence and the organizations. `fakeOrganizations(api, options)` wraps the
 * fake's `fetch`, so every call is still recorded in `api.calls`, `api.fails`
 * still refuses one, and anything the open fake answers is answered there; a
 * route it does not know is answered here. `/status` and `/auth/me` gain the
 * licence's features and the caller's organizations.
 */
import type {
  Group,
  Membership,
  Role,
  RoleAssignment,
  GroupMember,
  Identity,
  OrganizationStanding,
  Privilege,
  Project,
  Rule,
  UserRef,
  UserStatus,
  Guardrail,
  GuardrailAppliesTo,
  License,
  LicenseBanner,
  LicenseState,
  Organization,
  OrganizationPolicy,
  OrganizationUser,
  OrgRole,
} from '@/lib/api';
import { fakeFail, fakeJson, fakeMatches, fakePaged } from '@/test/harness';
import type { FakeApi } from '@/test/harness';

const now = '2026-09-12T10:00:00.000Z';

/** A person an organization lists: one it owns, or an external member. */
export interface FakeOrgUser {
  id: string;
  email: string;
  firstName: string;
  lastName: string;
  status?: UserStatus;
  /** An instance-level user holding a membership here. */
  external?: boolean;
  mfa?: { totp?: boolean; passkeys?: number };
  lastLoginAt?: string | null;
  inviteExpiresAt?: string | null;
}

export interface FakeOrgIdentity {
  id: string;
  name: string;
  clientId?: string;
  lastLoginAt?: string | null;
}

export interface FakeOrgGroup {
  id: string;
  slug: string;
  name: string;
  description?: string;
  /** User and identity ids. */
  members?: string[];
}

export interface FakeOrgAssignment {
  role: string;
  /** Set to make it temporary, ending then. */
  endsAt?: string;
}

export interface FakeOrgMembership {
  id: string;
  type: 'user' | 'identity' | 'group';
  subjectId: string;
  roles: FakeOrgAssignment[];
  projectRoles?: FakeOrgAssignment[];
  external?: boolean;
  privileges?: Privilege[];
}

export interface FakeOrgRole {
  slug: string;
  name?: string;
  description?: string;
  permissions?: Rule[];
}

export interface FakeGuardrail {
  slug: string;
  name?: string;
  description?: string;
  appliesTo?: GuardrailAppliesTo;
  permissions?: Rule[];
}

export interface FakeOrganization {
  id: string;
  slug: string;
  name: string;
  description?: string;
  deleted?: boolean;
  /** The caller's organization roles; empty for none. */
  roles?: OrgRole[];
  /** The caller's own rules here; left out, the documents of `roles`. */
  permissions?: Rule[];
  projectRoles?: string[];
  /** Whether this is the caller's owning organization. */
  owner?: boolean;
  admins?: UserRef[];
  /** Slugs of the open fake's projects that it owns, as it starts. */
  projects?: string[];
  users?: FakeOrgUser[];
  identities?: FakeOrgIdentity[];
  groups?: FakeOrgGroup[];
  memberships?: FakeOrgMembership[];
  roleList?: FakeOrgRole[];
  policy?: Partial<OrganizationPolicy>;
  guardrails?: FakeGuardrail[];
}

export interface FakeOrganizationsOptions {
  license?: Partial<License>;
  organizations?: FakeOrganization[];
  /** `/auth/me`'s `canCreateOrganizations`; left out, an instance admin with the feature. */
  canCreateOrganizations?: boolean;
}

export interface FakeOrganizations {
  api: FakeApi;
  license: License;
  organizations: FakeOrganization[];
  canCreateOrganizations: boolean | undefined;
}

/** The built-in organization roles' documents, as the server ships them. */
export const orgRoleDocuments: Record<OrgRole, Rule[]> = {
  admin: [
    { subject: 'organization', action: ['read', 'edit', 'delete'] },
    { subject: 'member', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
    { subject: 'identity', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
    { subject: 'groups', action: ['read', 'create', 'edit', 'delete', 'grant-privileges'] },
    { subject: 'project', action: ['create'] },
    { subject: 'policy', action: ['read', 'edit'] },
    { subject: 'role', action: ['read', 'create', 'edit', 'delete'] },
  ],
  member: [
    { subject: 'organization', action: ['read'] },
    { subject: 'member', action: ['read'] },
    { subject: 'policy', action: ['read'] },
  ],
  'no-access': [],
};

/** A licence in force: what most tests of the organization pages run under. */
export const licensedLicense = (): License => ({
  state: 'licensed',
  licensed: true,
  features: { organizations: true },
  keyFromEnvironment: false,
  licenseId: 'lic_acme_2026',
  subscriptionEndsAt: '2027-09-01T00:00:00.000Z',
  leaseIssuedAt: '2026-09-12T09:00:00.000Z',
  leaseValidUntil: '2026-09-19T09:00:00.000Z',
  revokedAt: null,
  graceEndsAt: null,
  lastCheckIn: {
    at: '2026-09-12T09:00:00.000Z',
    outcome: 'ok',
    counts: { organizations: 1, activePeople: 12, identities: 3 },
  },
});

/** No key at all: a community server. */
export const communityLicense = (): License => ({
  state: 'community',
  licensed: false,
  features: { organizations: false },
  keyFromEnvironment: false,
  licenseId: null,
  subscriptionEndsAt: null,
  leaseIssuedAt: null,
  leaseValidUntil: null,
  revokedAt: null,
  graceEndsAt: null,
  lastCheckIn: null,
});

const enabled = (state: LicenseState) => state === 'licensed' || state === 'grace';

const orgRow = (o: FakeOrganization, withAdmins: boolean, projects: number): Organization => ({
  id: o.id,
  slug: o.slug,
  name: o.name,
  description: o.description ?? '',
  roles: o.roles ?? [],
  privileges: [],
  projectRoles: o.projectRoles ?? [],
  viaGroups: [],
  isMember: (o.roles ?? []).length > 0,
  counts: {
    projects,
    users: (o.users ?? []).filter((u) => !u.external).length,
    identities: o.identities?.length ?? 0,
    groups: o.groups?.length ?? 0,
  },
  deletedAt: o.deleted ? now : null,
  createdBy: null,
  createdAt: now,
  updatedAt: now,
  ...(withAdmins ? { admins: o.admins ?? [] } : {}),
});

const standingRow = (o: FakeOrganization): OrganizationStanding => {
  const rules = rulesOf(o);
  const allows = (subject: string, action: string) =>
    rules.some(
      (r) =>
        !r.inverted &&
        r.subject === subject &&
        (Array.isArray(r.action) ? r.action : [r.action]).includes(action),
    );
  return {
    id: o.id,
    slug: o.slug,
    name: o.name,
    roles: o.roles ?? [],
    viaGroups: [],
    owner: o.owner ?? false,
    canCreateProjects: allows('project', 'create'),
    canCreateIdentities: allows('identity', 'create'),
  };
};

/** The caller's resolved rules at an organization. */
export const rulesOf = (o: FakeOrganization): Rule[] =>
  o.permissions ?? (o.roles ?? []).flatMap((role) => orgRoleDocuments[role]);

/** The licence as `GET /organizations` reports it to anyone. */
const bannerOf = (license: License): LicenseBanner => ({
  state: license.state,
  lapsesAt: license.state === 'grace' ? license.graceEndsAt : null,
});

export function fakeOrganizations(
  api: FakeApi,
  options: FakeOrganizationsOptions = {},
): FakeOrganizations {
  const orgs: FakeOrganizations = {
    api,
    license: { ...licensedLicense(), ...options.license },
    organizations: options.organizations ?? [],
    canCreateOrganizations: options.canCreateOrganizations,
  };
  // Which organization owns a project is the open fake's own fact
  // (`FakeProject.organization`), which its project routes already honour.
  for (const o of orgs.organizations) {
    for (const slug of o.projects ?? []) {
      const project = api.projects.find((p) => p.slug === slug);
      if (project) project.organization = { id: o.id, slug: o.slug, name: o.name };
    }
  }
  const open = api.fetch;
  api.fetch = async (input, init) => {
    const url = new URL(typeof input === 'string' ? input : (input as Request).url, 'http://ui');
    const path = url.pathname.replace(/^\/api\/v1/, '');
    const method = init?.method ?? 'GET';
    const sent =
      typeof init?.body === 'string' ? (JSON.parse(init.body) as Record<string, unknown>) : {};
    // The caller's standing in each organization, as the open fake's own
    // routes (moving a project in) read it from the session.
    if (api.session) api.session.organizations = standingsOf(orgs);
    // Moving a project into an organization is growth, which the open fake
    // does not know a licence refuses.
    if (
      /^\/projects\/[^/:]+$/.test(path) &&
      method === 'PATCH' &&
      sent.organizationId &&
      !enabled(orgs.license.state)
    ) {
      api.calls.push({ method, path: url.pathname, query: url.searchParams, body: sent });
      return needLicense(orgs)!;
    }
    const response = await open(input, init);
    if (path === '/status' && response.ok) {
      const status = (await response.json()) as Record<string, unknown>;
      return fakeJson(200, {
        ...status,
        licensed: enabled(orgs.license.state),
        features: { organizations: enabled(orgs.license.state) },
      });
    }
    if (path === '/auth/me' && response.ok) {
      const me = (await response.json()) as Record<string, unknown>;
      return fakeJson(200, {
        ...me,
        organizations: standingsOf(orgs),
        canCreateOrganizations:
          orgs.canCreateOrganizations ??
          (me.instanceRole === 'admin' && enabled(orgs.license.state)),
      });
    }
    // A project made in an organization: the open fake makes it, and this
    // one places it.
    if (path === '/projects' && method === 'POST' && response.ok && sent.organizationId) {
      const created = (await response.clone().json()) as { slug: string };
      const owner = orgs.organizations.find((o) => o.id === sent.organizationId);
      const project = api.projects.find((p) => p.slug === created.slug);
      if (owner && project)
        project.organization = { id: owner.id, slug: owner.slug, name: owner.name };
      return response;
    }
    if (response.status !== 404) return response;
    const refused = (await response.clone().json()) as { error?: { message?: string } };
    // Only a route the open fake has no handler for; a refusal `api.fails`
    // set up stands.
    if (refused.error?.message !== 'no such route') return response;
    const body = typeof init?.body === 'string' ? (JSON.parse(init.body) as unknown) : undefined;
    return handle(orgs, method, path, url.searchParams, body) ?? response;
  };
  return orgs;
}

/** The caller's standing in every organization they hold a membership in. */
const standingsOf = (orgs: FakeOrganizations) =>
  orgs.organizations.filter((o) => !o.deleted && (o.roles ?? []).length > 0).map(standingRow);

/** The open fake's projects an organization owns. */
const projectsOf = (orgs: FakeOrganizations, o: FakeOrganization) =>
  orgs.api.projects.filter((p) => p.organization?.id === o.id);

/** What the caller may do at an organization, as the server would resolve it. */
function allows(o: FakeOrganization, subject: string, action: string) {
  return rulesOf(o).some(
    (r) =>
      !r.inverted &&
      r.subject === subject &&
      (Array.isArray(r.action) ? r.action : [r.action]).includes(action),
  );
}

const isInstanceAdmin = (orgs: FakeOrganizations) => orgs.api.session?.instanceRole === 'admin';

const needLicense = (orgs: FakeOrganizations) =>
  enabled(orgs.license.state)
    ? null
    : fakeFail(403, 'license_required', 'an enterprise licence is required', {
        feature: 'organizations',
      });

function handle(
  orgs: FakeOrganizations,
  method: string,
  path: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- request bodies are read field by field, as the server does
): Response | null {
  if (!orgs.api.session) return fakeFail(401, 'unauthorized', 'a session is required');

  if (path === '/instance/license') {
    if (!isInstanceAdmin(orgs)) return fakeFail(403, 'permission_denied', 'instance admins only');
    if (method === 'GET') return fakeJson(200, orgs.license);
    if (orgs.license.keyFromEnvironment) {
      return fakeFail(409, 'license_read_only', 'the key comes from the environment');
    }
    if (method === 'PUT') {
      const key = String(body?.key ?? '');
      if (!key.startsWith('hk_lic_')) return fakeFail(400, 'license_invalid', 'invalid key');
      orgs.license = licensedLicense();
      return fakeJson(200, orgs.license);
    }
    if (method === 'DELETE') {
      const hadOrganizations = orgs.organizations.some((o) => !o.deleted);
      orgs.license = {
        ...communityLicense(),
        state: hadOrganizations ? 'lapsed' : 'community',
      };
      return fakeJson(204);
    }
  }
  if (path === '/instance/license:check-in' && method === 'POST') {
    if (!isInstanceAdmin(orgs)) return fakeFail(403, 'permission_denied', 'instance admins only');
    // No key: a community server, and nothing is contacted.
    if (orgs.license.state === 'community') return fakeJson(200, orgs.license);
    orgs.license = {
      ...orgs.license,
      lastCheckIn: {
        at: now,
        outcome: 'ok',
        counts: {
          organizations: orgs.organizations.filter((o) => !o.deleted).length,
          activePeople: 12,
          identities: 3,
        },
      },
    };
    return fakeJson(200, orgs.license);
  }

  if (path === '/organizations' && method === 'GET') {
    const all = q.get('all') === 'true' && isInstanceAdmin(orgs);
    const rows = orgs.organizations
      .filter((o) => (all ? true : !o.deleted && (o.roles ?? []).length > 0))
      .filter((o) => fakeMatches(q.get('search'), o.name, o.slug))
      .map((o) => orgRow(o, all, projectsOf(orgs, o).length));
    return fakePaged(orgs.api, q, 'organizations', rows, (row) => row.slug, {
      license: bannerOf(orgs.license),
    });
  }
  if (path === '/organizations' && method === 'POST') {
    const refused = needLicense(orgs);
    if (refused) return refused;
    if (!isInstanceAdmin(orgs) && !orgs.canCreateOrganizations) {
      return fakeFail(403, 'permission_denied', 'organization: create needed', {
        subject: 'organization',
        action: 'create',
      });
    }
    const name = String(body?.name ?? '').trim();
    if (!name) return fakeFail(400, 'name_empty', 'name is empty');
    const slug = String(body?.slug ?? '') || name.toLowerCase().replace(/[^a-z0-9]+/g, '-');
    if (orgs.organizations.some((o) => o.slug === slug && !o.deleted)) {
      return fakeFail(409, 'organization_slug_taken', 'slug taken');
    }
    const firstAdmin = body?.firstAdmin ?? { type: 'self' };
    const created: FakeOrganization = {
      id: `org-${slug}`,
      slug,
      name,
      description: String(body?.description ?? ''),
      roles: firstAdmin.type === 'self' ? ['admin'] : [],
    };
    orgs.organizations.push(created);
    const invite =
      firstAdmin.type === 'email'
        ? {
            link: 'https://hearthkey.example/invite/hki_org',
            linkExpiresAt: '2026-09-19T10:00:00.000Z',
            mailSent: body?.sendMail !== false,
            user: orgUserRow(created, {
              id: `u-${slug}-admin`,
              email: firstAdmin.email,
              firstName: '',
              lastName: '',
              status: 'invited',
            }),
          }
        : null;
    if (invite) (created.users ??= []).push({ ...invite.user, status: 'invited' });
    return fakeJson(201, { organization: orgRow(created, false, 0), invite });
  }

  const orgMatch = /^\/organizations\/([^/:]+)(:[a-z-]+)?(\/.*)?$/.exec(path);
  if (!orgMatch) return null;
  const ref = decodeURIComponent(orgMatch[1]!);
  const action = orgMatch[2] ?? '';
  const rest = orgMatch[3] ?? '';
  const org = orgs.organizations.find((o) => o.slug === ref || o.id === ref);
  const visible = org && (isInstanceAdmin(orgs) || (!org.deleted && (org.roles ?? []).length > 0));
  if (!org || !visible) return fakeFail(404, 'organization_not_found', 'no such organization');
  return handleOrganization(orgs, org, method, action, rest, q, body);
}

/** A person as the organization's routes answer them. */
export function orgUserRow(o: FakeOrganization, u: FakeOrgUser): OrganizationUser {
  const name = `${u.firstName} ${u.lastName}`.trim();
  return {
    id: u.id,
    email: u.email,
    firstName: u.firstName,
    lastName: u.lastName,
    displayName: '',
    name,
    photoUrl: null,
    status: u.status ?? 'active',
    instanceRole: null,
    canCreateProjects: false,
    canCreateIdentities: false,
    mfa: { totp: u.mfa?.totp ?? false, passkeys: u.mfa?.passkeys ?? 0 },
    groups: (o.groups ?? [])
      .filter((g) => g.members?.includes(u.id))
      .map((g) => ({ id: g.id, slug: g.slug, name: g.name })),
    inviteExpiresAt: u.inviteExpiresAt ?? null,
    lastLoginAt: u.lastLoginAt ?? null,
    createdAt: now,
    updatedAt: now,
    organization: u.external ? null : { id: o.id, slug: o.slug, name: o.name },
    external: u.external ?? false,
  };
}

function handleOrganization(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  action: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
): Response | null {
  const may = (subject: string, verb: string) => allows(org, subject, verb);
  const denied = (subject: string, verb: string) =>
    fakeFail(403, 'permission_denied', 'permission denied', { subject, action: verb });

  if (action === ':join' && method === 'POST') {
    if (!isInstanceAdmin(orgs)) return denied('organization', 'join');
    org.roles = ['admin'];
    return fakeJson(204);
  }
  if (action === ':leave' && method === 'POST') {
    if (org.owner) return fakeFail(400, 'principal_out_of_scope', 'an owned user cannot leave');
    org.roles = [];
    return fakeJson(204);
  }
  if (action === ':restore' && method === 'POST') {
    if (!isInstanceAdmin(orgs)) return denied('organization', 'restore');
    org.deleted = false;
    if (body?.slug) org.slug = String(body.slug);
    return fakeJson(200, orgRow(org, false, projectsOf(orgs, org).length));
  }
  if (action === ':purge' && method === 'POST') {
    if (!isInstanceAdmin(orgs)) return denied('organization', 'purge');
    if (q.get('confirm') !== org.slug) {
      return fakeFail(400, 'confirmation_mismatch', 'type the slug');
    }
    orgs.organizations = orgs.organizations.filter((o) => o !== org);
    return fakeJson(204);
  }
  if (action) return null;

  if (rest === '') {
    if (method === 'GET') return fakeJson(200, orgRow(org, false, projectsOf(orgs, org).length));
    if (method === 'PATCH') {
      if (!may('organization', 'edit')) return denied('organization', 'edit');
      if (body?.slug && orgs.organizations.some((o) => o !== org && o.slug === body.slug)) {
        return fakeFail(409, 'organization_slug_taken', 'slug taken');
      }
      Object.assign(org, {
        ...(body?.name !== undefined ? { name: String(body.name) } : {}),
        ...(body?.slug !== undefined ? { slug: String(body.slug) } : {}),
        ...(body?.description !== undefined ? { description: String(body.description) } : {}),
      });
      return fakeJson(200, orgRow(org, false, projectsOf(orgs, org).length));
    }
    if (method === 'DELETE') {
      if (!may('organization', 'delete') && !isInstanceAdmin(orgs)) {
        return denied('organization', 'delete');
      }
      if (q.get('confirm') !== org.slug) {
        return fakeFail(400, 'confirmation_mismatch', 'type the slug');
      }
      const counts = orgRow(org, false, projectsOf(orgs, org).length).counts;
      if (counts.projects + counts.users + counts.identities + counts.groups > 0) {
        return fakeFail(409, 'organization_not_empty', 'not empty', { ...counts });
      }
      org.deleted = true;
      return fakeJson(204);
    }
  }
  if (rest === '/permissions' && method === 'GET') {
    if ((org.roles ?? []).length === 0) return denied('organization', 'read');
    return fakeJson(200, { permissions: rulesOf(org), roles: org.roles ?? [] });
  }
  if (rest === '/projects' && method === 'GET') {
    const rows = projectsOf(orgs, org)
      .filter((p) => fakeMatches(q.get('search'), p.name, p.slug))
      .map((p) => projectOf(orgs, p.slug));
    return fakePaged(orgs.api, q, 'projects', rows, (row) => row.slug);
  }
  const scoped = [
    handlePeople,
    handleIdentities,
    handleGroups,
    handleMemberships,
    handleRoles,
    handlePolicy,
  ];
  for (const handler of scoped) {
    const answer = handler(orgs, org, method, rest, q, body, may, denied);
    if (answer) return answer;
  }
  return null;
}

/** The open fake's own answer for one project, as `GET /organizations/{org}/projects` lists it. */
function projectOf(orgs: FakeOrganizations, slug: string): Project {
  const p = orgs.api.projects.find((x) => x.slug === slug)!;
  return {
    id: p.id,
    name: p.name,
    slug: p.slug,
    description: p.description,
    color: p.color ?? 'teal',
    organization: p.organization ?? null,
    mfaRequiredBy: null,
    mfaRequired: false,
    secretOverwrite: 'warn',
    defaultEnvironments: [],
    environments: [],
    roles: p.roles ?? [],
    viaGroups: [],
    isMember: (p.roles ?? []).length > 0,
    deletedAt: null,
    createdAt: now,
    updatedAt: now,
  };
}

/** `/organizations/{org}/users…`: the organization's own people, then its members from outside. */
function handlePeople(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const people = (org.users ??= []);
  // An instance admin manages every organization's people without joining.
  const allowed = (verb: string) => may('member', verb) || isInstanceAdmin(orgs);
  if (rest === '/users' && method === 'GET') {
    if (!allowed('read')) return denied('member', 'read');
    const status = q.get('status');
    const external = q.get('external');
    const rows = people
      .filter((u) => !status || (u.status ?? 'active') === status)
      .filter((u) => !external || String(u.external ?? false) === external)
      .filter((u) => fakeMatches(q.get('search'), u.firstName, u.lastName, u.email))
      .map((u) => orgUserRow(org, u));
    // Owned first, then external, each by name.
    return fakePaged(orgs.api, q, 'users', rows, (row) => `${row.external ? 1 : 0}:${row.name}`);
  }
  if (rest === '/users' && method === 'POST') {
    if (!allowed('create')) return denied('member', 'create');
    const refused = needLicense(orgs);
    if (refused) return refused;
    if (body?.instanceRole !== undefined) {
      return fakeFail(400, 'field_not_supported', 'no instance role here', {
        field: 'instanceRole',
      });
    }
    const email = String(body?.email ?? '');
    if (!email.includes('@')) return fakeFail(400, 'email_invalid', 'not an address');
    const invited: FakeOrgUser = {
      id: `u-${people.length + 1}-${org.slug}`,
      email,
      firstName: '',
      lastName: '',
      status: 'invited',
      inviteExpiresAt: '2026-09-19T10:00:00.000Z',
    };
    people.push(invited);
    return fakeJson(201, {
      link: `https://hearthkey.example/invite/hki_${invited.id}`,
      linkExpiresAt: '2026-09-19T10:00:00.000Z',
      mailSent: body?.sendMail === true && orgs.api.account.mailConfigured,
      user: orgUserRow(org, invited),
    });
  }
  const one = /^\/users\/([^/:]+)(:[a-z-]+)?$/.exec(rest);
  if (one) {
    const person = people.find((u) => u.id === decodeURIComponent(one[1]!));
    if (!person) return fakeFail(404, 'user_not_found', 'no such user');
    const verb = method === 'DELETE' ? 'delete' : 'edit';
    if (!allowed(verb)) return denied('member', verb);
    // An account that is not the organization's: only the instance changes it.
    if (person.external) return denied('member', verb);
    const act = one[2] ?? '';
    if (act === ':resend-invite' || act === ':reset-password') {
      return fakeJson(200, {
        link: `https://hearthkey.example/${act === ':reset-password' ? 'reset-password' : 'invite'}/hk_${person.id}`,
        linkExpiresAt: '2026-09-19T10:00:00.000Z',
        mailSent: body?.sendMail === true && orgs.api.account.mailConfigured,
      });
    }
    if (act === ':reset-mfa' && method === 'POST') {
      person.mfa = {};
      return fakeJson(204);
    }
    if (act) return null;
    if (method === 'GET') return fakeJson(200, orgUserRow(org, person));
    if (method === 'PATCH') {
      if (body?.instanceRole !== undefined) {
        return fakeFail(400, 'field_not_supported', 'no instance role here', {
          field: 'instanceRole',
        });
      }
      if (body?.status) person.status = body.status;
      return fakeJson(200, orgUserRow(org, person));
    }
    if (method === 'DELETE') {
      if (q.get('confirm') !== person.email) {
        return fakeFail(400, 'confirmation_mismatch', 'type the address');
      }
      org.users = people.filter((u) => u !== person);
      return fakeJson(204);
    }
  }
  return null;
}

const identityRow = (org: FakeOrganization, i: FakeOrgIdentity): Identity => ({
  id: i.id,
  name: i.name,
  clientId: i.clientId ?? `client-${i.id}`,
  lastLoginAt: i.lastLoginAt ?? null,
  organization: { id: org.id, slug: org.slug, name: org.name },
  createdBy: null,
  createdAt: now,
  updatedAt: now,
});

/** `/organizations/{org}/identities…`: the identities it owns. */
function handleIdentities(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const identities = (org.identities ??= []);
  const allowed = (verb: string) =>
    may('identity', verb) || isInstanceAdmin(orgs) || standingRow(org).canCreateIdentities;
  if (rest === '/identities' && method === 'GET') {
    if (!allowed('read')) return denied('identity', 'read');
    const rows = identities
      .filter((i) => fakeMatches(q.get('search'), i.name))
      .map((i) => identityRow(org, i));
    return fakePaged(orgs.api, q, 'identities', rows, (row) => row.name);
  }
  if (rest === '/identities' && method === 'POST') {
    if (!allowed('create')) return denied('identity', 'create');
    const refused = needLicense(orgs);
    if (refused) return refused;
    const name = String(body?.name ?? '').trim();
    if (!name) return fakeFail(400, 'identity_name_empty', 'a name is required');
    if (identities.some((i) => i.name === name)) {
      return fakeFail(409, 'identity_name_taken', 'that name is taken');
    }
    const made: FakeOrgIdentity = { id: `i-${org.slug}-${identities.length + 1}`, name };
    identities.push(made);
    return fakeJson(201, { ...identityRow(org, made), clientSecret: `secret-${made.id}` });
  }
  const one = /^\/identities\/([^/]+)(\/rotate)?$/.exec(rest);
  if (!one) return null;
  const identity = identities.find((i) => i.id === decodeURIComponent(one[1]!));
  if (!identity) return fakeFail(404, 'identity_not_found', 'no such identity');
  if (one[2] && method === 'POST') {
    if (!allowed('edit')) return denied('identity', 'edit');
    return fakeJson(200, { ...identityRow(org, identity), clientSecret: `rotated-${identity.id}` });
  }
  if (method === 'PATCH') {
    if (!allowed('edit')) return denied('identity', 'edit');
    if (body?.name !== undefined) identity.name = String(body.name);
    return fakeJson(200, identityRow(org, identity));
  }
  if (method === 'DELETE') {
    if (!allowed('delete')) return denied('identity', 'delete');
    org.identities = identities.filter((i) => i !== identity);
    return fakeJson(204);
  }
  return null;
}

const groupRowOf = (org: FakeOrganization, g: FakeOrgGroup): Group => ({
  id: g.id,
  name: g.name,
  slug: g.slug,
  description: g.description ?? '',
  instanceRole: null,
  canCreateProjects: false,
  source: 'local',
  memberCount: g.members?.length ?? 0,
  organization: { id: org.id, slug: org.slug, name: org.name },
  createdAt: now,
  updatedAt: now,
});

/** One member of an organization's group: one of its people, or one of its identities. */
function groupMemberOf(org: FakeOrganization, id: string): GroupMember | null {
  const person = org.users?.find((u) => u.id === id);
  if (person) {
    const row = orgUserRow(org, person);
    return {
      id: `user:${id}`,
      user: { id, email: row.email, name: row.name, photoUrl: null, status: row.status },
      identity: null,
      createdAt: now,
    };
  }
  const identity = org.identities?.find((i) => i.id === id);
  if (identity) {
    return {
      id: `identity:${id}`,
      user: null,
      identity: { id, name: identity.name },
      createdAt: now,
    };
  }
  return null;
}

/** `/organizations/{org}/groups…`: the groups it owns and their members. */
function handleGroups(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const groups = (org.groups ??= []);
  const allowed = (verb: string) => may('groups', verb) || isInstanceAdmin(orgs);
  if (rest === '/groups' && method === 'GET') {
    if (!allowed('read')) return denied('groups', 'read');
    return fakePaged(
      orgs.api,
      q,
      'groups',
      groups.map((g) => groupRowOf(org, g)),
      (row) => row.slug,
    );
  }
  if (rest === '/groups' && method === 'POST') {
    if (!allowed('create')) return denied('groups', 'create');
    const refused = needLicense(orgs);
    if (refused) return refused;
    if (body?.instanceRole) return fakeFail(400, 'principal_out_of_scope', 'no instance role');
    const slug = String(body?.slug ?? '');
    if (groups.some((g) => g.slug === slug)) {
      return fakeFail(409, 'group_slug_taken', 'that slug is taken');
    }
    const made: FakeOrgGroup = {
      id: `g-${org.slug}-${groups.length + 1}`,
      slug,
      name: String(body?.name ?? slug),
      description: String(body?.description ?? ''),
      members: [],
    };
    groups.push(made);
    return fakeJson(201, groupRowOf(org, made));
  }
  const one = /^\/groups\/([^/]+)(\/members(?:\/([^/]+))?)?$/.exec(rest);
  if (!one) return null;
  const group = groups.find((g) => g.id === decodeURIComponent(one[1]!));
  if (!group) return fakeFail(404, 'group_not_found', 'no such group');
  if (!one[2]) {
    if (method === 'GET') {
      if (!allowed('read')) return denied('groups', 'read');
      return fakeJson(200, { ...groupRowOf(org, group), projects: [] });
    }
    if (method === 'PATCH') {
      if (!allowed('edit')) return denied('groups', 'edit');
      if (body?.name !== undefined) group.name = String(body.name);
      if (body?.slug !== undefined) group.slug = String(body.slug);
      if (body?.description !== undefined) group.description = String(body.description);
      return fakeJson(200, groupRowOf(org, group));
    }
    if (method === 'DELETE') {
      if (!allowed('delete')) return denied('groups', 'delete');
      org.groups = groups.filter((g) => g !== group);
      return fakeJson(204);
    }
    return null;
  }
  const members = (group.members ??= []);
  if (!one[3] && method === 'GET') {
    if (!allowed('read')) return denied('groups', 'read');
    const rows = members
      .map((id) => groupMemberOf(org, id))
      .filter((row): row is GroupMember => row !== null)
      .filter((row) => fakeMatches(q.get('search'), row.user?.name, row.identity?.name));
    return fakePaged(orgs.api, q, 'members', rows, (row) => row.id);
  }
  if (!one[3] && method === 'POST') {
    if (!allowed('edit')) return denied('groups', 'edit');
    const id = String(body?.subject?.id ?? '');
    const row = groupMemberOf(org, id);
    // Only the organization's own principals and its members from outside.
    if (!row) return fakeFail(400, 'principal_out_of_scope', "not this organization's");
    if (members.includes(id)) return fakeFail(409, 'group_member_exists', 'already a member');
    members.push(id);
    return fakeJson(201, row);
  }
  if (one[3] && method === 'DELETE') {
    if (!allowed('edit')) return denied('groups', 'edit');
    const id = decodeURIComponent(one[3]).replace(/^(user|identity):/, '');
    group.members = members.filter((m) => m !== id);
    return fakeJson(204);
  }
  return null;
}

/** When a temporary range (`4h`, `7d`) runs out, from now. */
function endOf(range: unknown): string | undefined {
  const match = /^(\d+)([mhd])$/.exec(String(range ?? ''));
  if (!match) return undefined;
  const minutes = Number(match[1]) * { m: 1, h: 60, d: 1440 }[match[2] as 'm' | 'h' | 'd'];
  return new Date(Date.now() + minutes * 60_000).toISOString();
}

const isOver = (endsAt?: string) => endsAt !== undefined && Date.parse(endsAt) <= Date.now();

/** One assignment as the server answers it, a custom role by its id and slug. */
function assignmentRow(
  org: FakeOrganization,
  a: FakeOrgAssignment,
  membershipId: string,
  index: number,
): RoleAssignment {
  const custom = org.roleList?.find((r) => r.slug === a.role);
  return {
    id: `${membershipId}-${a.role}-${index}`,
    role: custom ? 'custom' : a.role,
    customRoleId: custom ? `r-${custom.slug}` : null,
    customRoleSlug: custom ? custom.slug : null,
    isTemporary: a.endsAt !== undefined,
    temporaryMode: a.endsAt !== undefined ? 'relative' : '',
    temporaryRange: a.endsAt !== undefined ? '4h' : '',
    temporaryAccessStartTime: a.endsAt !== undefined ? now : null,
    temporaryAccessEndTime: a.endsAt ?? null,
    expired: isOver(a.endsAt),
  };
}

/** A write's role assignments, as the fake keeps them. */
function assignmentsOf(org: FakeOrganization, sent: unknown): FakeOrgAssignment[] {
  return (Array.isArray(sent) ? sent : []).map((r: Record<string, unknown>) => {
    const slug =
      r.role === 'custom'
        ? (org.roleList?.find((x) => `r-${x.slug}` === r.customRoleId)?.slug ?? 'custom')
        : String(r.role);
    const endsAt = endOf(r.temporaryRange);
    return endsAt ? { role: slug, endsAt } : { role: slug };
  });
}

/** Who a membership belongs to, as the organization knows them; null for a stranger. */
function subjectOf(org: FakeOrganization, type: string, id: string) {
  if (type === 'user') {
    const u = org.users?.find((x) => x.id === id);
    if (!u) return null;
    const row = orgUserRow(org, u);
    return {
      user: { id, email: row.email, name: row.name, photoUrl: null, status: row.status },
      identity: null,
      group: null,
      name: row.name,
      external: !!u.external,
    };
  }
  if (type === 'identity') {
    const i = org.identities?.find((x) => x.id === id);
    if (!i) return null;
    return {
      user: null,
      identity: { id, name: i.name },
      group: null,
      name: i.name,
      external: false,
    };
  }
  const g = org.groups?.find((x) => x.id === id);
  if (!g) return null;
  return {
    user: null,
    identity: null,
    group: { id, slug: g.slug, name: g.name, memberCount: g.members?.length ?? 0 },
    name: g.name,
    external: false,
  };
}

function membershipRowOf(org: FakeOrganization, mem: FakeOrgMembership): Membership {
  const who = subjectOf(org, mem.type, mem.subjectId)!;
  return {
    id: mem.id,
    subject: { type: mem.type, id: mem.subjectId },
    user: who.user,
    identity: who.identity,
    group: who.group,
    roles: mem.roles.map((a, i) => assignmentRow(org, a, mem.id, i)),
    privilegeCount: mem.privileges?.length ?? 0,
    viaGroups: [],
    scope: 'organization',
    organization: { id: org.id, slug: org.slug, name: org.name },
    inherited: false,
    external: mem.external ?? who.external,
    projectRoles: (mem.projectRoles ?? []).map((a, i) => assignmentRow(org, a, `${mem.id}-p`, i)),
    createdAt: now,
  };
}

/** Whether removing `without` from the memberships leaves no standing admin held by a person or a group with someone in it. */
function leavesNoAdmin(
  org: FakeOrganization,
  without: FakeOrgMembership,
  roles: FakeOrgAssignment[],
) {
  const standing = (mem: FakeOrgMembership, held: FakeOrgAssignment[]) =>
    mem.type !== 'identity' &&
    (mem.type !== 'group' ||
      (org.groups?.find((g) => g.id === mem.subjectId)?.members?.length ?? 0) > 0) &&
    held.some((a) => a.role === 'admin' && a.endsAt === undefined);
  const before = (org.memberships ?? []).filter((mem) => standing(mem, mem.roles));
  if (!before.includes(without)) return false;
  return before.length === 1 && !standing(without, roles);
}

/** `/organizations/{org}/memberships…` and their privileges, and the explainer. */
function handleMemberships(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const memberships = (org.memberships ??= []);
  const subjectFor = (type: string) =>
    type === 'user' ? 'member' : type === 'identity' ? 'identity' : 'groups';
  // Memberships need a membership: an instance admin joins first.
  if ((org.roles ?? []).length === 0 && /^\/(memberships|permissions:check)/.test(rest)) {
    return denied('member', 'read');
  }
  if (rest === '/memberships' && method === 'GET') {
    const type = q.get('type');
    const role = q.get('role');
    const external = q.get('external');
    const order = ['user', 'identity', 'group'];
    const rows = memberships
      .filter((mem) => !type || mem.type === type)
      .filter((mem) => may(subjectFor(mem.type), 'read'))
      .filter((mem) => !role || mem.roles.some((a) => a.role === role))
      .map((mem) => membershipRowOf(org, mem))
      .filter((row) => !external || String(row.external) === external)
      .filter((row) =>
        fakeMatches(
          q.get('search'),
          row.user?.name,
          row.user?.email,
          row.identity?.name,
          row.group?.name,
        ),
      );
    return fakePaged(
      orgs.api,
      q,
      'memberships',
      rows,
      (row) => `${order.indexOf(row.subject.type)}:${row.id}`,
    );
  }
  if (rest === '/memberships' && method === 'POST') {
    const type = String(body?.subject?.type ?? '');
    if (!may(subjectFor(type), 'create') || !may(subjectFor(type), 'grant-privileges')) {
      return denied(subjectFor(type), 'create');
    }
    const refused = needLicense(orgs);
    if (refused) return refused;
    const id = String(body?.subject?.id ?? '');
    const who = subjectOf(org, type, id);
    if (!who) return fakeFail(400, 'principal_out_of_scope', "not this organization's");
    if (memberships.some((mem) => mem.type === type && mem.subjectId === id)) {
      return fakeFail(409, 'membership_exists', 'already a member');
    }
    const made: FakeOrgMembership = {
      id: `om-${memberships.length + 1}`,
      type: type as FakeOrgMembership['type'],
      subjectId: id,
      roles: assignmentsOf(org, body?.roles),
      projectRoles: assignmentsOf(org, body?.projectRoles),
    };
    memberships.push(made);
    return fakeJson(201, membershipRowOf(org, made));
  }
  if (rest === '/permissions:check' && method === 'POST') {
    const mem = memberships.find(
      (x) => x.type === body?.subject?.type && x.subjectId === body?.subject?.id,
    );
    const on = String(body?.on ?? '');
    const action = String(body?.action ?? '');
    const matched = (mem?.roles ?? [])
      .filter((a) => !isOver(a.endsAt))
      .flatMap((a) =>
        (orgRoleDocuments[a.role as OrgRole] ?? []).map((rule, ruleIndex) => ({
          a,
          rule,
          ruleIndex,
        })),
      )
      .filter(
        ({ rule }) =>
          rule.subject === on &&
          (Array.isArray(rule.action) ? rule.action : [rule.action]).includes(action),
      )
      .map(({ a, rule, ruleIndex }) => ({
        effect: rule.inverted ? 'forbid' : 'allow',
        source: 'role',
        slug: a.role,
        via: 'direct',
        ruleIndex,
        rule,
      }));
    const forbidden = matched.some((x) => x.effect === 'forbid');
    return fakeJson(200, {
      allowed: matched.length > 0 && !forbidden,
      reason: forbidden ? 'forbidden' : matched.length > 0 ? 'allowed' : 'no_rule',
      matched,
    });
  }
  const one = /^\/memberships\/([^/]+)(\/privileges(?:\/([^/]+))?)?$/.exec(rest);
  if (!one) return null;
  const mem = memberships.find((x) => x.id === decodeURIComponent(one[1]!));
  if (!mem) return fakeFail(404, 'membership_not_found', 'no such membership');
  const subject = subjectFor(mem.type);
  if (one[2]) {
    const privileges = (mem.privileges ??= []);
    if (!one[3] && method === 'GET') {
      return fakeJson(200, { privileges });
    }
    if (!one[3] && method === 'POST') {
      if (!may(subject, 'grant-privileges')) return denied(subject, 'grant-privileges');
      const refused = needLicense(orgs);
      if (refused) return refused;
      const made: Privilege = {
        id: `pv-${privileges.length + 1}`,
        slug: String(body?.slug ?? ''),
        permissions: body?.permissions ?? [],
        target: body?.target ?? 'scope',
        isTemporary: false,
        temporaryMode: '',
        temporaryRange: '',
        temporaryAccessStartTime: null,
        temporaryAccessEndTime: null,
        expired: false,
      };
      privileges.push(made);
      return fakeJson(201, made);
    }
    if (one[3] && method === 'DELETE') {
      mem.privileges = privileges.filter((x) => x.slug !== decodeURIComponent(one[3]!));
      return fakeJson(204);
    }
    return null;
  }
  if (method === 'GET') return fakeJson(200, membershipRowOf(org, mem));
  if (method === 'PATCH') {
    if (!may(subject, 'grant-privileges')) return denied(subject, 'grant-privileges');
    const roles = body?.roles !== undefined ? assignmentsOf(org, body.roles) : mem.roles;
    const projectRoles =
      body?.projectRoles !== undefined
        ? assignmentsOf(org, body.projectRoles)
        : (mem.projectRoles ?? []);
    const added =
      roles.some((a) => !mem.roles.some((b) => b.role === a.role)) ||
      projectRoles.some((a) => !(mem.projectRoles ?? []).some((b) => b.role === a.role));
    if (added) {
      const refused = needLicense(orgs);
      if (refused) return refused;
    }
    if (leavesNoAdmin(org, mem, roles)) {
      return fakeFail(409, 'last_admin', 'the organization needs an admin');
    }
    mem.roles = roles;
    mem.projectRoles = projectRoles;
    return fakeJson(200, membershipRowOf(org, mem));
  }
  if (method === 'DELETE') {
    if (!may(subject, 'delete')) return denied(subject, 'delete');
    if (leavesNoAdmin(org, mem, [])) {
      return fakeFail(409, 'last_admin', 'the organization needs an admin');
    }
    const person = mem.type === 'user' ? org.users?.find((u) => u.id === mem.subjectId) : null;
    if (person && !person.external) {
      return fakeFail(400, 'principal_out_of_scope', 'a home membership stays');
    }
    org.memberships = memberships.filter((x) => x !== mem);
    return fakeJson(204);
  }
  return null;
}

/** The organization's roles: its three built-ins, then the custom roles it defines for its projects. */
function orgRolesOf(org: FakeOrganization): Role[] {
  const builtIns = (['admin', 'member', 'no-access'] as const).map((slug): Role => ({
    id: null,
    slug,
    name: slug === 'no-access' ? 'No access' : slug[0]!.toUpperCase() + slug.slice(1),
    description: '',
    builtIn: true,
    permissions: orgRoleDocuments[slug],
    assignedCount: 0,
    hidden: false,
    hiddenBy: null,
    scope: 'organization',
    organization: null,
    createdAt: now,
    updatedAt: now,
  }));
  const custom = (org.roleList ?? [])
    .slice()
    .sort((a, b) => (a.slug < b.slug ? -1 : 1))
    .map((r): Role => ({
      id: `r-${r.slug}`,
      slug: r.slug,
      name: r.name ?? r.slug,
      description: r.description ?? '',
      builtIn: false,
      permissions: r.permissions ?? [],
      assignedCount: (org.memberships ?? []).filter((mem) =>
        (mem.projectRoles ?? []).some((a) => a.role === r.slug),
      ).length,
      hidden: false,
      hiddenBy: null,
      scope: 'project',
      organization: { id: org.id, slug: org.slug, name: org.name },
      createdAt: now,
      updatedAt: now,
    }));
  return [...builtIns, ...custom];
}

/** `/organizations/{org}/roles…`. */
function handleRoles(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const list = (org.roleList ??= []);
  if (rest === '/roles' && method === 'GET') {
    if (!may('role', 'read')) return denied('role', 'read');
    const rows = orgRolesOf(org).filter((r) => fakeMatches(q.get('search'), r.name, r.slug));
    return fakePaged(orgs.api, q, 'roles', rows, (_row, index) => String(index).padStart(6, '0'));
  }
  if (rest === '/roles' && method === 'POST') {
    if (!may('role', 'create')) return denied('role', 'create');
    const refused = needLicense(orgs);
    if (refused) return refused;
    const slug = String(body?.slug ?? '');
    if (['admin', 'member', 'viewer', 'no-access'].includes(slug)) {
      return fakeFail(400, 'role_slug_reserved', 'reserved');
    }
    if (list.some((r) => r.slug === slug)) return fakeFail(409, 'role_slug_taken', 'taken');
    list.push({
      slug,
      name: String(body?.name ?? slug),
      description: String(body?.description ?? ''),
      permissions: body?.permissions ?? [],
    });
    return fakeJson(
      201,
      orgRolesOf(org).find((r) => r.slug === slug),
    );
  }
  const one = /^\/roles\/([^/]+)$/.exec(rest);
  if (!one) return null;
  const slug = decodeURIComponent(one[1]!);
  const role = orgRolesOf(org).find((r) => r.slug === slug);
  if (!role) return fakeFail(404, 'role_not_found', 'no such role');
  if (method === 'GET') {
    if (!may('role', 'read')) return denied('role', 'read');
    return fakeJson(200, role);
  }
  if (role.builtIn) return fakeFail(400, 'field_not_supported', 'built-in', { field: 'hidden' });
  const stored = list.find((r) => r.slug === slug)!;
  if (method === 'PATCH') {
    if (!may('role', 'edit')) return denied('role', 'edit');
    const refused = needLicense(orgs);
    if (refused) return refused;
    if (body?.name !== undefined) stored.name = String(body.name);
    if (body?.slug !== undefined) stored.slug = String(body.slug);
    if (body?.description !== undefined) stored.description = String(body.description);
    if (body?.permissions !== undefined) stored.permissions = body.permissions;
    return fakeJson(
      200,
      orgRolesOf(org).find((r) => r.slug === stored.slug),
    );
  }
  if (method === 'DELETE') {
    if (!may('role', 'delete')) return denied('role', 'delete');
    if (role.assignedCount > 0) {
      return fakeFail(409, 'role_in_use', 'in use', { count: role.assignedCount });
    }
    org.roleList = list.filter((r) => r !== stored);
    return fakeJson(204);
  }
  return null;
}

const instanceLimits = {
  sessionIdleTimeout: 43_200,
  sessionMaxLifetime: 2_592_000,
  identityTokenTtl: 3600,
  identityTokenTtlMin: 300,
};

function policyOf(org: FakeOrganization): OrganizationPolicy {
  return {
    requireMfa: 'off',
    sessionIdleTimeout: null,
    sessionMaxLifetime: null,
    identityTokenTtl: null,
    allowExternalMembers: true,
    hiddenRoles: [],
    externalMemberCount: (org.memberships ?? []).filter(
      (mem) => subjectOf(org, mem.type, mem.subjectId)?.external,
    ).length,
    instanceLimits,
    updatedAt: now,
    ...org.policy,
  };
}

const guardrailRow = (g: FakeGuardrail, index: number): Guardrail => ({
  id: `gr-${index}-${g.slug}`,
  slug: g.slug,
  name: g.name ?? g.slug,
  description: g.description ?? '',
  appliesTo: g.appliesTo ?? 'all',
  permissions: g.permissions ?? [],
  createdBy: null,
  createdAt: now,
  updatedAt: now,
});

/** A document a guardrail may hold: every rule a forbid. */
function allowingRule(permissions: unknown): Response | null {
  const rules = Array.isArray(permissions) ? (permissions as Rule[]) : [];
  const index = rules.findIndex((rule) => rule.inverted !== true);
  return index >= 0
    ? fakeFail(400, 'guardrail_allows', 'a guardrail only forbids', { index })
    : null;
}

/** `/organizations/{org}/policy` and its guardrails. */
function handlePolicy(
  orgs: FakeOrganizations,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  if (!rest.startsWith('/policy') && !rest.startsWith('/guardrails')) return null;
  if ((org.roles ?? []).length === 0 || !may('policy', 'read')) return denied('policy', 'read');
  if (rest === '/policy' && method === 'GET') return fakeJson(200, policyOf(org));
  if (rest === '/policy' && method === 'PATCH') {
    if (!may('policy', 'edit')) return denied('policy', 'edit');
    const refused = needLicense(orgs);
    if (refused) return refused;
    const caps = [
      ['sessionIdleTimeout', instanceLimits.sessionIdleTimeout, 300],
      ['sessionMaxLifetime', instanceLimits.sessionMaxLifetime, 300],
      ['identityTokenTtl', instanceLimits.identityTokenTtl, instanceLimits.identityTokenTtlMin],
    ] as const;
    for (const [setting, max, min] of caps) {
      const value = body?.[setting];
      if (typeof value !== 'number') continue;
      if (value > max) {
        return fakeFail(400, 'policy_exceeds_instance', 'longer than the instance', {
          setting,
          max,
        });
      }
      if (value < min) return fakeFail(400, 'setting_invalid', 'too short', { setting });
    }
    if (Array.isArray(body?.hiddenRoles) && body.hiddenRoles.includes('admin')) {
      return fakeFail(400, 'role_cannot_be_hidden', 'admin is always offered');
    }
    // Turning two-step on from a session that took no second step, when it
    // would bind the caller, would shut them out: refused.
    const methods = orgs.api.account.sessions.find((x) => x.current)?.authMethods ?? ['pwd'];
    const passwordOnly = !methods.some((x) => x !== 'pwd');
    const binds =
      body?.requireMfa === 'everyone' ||
      (body?.requireMfa === 'admins' && (org.roles ?? []).includes('admin'));
    if (passwordOnly && binds) {
      return fakeFail(403, 'mfa_required_by_organization', 'sign in with a second step', {
        organizationId: org.id,
        organizationSlug: org.slug,
        organizationName: org.name,
      });
    }
    const next: Partial<OrganizationPolicy> = { ...org.policy };
    for (const key of [
      'requireMfa',
      'sessionIdleTimeout',
      'sessionMaxLifetime',
      'identityTokenTtl',
      'allowExternalMembers',
      'hiddenRoles',
    ] as const) {
      if (body?.[key] !== undefined) (next as Record<string, unknown>)[key] = body[key];
    }
    org.policy = next;
    return fakeJson(200, policyOf(org));
  }
  const guardrails = (org.guardrails ??= []);
  if (rest === '/guardrails' && method === 'GET') {
    const rows = guardrails
      .map(guardrailRow)
      .filter((row) => fakeMatches(q.get('search'), row.name, row.slug));
    return fakePaged(orgs.api, q, 'guardrails', rows, (row) => row.slug);
  }
  if (rest === '/guardrails' && method === 'POST') {
    if (!may('policy', 'edit')) return denied('policy', 'edit');
    const refused = needLicense(orgs) ?? allowingRule(body?.permissions);
    if (refused) return refused;
    const slug = String(body?.slug ?? '');
    if (guardrails.some((g) => g.slug === slug)) {
      return fakeFail(409, 'role_slug_taken', 'that slug is taken');
    }
    const made: FakeGuardrail = {
      slug,
      name: String(body?.name ?? slug),
      appliesTo: body?.appliesTo ?? 'all',
      permissions: body?.permissions ?? [],
    };
    guardrails.push(made);
    return fakeJson(201, guardrailRow(made, guardrails.length - 1));
  }
  const one = /^\/guardrails\/([^/]+)$/.exec(rest);
  if (!one) return null;
  const index = guardrails.findIndex((g) => g.slug === decodeURIComponent(one[1]!));
  const guardrail = guardrails[index];
  if (!guardrail) return fakeFail(404, 'route_not_found', 'no such guardrail');
  if (method === 'GET') return fakeJson(200, guardrailRow(guardrail, index));
  if (method === 'PATCH') {
    if (!may('policy', 'edit')) return denied('policy', 'edit');
    const refused = needLicense(orgs) ?? allowingRule(body?.permissions ?? []);
    if (refused) return refused;
    for (const key of ['slug', 'name', 'description', 'appliesTo', 'permissions'] as const) {
      if (body?.[key] !== undefined)
        (guardrail as unknown as Record<string, unknown>)[key] = body[key];
    }
    return fakeJson(200, guardrailRow(guardrail, index));
  }
  if (method === 'DELETE') {
    if (!may('policy', 'edit')) return denied('policy', 'edit');
    org.guardrails = guardrails.filter((g) => g !== guardrail);
    return fakeJson(204);
  }
  return null;
}
