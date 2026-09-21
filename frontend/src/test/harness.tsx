/**
 * Test harness: a fake Hearthkey API behind `fetch`, and the real router
 * rendered at a path. Each test gets fresh state; nothing touches the network.
 */
import type { ReactElement } from 'react'
import { render } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider, createMemoryHistory, createRouter } from '@tanstack/react-router'
import { DirectionProvider } from '@base-ui/react/direction-provider'
import { vi } from 'vitest'
import { routeTree } from '@/routeTree.gen'
import { directionFor } from '@/lib/direction'
import { forgetSession } from '@/lib/guard'
import type { Rule } from '@/lib/can'
import type { AccountSession } from '@/lib/api'

export interface FakeSecret {
  key: string
  comment: string
  versions: string[]
  updatedAt: string
  /** Where it lives. Left out, a secret sits at the root of the first project's first environment. */
  project?: string
  env?: string
  path?: string
}

export interface FakeEnvironment {
  id: string
  name: string
  slug: string
}

export interface FakeProject {
  id: string
  name: string
  slug: string
  description: string
  environments: FakeEnvironment[]
  /** The caller's role slugs here. */
  roles: string[]
  viaGroups?: string[]
  /** The caller's rules here, when they differ from the ones every project gets. */
  permissions?: Rule[]
}

export interface FakeIdentity {
  id: string
  name: string
  clientId: string
  allowPatterns: string[]
  lastLoginAt: string | null
}

export interface Call {
  method: string
  path: string
  query: URLSearchParams
  body: unknown
}

export interface FakeCliLogin {
  id: string
  label: string
  /** The code the CLI printed; approving needs it. */
  userCode: string
  startedFrom: string
  status: 'pending' | 'approved' | 'denied'
}

export interface FakeSession {
  id: string
  email: string
  firstName: string
  lastName: string
  displayName: string
  instanceRole: 'admin' | 'member'
  photoUrl: string | null
  canCreateProjects: boolean
}

export interface FakeInvitation {
  token: string
  email: string
  invitedByName: string
  status: 'pending' | 'used' | 'expired'
  /** Answer the accept call with a step still to take, instead of a session. */
  mfaEnrollmentRequired?: boolean
}

export interface FakePasswordReset {
  token: string
  status: 'pending' | 'used' | 'expired'
}

export interface FakeAccountSession {
  id: string
  kind: 'browser' | 'cli'
  label: string
  userAgent: string
  createdFrom: string
  authMethods: string[]
  /** Defaults to false; exactly one row should be true, the one this test drives. */
  current?: boolean
  /** Defaults to false. A pending CLI login (P2 §4) is a row with this true,
   * not a separate list; `GET /account/sessions` appends the pending ones
   * from `cliLogins` itself, so this is for a caller that wants one already
   * mixed into `account.sessions`. */
  pending?: boolean
  createdAt: string
  lastUsedAt: string | null
  expiresAt: string
}

export interface FakeAccountGroup {
  id: string
  slug: string
  name: string
}

export interface FakeAccountProject {
  id: string
  slug: string
  name: string
  viaGroups?: string[]
  roles: { role: string; temporaryAccessEndTime?: string | null }[]
}

/** `/account`'s own state: the fields `users.locale`, `mail_configured` and the
 * rest of D05 add beside the session fields every area already carries. */
export interface FakeAccountState {
  locale: string | null
  mailConfigured: boolean
  passwordChangedAt: string
  mfa: { totp: boolean; passkeys: number }
  pendingEmail: { email: string; expiresAt: string } | null
  pendingEmailToken: string
  groups: FakeAccountGroup[]
  projects: FakeAccountProject[]
  sessions: FakeAccountSession[]
}

export interface FakeAccountOptions {
  locale?: string | null
  mailConfigured?: boolean
  passwordChangedAt?: string
  mfa?: { totp?: boolean; passkeys?: number }
  pendingEmail?: { email: string; expiresAt: string } | null
  pendingEmailToken?: string
  groups?: FakeAccountGroup[]
  projects?: FakeAccountProject[]
  sessions?: FakeAccountSession[]
}

