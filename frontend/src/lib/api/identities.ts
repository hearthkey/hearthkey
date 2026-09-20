import { queryOptions } from '@tanstack/react-query'
import { api, base, post, send } from './client'

// Machine identities.

export interface Identity {
  id: string
  name: string
  clientId: string
  allowPatterns: string[]
  lastLoginAt: string | null
  createdAt: string
  updatedAt: string
}

/** Returned by create and rotate: the only time the secret is readable. */
export interface IdentityCredentials extends Identity {
  clientSecret: string
}

export const identitiesQueryOptions = queryOptions({
  queryKey: ['identities'],
  queryFn: () => api<{ identities: Identity[] }>(`${base}/identities`).then((r) => r.identities),
})

const identityPath = (id: string) => `${base}/identities/${encodeURIComponent(id)}`

export function createIdentity(input: { name: string; allowPatterns: string[] }) {
  return post<IdentityCredentials>(`${base}/identities`, input)
}

export function updateIdentity(id: string, input: { name?: string; allowPatterns?: string[] }) {
  return send<Identity>('PATCH', identityPath(id), input)
}

export function rotateIdentity(id: string) {
  return post<IdentityCredentials>(identityPath(id) + '/rotate')
}

export function deleteIdentity(id: string) {
  return send<void>('DELETE', identityPath(id))
}

/** The allow-pattern grammar: a key with * standing for any run of characters. */
export const patternPattern = /^[A-Za-z0-9_*][A-Za-z0-9_.*-]*(\/[A-Za-z0-9_*][A-Za-z0-9_.*-]*)*$/
