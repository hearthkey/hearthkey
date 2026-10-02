import { base } from './client';
import { projectKey, projectPath } from './projects';

// Where a shared page acts. The access tabs and the role pages work on a
// project or on an organization; the people, identity and group pages work
// on the whole instance or on one organization. A page takes its scope as a
// prop and every call it makes is addressed, and cached, under it, so the
// same component serves both without knowing more than the address.

/** One organization, by id or slug, as its routes take it. */
export interface OrganizationScope {
  organization: string;
}

/** A project's slug, or an organization: what the access tabs and the role pages act on. */
export type AccessScope = string | OrganizationScope;

export const organizationPath = (organization: string) =>
  `${base}/organizations/${encodeURIComponent(organization)}`;

/** Every query about one organization is keyed under it, as a project's are under the project. */
export const organizationKey = (organization: string, ...rest: unknown[]) => [
  'organization',
  organization,
  ...rest,
];

export const isOrganizationScope = (scope: AccessScope): scope is OrganizationScope =>
  typeof scope !== 'string';

/** The route an access call is made under: the project's, or the organization's. */
export const accessPath = (scope: AccessScope) =>
  isOrganizationScope(scope) ? organizationPath(scope.organization) : projectPath(scope);

/** The cache key an access query is kept under, so one scope's writes invalidate only its own. */
export const accessKey = (scope: AccessScope, ...rest: unknown[]) =>
  isOrganizationScope(scope)
    ? organizationKey(scope.organization, ...rest)
    : projectKey(scope, ...rest);

/** The route the people, identity and group calls are made under: the instance's, or an organization's. */
export const adminPath = (scope?: OrganizationScope) =>
  scope ? organizationPath(scope.organization) : base;

/** The cache key those calls are kept under: as they always were for the instance, under the organization otherwise. */
export const adminKey = (scope: OrganizationScope | undefined, ...rest: unknown[]) =>
  scope ? organizationKey(scope.organization, ...rest) : rest;