export interface FakeApi {
  fetch: typeof fetch
  calls: Call[]
  /** The signed-in user, or null. */
  session: FakeSession | null
  password: string
  setupRequired: boolean
  projects: FakeProject[]
  /** The caller's own resolved rules, the same set in every project. */
  permissions: Rule[]
  secrets: FakeSecret[]
  identities: FakeIdentity[]
  cliLogins: FakeCliLogin[]
  invitations: FakeInvitation[]
  passwordResets: FakePasswordReset[]
  account: FakeAccountState
  /** When true every request fails as the browser reports an unreachable server. */
  outage: boolean
  /** Find the calls to one method and path. */
  find(method: string, path: string): Call[]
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
}
const now = '2026-09-12T10:00:00.000Z'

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
]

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
]

function json(status: number, body?: unknown) {
  return status === 204
    ? new Response(null, { status })
    : new Response(JSON.stringify(body), {
        status,
        headers: { 'Content-Type': 'application/json' },
      })
}

const fail = (status: number, code: string, message: string, params?: Record<string, unknown>) =>
  json(status, { error: params ? { code, message, params } : { code, message } })

/** The fake server's key policy: a colon is set to warn, so it must be acknowledged. */
const keyWarnings = (key: string) =>
  key.includes(':')
    ? [{ code: 'key_colon', message: 'key must not contain a colon', params: { found: ':' } }]
    : []

let nextId = 1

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
]

/**
 * What a test may set up, one field per area of the API, so a later page adds
 * its own area rather than changing what other tests rely on. Everything has a
 * working default: one signed-out visitor, one project with three
 * environments, and the permissions of a project admin.
 */
export interface FakeApiOptions {
  signedIn?: boolean
  setupRequired?: boolean
  /** Overrides for the signed-in user, for instance `{instanceRole: 'member'}`. */
  session?: Partial<FakeSession>
  projects?: FakeProject[]
  permissions?: Rule[]
  secrets?: FakeSecret[]
  identities?: FakeIdentity[]
  cliLogins?: FakeCliLogin[]
  invitations?: FakeInvitation[]
  passwordResets?: FakePasswordReset[]
  account?: FakeAccountOptions
}

/** Builds the fake API. Pass `signedIn: true` for a session the cookie would carry. */
export function fakeApi(opts: FakeApiOptions = {}): FakeApi {
  const state: FakeApi = {
    calls: [],
    session: opts.signedIn ? { ...user, ...opts.session } : null,
    password: 'correct horse battery',
    setupRequired: opts.setupRequired ?? false,
    projects: opts.projects ?? defaultProjects(),
    permissions: opts.permissions ?? adminPermissions,
    secrets: opts.secrets ?? [],
    identities: opts.identities ?? [],
    cliLogins: opts.cliLogins ?? [],
    invitations: opts.invitations ?? [],
    passwordResets: opts.passwordResets ?? [],
    account: {
      locale: opts.account?.locale ?? null,
      mailConfigured: opts.account?.mailConfigured ?? true,
      passwordChangedAt: opts.account?.passwordChangedAt ?? now,
      mfa: { totp: opts.account?.mfa?.totp ?? false, passkeys: opts.account?.mfa?.passkeys ?? 0 },
      pendingEmail: opts.account?.pendingEmail ?? null,
      pendingEmailToken: opts.account?.pendingEmailToken ?? 'hke_test',
      groups: opts.account?.groups ?? [],
      projects: opts.account?.projects ?? [],
      sessions: opts.account?.sessions ?? defaultAccountSessions(),
    },
    outage: false,
    find: (method, path) => state.calls.filter((c) => c.method === method && c.path === path),
    fetch: async (input, init) => {
      const url = new URL(typeof input === 'string' ? input : (input as Request).url, 'http://ui')
      const method = init?.method ?? 'GET'
      const body = init?.body ? JSON.parse(init.body as string) : undefined
      state.calls.push({ method, path: url.pathname, query: url.searchParams, body })
      if (state.outage) throw new TypeError('Failed to fetch')
      return handle(state, method, url.pathname, url.searchParams, body)
    },
  }
  return state
}

/** Where one secret sits: a project slug, an environment slug and a folder path. */
interface Where {
  project: string
  env: string
  path: string
}

const secretRow = (s: FakeSecret, where: Where) => ({
  id: `s-${where.project}-${where.env}-${where.path}-${s.key}`,
  key: s.key,
  path: where.path,
  comment: s.comment,
  version: s.versions.length,
  secretValueHidden: false,
  updatedBy: { type: 'user', id: user.id },
  updatedByName: 'Admin',
  createdAt: now,
  updatedAt: s.updatedAt,
})

