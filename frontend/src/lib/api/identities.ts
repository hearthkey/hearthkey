import { queryOptions } from '@tanstack/react-query';
import { post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import { adminKey, adminPath } from './scope';
import type { OrganizationScope } from './scope';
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
// With a `scope`, the same calls go to one organization's own identities,
// keyed under it.

/** Everything about one scope's identities, for invalidating after a write. */
export const identitiesKey = (scope?: OrganizationScope) => adminKey(scope, 'identities');

/** Every identity in a scope, for a picker that offers them all. */
export const identityListQueryOptions = (scope?: OrganizationScope) =>
  queryOptions({
    queryKey: identitiesKey(scope),
    queryFn: () => fetchAll<Identity>(`${adminPath(scope)}/identities`, 'identities'),
  });

/** Every identity the caller manages on the instance. */
export const identitiesQueryOptions = identityListQueryOptions();

/** One page of the identities table, by name. */
export const identityPageQueryOptions = (
  params: IdentityFilters & PageAt,
  scope?: OrganizationScope,
) =>
  queryOptions({
    queryKey: [...identitiesKey(scope), params],
    queryFn: () =>
      fetchPage<Identity>(
        `${adminPath(scope)}/identities`,
        'identities',
        { search: params.search },
        params,
      ),
  });

const identityPath = (id: string, scope?: OrganizationScope) =>
  `${adminPath(scope)}/identities/${encodeURIComponent(id)}`;

export function createIdentity(input: CreateIdentityRequest, scope?: OrganizationScope) {
  return post<IdentityCredentials>(`${adminPath(scope)}/identities`, input);
}

export function updateIdentity(
  id: string,
  input: UpdateIdentityRequest,
  scope?: OrganizationScope,
) {
  return send<Identity>('PATCH', identityPath(id, scope), input);
}

export function rotateIdentity(id: string, scope?: OrganizationScope) {
  return post<IdentityCredentials>(identityPath(id, scope) + '/rotate');
}

export function deleteIdentity(id: string, scope?: OrganizationScope) {
  return send<void>('DELETE', identityPath(id, scope));
}
