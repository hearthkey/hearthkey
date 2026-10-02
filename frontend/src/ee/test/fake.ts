/**
 * The enterprise routes on top of the open fake API (`src/test/harness`):
 * the licence and the organizations. `fakeEnterprise(api, options)` wraps the
 * fake's `fetch`, so every call is still recorded in `api.calls`, `api.fails`
 * still refuses one, and anything the open fake answers is answered there; a
 * route it does not know is answered here. `/status` and `/auth/me` gain the
 * licence's features and the caller's organizations.
 */
import type {
  Group,
  GroupMember,
  Identity,
  OrganizationStanding,
  Privilege,
  Project,
  Rule,
  UserRef,
  UserStatus,
} from '@/lib/api';
import { fakeFail, fakeJson, fakeMatches, fakePaged } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import type {
  GuardrailAppliesTo,
  License,
  LicenseBanner,
  LicenseState,
  Organization,
  OrganizationPolicy,
  OrganizationUser,
  OrgRole,
} from '@/ee/api';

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

export interface FakeEnterpriseOptions {
  license?: Partial<License>;
  organizations?: FakeOrganization[];
  /** `/auth/me`'s `canCreateOrganizations`; left out, an instance admin with the feature. */
  canCreateOrganizations?: boolean;
}

export interface FakeEnterprise {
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

export function fakeEnterprise(api: FakeApi, options: FakeEnterpriseOptions = {}): FakeEnterprise {
  const ent: FakeEnterprise = {
    api,
    license: { ...licensedLicense(), ...options.license },
    organizations: options.organizations ?? [],
    canCreateOrganizations: options.canCreateOrganizations,
  };
  // Which organization owns a project is the open fake's own fact
  // (`FakeProject.organization`), which its project routes already honour.
  for (const o of ent.organizations) {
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
    if (api.session) api.session.organizations = standingsOf(ent);
    // Moving a project into an organization is growth, which the open fake
    // does not know a licence refuses.
    if (
      /^\/projects\/[^/:]+$/.test(path) &&
      method === 'PATCH' &&
      sent.organizationId &&
      !enabled(ent.license.state)
    ) {
      api.calls.push({ method, path: url.pathname, query: url.searchParams, body: sent });
      return needLicense(ent)!;
    }
    const response = await open(input, init);
    if (path === '/status' && response.ok) {
      const status = (await response.json()) as Record<string, unknown>;
      return fakeJson(200, {
        ...status,
        licensed: enabled(ent.license.state),
        features: { organizations: enabled(ent.license.state) },
      });
    }
    if (path === '/auth/me' && response.ok) {
      const me = (await response.json()) as Record<string, unknown>;
      return fakeJson(200, {
        ...me,
        organizations: standingsOf(ent),
        canCreateOrganizations:
          ent.canCreateOrganizations ?? (me.instanceRole === 'admin' && enabled(ent.license.state)),
      });
    }
    // A project made in an organization: the open fake makes it, and this
    // one places it.
    if (path === '/projects' && method === 'POST' && response.ok && sent.organizationId) {
      const created = (await response.clone().json()) as { slug: string };
      const owner = ent.organizations.find((o) => o.id === sent.organizationId);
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
    return handle(ent, method, path, url.searchParams, body) ?? response;
  };
  return ent;
}

/** The caller's standing in every organization they hold a membership in. */
const standingsOf = (ent: FakeEnterprise) =>
  ent.organizations.filter((o) => !o.deleted && (o.roles ?? []).length > 0).map(standingRow);

/** The open fake's projects an organization owns. */
const projectsOf = (ent: FakeEnterprise, o: FakeOrganization) =>
  ent.api.projects.filter((p) => p.organization?.id === o.id);

/** What the caller may do at an organization, as the server would resolve it. */
function allows(o: FakeOrganization, subject: string, action: string) {
  return rulesOf(o).some(
    (r) =>
      !r.inverted &&
      r.subject === subject &&
      (Array.isArray(r.action) ? r.action : [r.action]).includes(action),
  );
}

const isInstanceAdmin = (ent: FakeEnterprise) => ent.api.session?.instanceRole === 'admin';

const needLicense = (ent: FakeEnterprise) =>
  enabled(ent.license.state)
    ? null
    : fakeFail(403, 'license_required', 'an enterprise licence is required', {
        feature: 'organizations',
      });

function handle(
  ent: FakeEnterprise,
  method: string,
  path: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- request bodies are read field by field, as the server does
): Response | null {
  if (!ent.api.session) return fakeFail(401, 'unauthorized', 'a session is required');

  if (path === '/instance/license') {
    if (!isInstanceAdmin(ent)) return fakeFail(403, 'permission_denied', 'instance admins only');
    if (method === 'GET') return fakeJson(200, ent.license);
    if (ent.license.keyFromEnvironment) {
      return fakeFail(409, 'license_read_only', 'the key comes from the environment');
    }
    if (method === 'PUT') {
      const key = String(body?.key ?? '');
      if (!key.startsWith('hk_lic_')) return fakeFail(400, 'license_invalid', 'invalid key');
      ent.license = licensedLicense();
      return fakeJson(200, ent.license);
    }
    if (method === 'DELETE') {
      const hadOrganizations = ent.organizations.some((o) => !o.deleted);
      ent.license = {
        ...communityLicense(),
        state: hadOrganizations ? 'lapsed' : 'community',
      };
      return fakeJson(204);
    }
  }
  if (path === '/instance/license:check-in' && method === 'POST') {
    if (!isInstanceAdmin(ent)) return fakeFail(403, 'permission_denied', 'instance admins only');
    // No key: a community server, and nothing is contacted.
    if (ent.license.state === 'community') return fakeJson(200, ent.license);
    ent.license = {
      ...ent.license,
      lastCheckIn: {
        at: now,
        outcome: 'ok',
        counts: {
          organizations: ent.organizations.filter((o) => !o.deleted).length,
          activePeople: 12,
          identities: 3,
        },
      },
    };
    return fakeJson(200, ent.license);
  }

  if (path === '/organizations' && method === 'GET') {
    const all = q.get('all') === 'true' && isInstanceAdmin(ent);
    const rows = ent.organizations
      .filter((o) => (all ? true : !o.deleted && (o.roles ?? []).length > 0))
      .filter((o) => fakeMatches(q.get('search'), o.name, o.slug))
      .map((o) => orgRow(o, all, projectsOf(ent, o).length));
    return fakePaged(ent.api, q, 'organizations', rows, (row) => row.slug, {
      license: bannerOf(ent.license),
    });
  }
  if (path === '/organizations' && method === 'POST') {
    const refused = needLicense(ent);
    if (refused) return refused;
    if (!isInstanceAdmin(ent) && !ent.canCreateOrganizations) {
      return fakeFail(403, 'permission_denied', 'organization: create needed', {
        subject: 'organization',
        action: 'create',
      });
    }
    const name = String(body?.name ?? '').trim();
    if (!name) return fakeFail(400, 'name_empty', 'name is empty');
    const slug = String(body?.slug ?? '') || name.toLowerCase().replace(/[^a-z0-9]+/g, '-');
    if (ent.organizations.some((o) => o.slug === slug && !o.deleted)) {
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
    ent.organizations.push(created);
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
  const org = ent.organizations.find((o) => o.slug === ref || o.id === ref);
  const visible = org && (isInstanceAdmin(ent) || (!org.deleted && (org.roles ?? []).length > 0));
  if (!org || !visible) return fakeFail(404, 'organization_not_found', 'no such organization');
  return handleOrganization(ent, org, method, action, rest, q, body);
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
  ent: FakeEnterprise,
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
    if (!isInstanceAdmin(ent)) return denied('organization', 'join');
    org.roles = ['admin'];
    return fakeJson(204);
  }
  if (action === ':leave' && method === 'POST') {
    if (org.owner) return fakeFail(400, 'principal_out_of_scope', 'an owned user cannot leave');
    org.roles = [];
    return fakeJson(204);
  }
  if (action === ':restore' && method === 'POST') {
    if (!isInstanceAdmin(ent)) return denied('organization', 'restore');
    org.deleted = false;
    if (body?.slug) org.slug = String(body.slug);
    return fakeJson(200, orgRow(org, false, projectsOf(ent, org).length));
  }
  if (action === ':purge' && method === 'POST') {
    if (!isInstanceAdmin(ent)) return denied('organization', 'purge');
    if (q.get('confirm') !== org.slug) {
      return fakeFail(400, 'confirmation_mismatch', 'type the slug');
    }
    ent.organizations = ent.organizations.filter((o) => o !== org);
    return fakeJson(204);
  }
  if (action) return null;

  if (rest === '') {
    if (method === 'GET') return fakeJson(200, orgRow(org, false, projectsOf(ent, org).length));
    if (method === 'PATCH') {
      if (!may('organization', 'edit')) return denied('organization', 'edit');
      if (body?.slug && ent.organizations.some((o) => o !== org && o.slug === body.slug)) {
        return fakeFail(409, 'organization_slug_taken', 'slug taken');
      }
      Object.assign(org, {
        ...(body?.name !== undefined ? { name: String(body.name) } : {}),
        ...(body?.slug !== undefined ? { slug: String(body.slug) } : {}),
        ...(body?.description !== undefined ? { description: String(body.description) } : {}),
      });
      return fakeJson(200, orgRow(org, false, projectsOf(ent, org).length));
    }
    if (method === 'DELETE') {
      if (!may('organization', 'delete') && !isInstanceAdmin(ent)) {
        return denied('organization', 'delete');
      }
      if (q.get('confirm') !== org.slug) {
        return fakeFail(400, 'confirmation_mismatch', 'type the slug');
      }
      const counts = orgRow(org, false, projectsOf(ent, org).length).counts;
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
    const rows = projectsOf(ent, org)
      .filter((p) => fakeMatches(q.get('search'), p.name, p.slug))
      .map((p) => projectOf(ent, p.slug));
    return fakePaged(ent.api, q, 'projects', rows, (row) => row.slug);
  }
  const scoped = [handlePeople, handleIdentities, handleGroups];
  for (const handler of scoped) {
    const answer = handler(ent, org, method, rest, q, body, may, denied);
    if (answer) return answer;
  }
  return null;
}

/** The open fake's own answer for one project, as `GET /organizations/{org}/projects` lists it. */
function projectOf(ent: FakeEnterprise, slug: string): Project {
  const p = ent.api.projects.find((x) => x.slug === slug)!;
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
  ent: FakeEnterprise,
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
  const allowed = (verb: string) => may('member', verb) || isInstanceAdmin(ent);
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
    return fakePaged(ent.api, q, 'users', rows, (row) => `${row.external ? 1 : 0}:${row.name}`);
  }
  if (rest === '/users' && method === 'POST') {
    if (!allowed('create')) return denied('member', 'create');
    const refused = needLicense(ent);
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
      mailSent: body?.sendMail === true && ent.api.account.mailConfigured,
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
        mailSent: body?.sendMail === true && ent.api.account.mailConfigured,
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

const identityRow = (i: FakeOrgIdentity): Identity => ({
  id: i.id,
  name: i.name,
  clientId: i.clientId ?? `client-${i.id}`,
  lastLoginAt: i.lastLoginAt ?? null,
  createdAt: now,
  updatedAt: now,
});

/** `/organizations/{org}/identities…`: the identities it owns. */
function handleIdentities(
  ent: FakeEnterprise,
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
    may('identity', verb) || isInstanceAdmin(ent) || standingRow(org).canCreateIdentities;
  if (rest === '/identities' && method === 'GET') {
    if (!allowed('read')) return denied('identity', 'read');
    const rows = identities.filter((i) => fakeMatches(q.get('search'), i.name)).map(identityRow);
    return fakePaged(ent.api, q, 'identities', rows, (row) => row.name);
  }
  if (rest === '/identities' && method === 'POST') {
    if (!allowed('create')) return denied('identity', 'create');
    const refused = needLicense(ent);
    if (refused) return refused;
    const name = String(body?.name ?? '').trim();
    if (!name) return fakeFail(400, 'identity_name_empty', 'a name is required');
    if (identities.some((i) => i.name === name)) {
      return fakeFail(409, 'identity_name_taken', 'that name is taken');
    }
    const made: FakeOrgIdentity = { id: `i-${org.slug}-${identities.length + 1}`, name };
    identities.push(made);
    return fakeJson(201, { ...identityRow(made), clientSecret: `secret-${made.id}` });
  }
  const one = /^\/identities\/([^/]+)(\/rotate)?$/.exec(rest);
  if (!one) return null;
  const identity = identities.find((i) => i.id === decodeURIComponent(one[1]!));
  if (!identity) return fakeFail(404, 'identity_not_found', 'no such identity');
  if (one[2] && method === 'POST') {
    if (!allowed('edit')) return denied('identity', 'edit');
    return fakeJson(200, { ...identityRow(identity), clientSecret: `rotated-${identity.id}` });
  }
  if (method === 'PATCH') {
    if (!allowed('edit')) return denied('identity', 'edit');
    if (body?.name !== undefined) identity.name = String(body.name);
    return fakeJson(200, identityRow(identity));
  }
  if (method === 'DELETE') {
    if (!allowed('delete')) return denied('identity', 'delete');
    org.identities = identities.filter((i) => i !== identity);
    return fakeJson(204);
  }
  return null;
}

const groupRowOf = (g: FakeOrgGroup): Group => ({
  id: g.id,
  name: g.name,
  slug: g.slug,
  description: g.description ?? '',
  instanceRole: null,
  canCreateProjects: false,
  source: 'local',
  memberCount: g.members?.length ?? 0,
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
  ent: FakeEnterprise,
  org: FakeOrganization,
  method: string,
  rest: string,
  q: URLSearchParams,
  body: any, // eslint-disable-line @typescript-eslint/no-explicit-any -- as in handle
  may: (subject: string, verb: string) => boolean,
  denied: (subject: string, verb: string) => Response,
): Response | null {
  const groups = (org.groups ??= []);
  const allowed = (verb: string) => may('groups', verb) || isInstanceAdmin(ent);
  if (rest === '/groups' && method === 'GET') {
    if (!allowed('read')) return denied('groups', 'read');
    return fakePaged(ent.api, q, 'groups', groups.map(groupRowOf), (row) => row.slug);
  }
  if (rest === '/groups' && method === 'POST') {
    if (!allowed('create')) return denied('groups', 'create');
    const refused = needLicense(ent);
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
    return fakeJson(201, groupRowOf(made));
  }
  const one = /^\/groups\/([^/]+)(\/members(?:\/([^/]+))?)?$/.exec(rest);
  if (!one) return null;
  const group = groups.find((g) => g.id === decodeURIComponent(one[1]!));
  if (!group) return fakeFail(404, 'group_not_found', 'no such group');
  if (!one[2]) {
    if (method === 'GET') {
      if (!allowed('read')) return denied('groups', 'read');
      return fakeJson(200, { ...groupRowOf(group), projects: [] });
    }
    if (method === 'PATCH') {
      if (!allowed('edit')) return denied('groups', 'edit');
      if (body?.name !== undefined) group.name = String(body.name);
      if (body?.slug !== undefined) group.slug = String(body.slug);
      if (body?.description !== undefined) group.description = String(body.description);
      return fakeJson(200, groupRowOf(group));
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
    return fakePaged(ent.api, q, 'members', rows, (row) => row.id);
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
