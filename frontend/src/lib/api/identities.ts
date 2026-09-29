import { queryOptions } from '@tanstack/react-query';
import { base, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import type {
  CreateIdentityRequest,
  Identity,
  IdentityCredentials,
  IdentityFilters,
  PageAt,
  UpdateIdentityRequest,
} from './types';

// Machine identities. An identity's access is its project memberships, shown
// and changed on a project's access page; there is nothing about access here.

/** Every identity, for a picker that offers them all. */
export const identitiesQueryOptions = queryOptions({
  queryKey: ['identities'],
  queryFn: () => fetchAll<Identity>(`${base}/identities`, 'identities'),
});

/** One page of the identities table, by name. */
export const identityPageQueryOptions = (params: IdentityFilters & PageAt) =>
  queryOptions({
    queryKey: ['identities', params],
    queryFn: () =>
      fetchPage<Identity>(`${base}/identities`, 'identities', { search: params.search }, params),
  });

const identityPath = (id: string) => `${base}/identities/${encodeURIComponent(id)}`;

export function createIdentity(input: CreateIdentityRequest) {
  return post<IdentityCredentials>(`${base}/identities`, input);
}

export function updateIdentity(id: string, input: UpdateIdentityRequest) {
  return send<Identity>('PATCH', identityPath(id), input);
}

export function rotateIdentity(id: string) {
  return post<IdentityCredentials>(identityPath(id) + '/rotate');
}

export function deleteIdentity(id: string) {
  return send<void>('DELETE', identityPath(id));
}
