import { queryOptions } from '@tanstack/react-query'

/** Non-2xx response from the server, carrying its JSON error envelope when present. */
export class ApiError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
    message: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string }
}

/** fetch wrapper for the Hearthkey API. Relative paths are proxied to the backend in dev. */
export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    headers: { Accept: 'application/json', 'Content-Type': 'application/json', ...init?.headers },
  })
  if (!res.ok) {
    let envelope: ErrorEnvelope = {}
    try {
      envelope = (await res.json()) as ErrorEnvelope
    } catch {
      // body was not JSON
    }
    throw new ApiError(
      res.status,
      envelope.error?.code ?? 'http_error',
      envelope.error?.message ?? res.statusText,
    )
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export interface ServerStatus {
  name: string
  version: string
  commit: string
  date: string
  uptime: string
  database: 'ok' | 'unavailable'
  /** Bundled web UI version, 'none' when the server was built without one. */
  ui: string
}

export const statusQueryOptions = queryOptions({
  queryKey: ['status'],
  queryFn: () => api<ServerStatus>('/api/v1/status'),
  refetchInterval: 15_000,
})
