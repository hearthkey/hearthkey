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

export interface FakeSecret {
  key: string
  comment: string
  versions: string[]
  updatedAt: string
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

export interface FakeApi {
  fetch: typeof fetch
  calls: Call[]
  /** The signed-in user, or null. */
  session: {
    id: string
    email: string
    firstName: string
    lastName: string
    displayName: string
  } | null
  password: string
  setupRequired: boolean
  secrets: FakeSecret[]
  identities: FakeIdentity[]
  cliLogins: FakeCliLogin[]
  /** Rows the list endpoint returns before it reports truncation. */
  limit: number
  /** When true every request fails as the browser reports an unreachable server. */
  outage: boolean
  /** Find the calls to one method and path. */
  find(method: string, path: string): Call[]
}

const user = {
  id: 'u1',
  email: 'admin@example.com',
  firstName: 'Ada',
  lastName: 'Lovelace',
  displayName: 'Ada Lovelace',
}
const now = '2026-09-12T10:00:00.000Z'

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

/** Builds the fake API. Pass `signedIn: true` for a session the cookie would carry. */
export function fakeApi(opts: { signedIn?: boolean; setupRequired?: boolean } = {}): FakeApi {
  const state: FakeApi = {
    calls: [],
    session: opts.signedIn ? user : null,
    password: 'correct horse battery',
    setupRequired: opts.setupRequired ?? false,
    secrets: [],
    identities: [],
    cliLogins: [],
    limit: 1000,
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

const secretRow = (s: FakeSecret) => ({
  key: s.key,
  comment: s.comment,
  version: s.versions.length,
  createdAt: now,
  updatedAt: s.updatedAt,
})

const identityRow = (i: FakeIdentity) => ({ ...i, createdAt: now, updatedAt: now })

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
    })
  }
  if (p === '/auth/me') {
    return state.session
      ? json(200, {
          type: 'user',
          ...state.session,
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

  const denied = needSession()
  if (denied) return denied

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

  if (p === '/secrets' && method === 'GET') {
    const prefix = q.get('prefix') ?? ''
    const rows = state.secrets.filter((s) => s.key.startsWith(prefix))
    return json(200, {
      secrets: rows.slice(0, state.limit).map(secretRow),
      limit: state.limit,
      truncated: rows.length > state.limit,
    })
  }
  const secret = /^\/secrets\/(.+?)(\/versions)?$/.exec(p)
  if (secret) {
    const key = decodeURIComponent(secret[1])
    const existing = state.secrets.find((s) => s.key === key)
    if (method === 'GET' && secret[2]) {
      if (!existing) return fail(404, 'secret_not_found', 'no such secret')
      return json(200, {
        key,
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
        ...secretRow(existing),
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
        return json(200, withWarnings(secretRow(existing)))
      }
      const created = { key, comment: body.comment ?? '', versions: [body.value], updatedAt: now }
      state.secrets.push(created)
      return json(201, withWarnings(secretRow(created)))
    }
    if (method === 'DELETE') {
      if (!existing) return fail(404, 'secret_not_found', 'no such secret')
      state.secrets = state.secrets.filter((s) => s !== existing)
      return json(204)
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
