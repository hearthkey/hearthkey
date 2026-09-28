import { queryOptions } from '@tanstack/react-query';
import { base, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import type { PageAt } from './paging';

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

/** Every identity, for a picker that offers them all. */
export const identitiesQueryOptions = queryOptions({
  queryKey: ['identities'],
  queryFn: () => fetchAll<Identity>(`${base}/identities`, 'identities'),
});

/** What the identities table narrows by: a piece of the name. */
export interface IdentityFilters {
  search: string;
}

/** One page of the identities table, by name. */
export const identityPageQueryOptions = (params: IdentityFilters & PageAt) =>
  queryOptions({
    queryKey: ['identities', params],
    queryFn: () =>
      fetchPage<Identity>(`${base}/identities`, 'identities', { search: params.search }, params),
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
