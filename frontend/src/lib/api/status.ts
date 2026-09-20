import { queryOptions } from '@tanstack/react-query'
import { api, base } from './client'

export interface ServerStatus {
  name: string
  version: string
  commit: string
  date: string
  uptime: string
  database: 'ok' | 'unavailable'
  /** Bundled web UI version, 'none' when the server was built without one. */
  ui: string
  /** Where the web UI is served when it is not the API origin. */
  webUrl?: string
  /** True until the admin account exists. */
  setupRequired: boolean
  dataKeyVersion: number
}

export const statusQueryOptions = queryOptions({
  queryKey: ['status'],
  queryFn: () => api<ServerStatus>(`${base}/status`),
  refetchInterval: 15_000,
})