const identityRow = (i: FakeIdentity) => ({ ...i, createdAt: now, updatedAt: now })

const environmentRow = (e: FakeEnvironment, index: number) => ({
  ...e,
  position: index,
  createdAt: now,
  updatedAt: now,
})

const projectRow = (p: FakeProject) => ({
  id: p.id,
  name: p.name,
  slug: p.slug,
  description: p.description,
  enforceMfa: false,
  environments: p.environments.map(environmentRow),
  roles: p.roles,
  viaGroups: p.viaGroups ?? [],
  isMember: true,
  deletedAt: null,
  createdAt: now,
  updatedAt: now,
})

// eslint-disable-next-line @typescript-eslint/no-explicit-any
function handle(state: FakeApi, method: string, path: string, q: URLSearchParams, body: any) {
  const p = path.replace(/^\/api\/v1/, '')
  const session = () => ({
    expiresAt: '2026-10-12T10:00:00.000Z',
    user: state.session,
  })
  const needSession = () =>
    state.session
      ? null
      : fail(
          401,
          'unauthorized',
          'a bearer token or session cookie is required, or the one given is invalid, expired or revoked',
        )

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
      dataKeyVersion: 1,
      mailConfigured: state.account.mailConfigured,
    })
  }
  if (p === '/auth/me') {
    return state.session
      ? json(200, {
          type: 'user',
          ...state.session,
          locale: state.account.locale,
          name: state.session.displayName || `${state.session.firstName} ${state.session.lastName}`,
          tokenExpiresAt: now,
        })
      : fail(
          401,
          'unauthorized',
          'a bearer token or session cookie is required, or the one given is invalid, expired or revoked',
        )
  }
  if (p === '/setup' && method === 'POST') {
    if (!state.setupRequired) return fail(409, 'setup_complete', 'setup has already been completed')
    if (!String(body.firstName ?? '').trim()) {
      return fail(400, 'first_name_empty', 'first name must not be empty')
    }
    if (!String(body.lastName ?? '').trim()) {
      return fail(400, 'last_name_empty', 'last name must not be empty')
    }
    state.setupRequired = false
    state.session = {
      ...user,
      email: body.email,
      firstName: body.firstName,
      lastName: body.lastName,
      displayName: '',
    }
    state.password = body.password
    return json(201, session())
  }
  if (p === '/auth/login' && method === 'POST') {
    if (body.email !== user.email || body.password !== state.password) {
      return fail(401, 'invalid_credentials', 'the credentials are incorrect')
    }
    state.session = user
    return json(200, session())
  }
  if (p === '/auth/password' && method === 'PUT') {
    if (!state.session) return fail(401, 'unauthorized', 'a session cookie is required')
    if (body.currentPassword !== state.password) {
      return fail(401, 'current_password_incorrect', 'current password is incorrect')
    }
    state.password = body.newPassword
    return json(204)
  }

  // Signed-out links: reachable with no session, and never distinguish why a
  // token fails (D04, M7.2), so every reason answers the one code for its kind.
  const invitation = /^\/invitations\/([^/]+?)(:accept)?$/.exec(p)
  if (invitation) {
    const token = decodeURIComponent(invitation[1])
    const invite = state.invitations.find((i) => i.token === token)
    if (method === 'GET' && !invitation[2]) {
      if (!invite || invite.status !== 'pending') {
        return fail(400, 'invitation_invalid', 'this link no longer works')
      }
      return json(200, {
        email: invite.email,
        invitedByName: invite.invitedByName,
        expiresAt: '2026-09-15T10:00:00.000Z',
      })
    }
    if (method === 'POST' && invitation[2] === ':accept') {
      if (!invite || invite.status !== 'pending') {
        return fail(400, 'invitation_invalid', 'this link no longer works')
      }
      if (!String(body.firstName ?? '').trim()) {
        return fail(400, 'first_name_empty', 'first name must not be empty')
      }
      if (!String(body.lastName ?? '').trim()) {
        return fail(400, 'last_name_empty', 'last name must not be empty')
      }
      invite.status = 'used'
      if (invite.mfaEnrollmentRequired) {
        return json(200, { mfaEnrollmentRequired: true, mfaToken: 'hkm_x', methods: ['totp'] })
      }
      state.session = {
        ...user,
        id: `u-${nextId++}`,
        email: invite.email,
        firstName: body.firstName,
        lastName: body.lastName,
        displayName: '',
        instanceRole: 'member',
        canCreateProjects: false,
      }
      state.password = body.password
      return json(200, session())
    }
  }
  if (p === '/auth/password/forgot' && method === 'POST') {
    return json(202, {})
  }
  if (p === '/auth/password/reset' && method === 'POST') {
    const reset = state.passwordResets.find((r) => r.token === body.token)
    if (!reset || reset.status !== 'pending') {
      return fail(400, 'reset_token_invalid', 'this link no longer works')
    }
    reset.status = 'used'
    state.password = body.newPassword
    return json(204)
  }
  // Reachable signed in or not (D05): the link goes to whichever browser has
  // the new address's inbox open, which may not be the one with the session.
  if (p === '/account/email:confirm' && method === 'POST') {
    if (!state.account.pendingEmail || body.token !== state.account.pendingEmailToken) {
      return fail(400, 'email_change_invalid', 'this link no longer works')
    }
    if (state.session) state.session.email = state.account.pendingEmail.email
    state.account.pendingEmail = null
    return json(204)
  }

  const denied = needSession()
  if (denied) return denied

  // The caller's own record and everything on /account (D05). Every route
  // here answers about `state.session`, which the check above guarantees.
  if (p.startsWith('/account')) {
    const me = state.session
    if (!me) return fail(401, 'unauthorized', 'a session cookie is required')
    const accountUser = () => ({
      id: me.id,
      email: me.email,
      firstName: me.firstName,
      lastName: me.lastName,
      displayName: me.displayName,
      name: me.displayName || `${me.firstName} ${me.lastName}`,
      photoUrl: me.photoUrl,
      instanceRole: me.instanceRole,
      mfa: state.account.mfa,
    })
    // GET and PATCH answer the same shape (P2 §4).
    const accountBody = () => ({
      user: accountUser(),
      locale: state.account.locale,
      pendingEmail: state.account.pendingEmail,
      passwordChangedAt: state.account.passwordChangedAt,
      groups: state.account.groups,
      projects: state.account.projects,
    })
    if (p === '/account' && method === 'GET') {
      return json(200, accountBody())
    }
    if (p === '/account' && method === 'PATCH') {
      if (body.firstName !== undefined) me.firstName = body.firstName
      if (body.lastName !== undefined) me.lastName = body.lastName
      if (body.displayName !== undefined) me.displayName = body.displayName
      if (body.locale !== undefined) state.account.locale = body.locale || null
      return json(200, accountBody())
    }
    if (p === '/account/photo' && method === 'PUT') {
      me.photoUrl = `/api/v1/users/${me.id}/photo?v=test${nextId++}`
      return json(200, { photoUrl: me.photoUrl })
    }
    if (p === '/account/photo' && method === 'DELETE') {
      me.photoUrl = null
      return json(204)
    }
    if (p === '/account/email' && method === 'POST') {
      if (!state.account.mailConfigured) {
        return fail(409, 'mail_not_configured', 'this server cannot send mail')
      }
      if (body.currentPassword !== state.password) {
        return fail(401, 'current_password_incorrect', 'current password is incorrect')
      }
      state.account.pendingEmailToken = `hke_${nextId++}`
      state.account.pendingEmail = { email: body.newEmail, expiresAt: '2026-09-13T10:00:00.000Z' }
      return json(202, { pendingEmail: state.account.pendingEmail })
    }
    if (p === '/account/email' && method === 'DELETE') {
      state.account.pendingEmail = null
      return json(204)
    }
    if (p === '/account/sessions' && method === 'GET') {
      // Pending CLI logins are rows in this same list (P2 §4: pending: true,
      // kind "cli", lastUsedAt null), not a route of their own.
      const pendingRows: AccountSession[] = state.cliLogins
        .filter((r) => r.status === 'pending')
        .map((r) => ({
          id: r.id,
          kind: 'cli',
          label: r.label,
          userAgent: '',
          createdFrom: r.startedFrom,
          authMethods: [],
          current: false,
          pending: true,
          createdAt: now,
          lastUsedAt: null,
          expiresAt: '2026-09-12T10:10:00.000Z',
        }))
      const sessions: AccountSession[] = [
        ...state.account.sessions.map((s) => ({ current: false, pending: false, ...s })),
        ...pendingRows,
      ]
      return json(200, { sessions })
    }
    if (p === '/account/sessions:revoke-others' && method === 'POST') {
      const before = state.account.sessions.length
      state.account.sessions = state.account.sessions.filter((s) => s.current)
      return json(200, { revoked: before - state.account.sessions.length })
    }
    const sessionRow = /^\/account\/sessions\/([^/]+)$/.exec(p)
    if (sessionRow && method === 'DELETE') {
      const before = state.account.sessions.length
      const id = decodeURIComponent(sessionRow[1])
      state.account.sessions = state.account.sessions.filter((s) => s.id !== id)
      if (state.account.sessions.length === before) {
        return fail(404, 'session_not_found', 'no such session')
      }
      return json(204)
    }
  }

  // Behind the session check, as on the server: a logout with no session is a 401.
  if (p === '/auth/logout' && method === 'POST') {
    state.session = null
    return json(204)
  }

  const cli = /^\/auth\/cli\/([^/]+)(\/approve|\/deny)?$/.exec(p)
  if (cli) {
    const request = state.cliLogins.find((r) => r.id === decodeURIComponent(cli[1]))
    if (!request) return fail(404, 'login_request_not_found', 'no such login request')
    if (method === 'GET') {
      return json(200, {
        id: request.id,
        label: request.label,
        status: request.status,
        startedFrom: request.startedFrom,
        viewedFrom: '192.0.2.20',
        createdAt: now,
        expiresAt: '2026-09-12T10:10:00.000Z',
      })
    }
    if (request.status !== 'pending') {
      return fail(409, 'already_decided', 'this login request has already been decided')
    }
    if (method === 'POST' && cli[2] === '/approve') {
      const typed = String(body?.userCode ?? '')
        .toUpperCase()
        .replace(/[\s-]/g, '')
      if (typed !== request.userCode.replace('-', '')) {
        return fail(400, 'user_code_mismatch', 'the code does not match this login request')
      }
      request.status = 'approved'
      return json(204)
    }
    if (method === 'POST' && cli[2] === '/deny') {
      request.status = 'denied'
      return json(204)
    }
  }

  // Projects, their environments and the caller's own permissions in them.
  if (p === '/projects' && method === 'GET') {
    return json(200, { projects: state.projects.map(projectRow), nextCursor: null })
  }
  const project = /^\/projects\/([^/]+)(\/.*)?$/.exec(p)
  if (project) {
    const ref = decodeURIComponent(project[1])
    const found = state.projects.find((x) => x.id === ref || x.slug === ref)
    // Not a member is indistinguishable from not existing, as on the server.
    if (!found) return fail(404, 'project_not_found', 'no such project')
    const rest = project[2] ?? ''
    if (rest === '' && method === 'GET') return json(200, projectRow(found))
    if (rest === '/permissions' && method === 'GET') {
      return json(200, { permissions: found.permissions ?? state.permissions, roles: found.roles })
    }
    if (rest === '/environments' && method === 'GET') {
      return json(200, { environments: found.environments.map(environmentRow) })
    }

    // Secrets: /environments/{env}/secrets[/<folder…>/<KEY>[/versions]]
    const inEnv = /^\/environments\/([^/]+)\/secrets(?:\/(.+?))?(\/versions)?$/.exec(rest)
    if (inEnv) {
      const envSlug = decodeURIComponent(inEnv[1])
      if (!found.environments.some((e) => e.slug === envSlug)) {
        return fail(404, 'environment_not_found', 'no such environment')
      }
      const here = (path: string): Where => ({ project: found.slug, env: envSlug, path })
      const lives = (s: FakeSecret, w: Where) =>
        (s.project ?? state.projects[0]?.slug) === w.project &&
        (s.env ?? state.projects[0]?.environments[0]?.slug) === w.env &&
        (s.path ?? '/') === w.path

      if (!inEnv[2]) {
        if (method !== 'GET') return fail(405, 'method_not_allowed', 'method not allowed')
        const where = here(q.get('path') ?? '/')
        const rows = state.secrets.filter((s) => lives(s, where))
        return json(200, {
          secrets: rows.map((s) => secretRow(s, where)),
          nextCursor: null,
        })
      }

      // Everything before the last segment is the folder, the last is the key.
      const segments = inEnv[2].split('/').map(decodeURIComponent)
      const key = segments.pop() ?? ''
      const where = here(segments.length ? '/' + segments.join('/') : '/')
      const existing = state.secrets.find((s) => lives(s, where) && s.key === key)

      if (method === 'GET' && inEnv[3]) {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret')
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
        })
      }
      if (method === 'GET') {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret')
        const version = Number(q.get('version') ?? existing.versions.length)
        return json(200, {
          ...secretRow(existing, where),
          value: existing.versions[version - 1],
          version,
          currentVersion: existing.versions.length,
          createdBy: { type: 'user', id: user.id },
          versionAt: now,
        })
      }
      if (method === 'PUT') {
        const warnings = keyWarnings(key)
        if (warnings.length && !body.acknowledgeWarnings) {
          return fail(400, 'key_acknowledgement_required', 'flagged', { warnings })
        }
        const withWarnings = (row: ReturnType<typeof secretRow>) =>
          warnings.length ? { ...row, warnings } : row
        if (existing) {
          if (existing.versions.at(-1) !== body.value) existing.versions.push(body.value)
          if (body.comment !== undefined) existing.comment = body.comment
          return json(200, withWarnings(secretRow(existing, where)))
        }
        const created: FakeSecret = {
          ...where,
          key,
          comment: body.comment ?? '',
          versions: [body.value],
          updatedAt: now,
        }
        state.secrets.push(created)
        return json(201, withWarnings(secretRow(created, where)))
      }
      if (method === 'DELETE') {
        if (!existing) return fail(404, 'secret_not_found', 'no such secret')
        state.secrets = state.secrets.filter((s) => s !== existing)
        return json(204)
      }
    }
  }

  if (p === '/identities' && method === 'GET') {
    return json(200, { identities: state.identities.map(identityRow) })
  }
  if (p === '/identities' && method === 'POST') {
    if (state.identities.some((i) => i.name === body.name)) {
      return fail(409, 'identity_name_taken', 'an identity with that name already exists')
    }
    const created: FakeIdentity = {
      id: `id-${nextId++}`,
      name: body.name,
      clientId: `client-${nextId++}`,
      allowPatterns: body.allowPatterns,
      lastLoginAt: null,
    }
    state.identities.push(created)
    return json(201, { ...identityRow(created), clientSecret: `secret-${created.id}` })
  }
  const identity = /^\/identities\/([^/]+)(\/rotate)?$/.exec(p)
  if (identity) {
    const existing = state.identities.find((i) => i.id === identity[1])
    if (!existing) return fail(404, 'identity_not_found', 'no such identity')
    if (method === 'PATCH') {
      if (body.name !== undefined) existing.name = body.name
      if (body.allowPatterns !== undefined) existing.allowPatterns = body.allowPatterns
      return json(200, identityRow(existing))
    }
    if (method === 'POST' && identity[2]) {
      return json(200, { ...identityRow(existing), clientSecret: `rotated-${existing.id}` })
    }
    if (method === 'DELETE') {
      state.identities = state.identities.filter((i) => i !== existing)
      return json(204)
    }
  }
  return fail(404, 'route_not_found', 'no such route')
}

/**
 * Renders the application at `path` against `api`. Returns the router, so a
 * test can read where it ended up.
 */
export function renderApp(api: FakeApi, path: string) {
  forgetSession()
  vi.stubGlobal('fetch', api.fetch)
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const router = createRouter({
    routeTree,
    context: { queryClient },
    history: createMemoryHistory({ initialEntries: [path] }),
  })
  const result = render(
    (
      <QueryClientProvider client={queryClient}>
        <DirectionProvider direction={directionFor('en')}>
          <RouterProvider router={router} />
        </DirectionProvider>
      </QueryClientProvider>
    ) as ReactElement,
  )
  return { ...result, router, location: () => router.state.location }
}

/**
 * The address of one environment's secrets, the page the app opens on. Tests
 * that only need "a signed-in page" use it with the defaults.
 */
export function secretsPath(project = 'homelab', env = 'dev', folder = '') {
  return `/projects/${project}/secrets/${env}` + (folder ? `/${folder}` : '')
}
