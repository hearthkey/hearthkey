import { queryOptions } from '@tanstack/react-query';
import { api, base, post, send } from './client';

// Machine identities. An identity's access is its project memberships, shown
// and changed on a project's access page; there is nothing about access here.

export interface Identity {
  id: string;
  name: string;
  clientId: string;
  lastLoginAt: string | null;
  createdAt: string;
  updatedAt: string;
}

/** Returned by create and rotate: the only time the secret is readable. */
export interface IdentityCredentials extends Identity {
  clientSecret: string;
}

export const identitiesQueryOptions = queryOptions({
  queryKey: ['identities'],
  queryFn: () => api<{ identities: Identity[] }>(`${base}/identities`).then((r) => r.identities),
});

const identityPath = (id: string) => `${base}/identities/${encodeURIComponent(id)}`;

export function createIdentity(input: { name: string }) {
  return post<IdentityCredentials>(`${base}/identities`, input);
}

export function updateIdentity(id: string, input: { name?: string }) {
  return send<Identity>('PATCH', identityPath(id), input);
}

export function rotateIdentity(id: string) {
  return post<IdentityCredentials>(identityPath(id) + '/rotate');
}

export function deleteIdentity(id: string) {
  return send<void>('DELETE', identityPath(id));
}
