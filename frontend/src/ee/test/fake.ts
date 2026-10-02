/**
 * The enterprise routes on top of the open fake API (`src/test/harness`):
 * the licence and the organizations. `fakeEnterprise(api, options)` wraps the
 * fake's `fetch`, so every call is still recorded in `api.calls`, `api.fails`
 * still refuses one, and anything the open fake answers is answered there; a
 * route it does not know is answered here. `/status` and `/auth/me` gain the
 * licence's features and the caller's organizations.
 */
import type { OrganizationStanding, Project, Rule, UserRef, UserStatus } from '@/lib/api';
import { fakeFail, fakeJson, fakeMatches, fakePaged } from '@/test/harness';
import type { FakeApi } from '@/test/harness';
import type {
  GuardrailAppliesTo,
  License,
  LicenseBanner,
  LicenseState,
  Organization,
  OrganizationPolicy,
  OrganizationPrivilege,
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
  privileges?: OrganizationPrivilege[];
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
  /** Slugs of the open fake's projects that it owns. */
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
  source: 'stored',
  instanceId: '7f0c2c1e-0000-4000-8000-000000000001',
  licenseId: 'lic_acme_2026',
  features: { organizations: true },
  subscriptionEndsAt: '2027-09-01T00:00:00.000Z',
  leaseIssuedAt: '2026-09-12T09:00:00.000Z',
  leaseValidUntil: '2026-09-19T09:00:00.000Z',
  graceEndsAt: null,
  lastCheckIn: {
    at: '2026-09-12T09:00:00.000Z',
    outcome: 'ok',
    errorCode: null,
    counts: { organizations: 1, activePeople: 12, identities: 3 },
  },
});

/** No key at all: a community server. */
export const communityLicense = (): License => ({
  state: 'community',
  source: 'none',
  instanceId: '7f0c2c1e-0000-4000-8000-000000000001',
  licenseId: null,
  features: { organizations: false },
  subscriptionEndsAt: null,
  leaseIssuedAt: null,
  leaseValidUntil: null,
  graceEndsAt: null,
  lastCheckIn: null,
});

const enabled = (state: LicenseState) => state === 'licensed' || state === 'grace';

const orgRow = (o: FakeOrganization, withAdmins: boolean): Organization => ({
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
    projects: o.projects?.length ?? 0,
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
  const open = api.fetch;
  api.fetch = async (input, init) => {
    const response = await open(input, init);
    const url = new URL(typeof input === 'string' ? input : (input as Request).url, 'http://ui');
    const path = url.pathname.replace(/^\/api\/v1/, '');
    const method = init?.method ?? 'GET';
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
        organizations: ent.organizations
          .filter((o) => !o.deleted && (o.roles ?? []).length > 0)
          .map(standingRow),
        canCreateOrganizations:
          ent.canCreateOrganizations ?? (me.instanceRole === 'admin' && enabled(ent.license.state)),
      });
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
    if (ent.license.source === 'environment') {
      return fakeFail(409, 'license_set_by_environment', 'the key comes from the environment');
    }
    if (method === 'PUT') {
      const key = String(body?.key ?? '');
      if (!key.startsWith('hk_lic_')) return fakeFail(400, 'license_invalid', 'invalid key');
      ent.license = { ...licensedLicense(), instanceId: ent.license.instanceId };
      return fakeJson(200, ent.license);
    }
    if (method === 'DELETE') {
      const hadOrganizations = ent.organizations.some((o) => !o.deleted);
      ent.license = {
        ...communityLicense(),
        instanceId: ent.license.instanceId,
        state: hadOrganizations ? 'lapsed' : 'community',
      };
      return fakeJson(204);
    }
  }
  if (path === '/instance/license:check-in' && method === 'POST') {
    if (!isInstanceAdmin(ent)) return fakeFail(403, 'permission_denied', 'instance admins only');
    ent.license = {
      ...ent.license,
      lastCheckIn: {
        at: now,
        outcome: 'ok',
        errorCode: null,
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
      .map((o) => orgRow(o, all));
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
    return fakeJson(201, { organization: orgRow(created, false), invite });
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
    return fakeJson(200, orgRow(org, false));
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
    if (method === 'GET') return fakeJson(200, orgRow(org, false));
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
      return fakeJson(200, orgRow(org, false));
    }
    if (method === 'DELETE') {
      if (!may('organization', 'delete') && !isInstanceAdmin(ent)) {
        return denied('organization', 'delete');
      }
      if (q.get('confirm') !== org.slug) {
        return fakeFail(400, 'confirmation_mismatch', 'type the slug');
      }
      const counts = orgRow(org, false).counts;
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
    const rows = ent.api.projects
      .filter((p) => org.projects?.includes(p.slug))
      .filter((p) => fakeMatches(q.get('search'), p.name, p.slug))
      .map((p) => projectOf(ent, p.slug));
    return fakePaged(ent.api, q, 'projects', rows, (row) => row.slug);
  }
  return null;
}

/** The organization that owns a project, as a project names it. */
const ownerOf = (ent: FakeEnterprise, slug: string) => {
  const o = ent.organizations.find((x) => x.projects?.includes(slug));
  return o ? { id: o.id, slug: o.slug, name: o.name } : null;
};

/** The open fake's own answer for one project, as `GET /organizations/{org}/projects` lists it. */
function projectOf(ent: FakeEnterprise, slug: string): Project {
  const p = ent.api.projects.find((x) => x.slug === slug)!;
  return {
    id: p.id,
    name: p.name,
    slug: p.slug,
    description: p.description,
    color: p.color ?? 'teal',
    organization: ownerOf(ent, slug),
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
