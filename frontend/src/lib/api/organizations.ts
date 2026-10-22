import { queryOptions } from '@tanstack/react-query';
import { ApiError, api, base, post, send } from './client';
import { fetchPage, pageQuery, withQuery } from './paging';
import { projectPath } from './projects';
import { organizationKey, organizationPath } from './scope';
import type {
  CreateOrganizationRequest,
  CreateProjectRequest,
  CreatedOrganization,
  LicenseBanner,
  Organization,
  OrganizationFilters,
  OrganizationPermissions,
  Page,
  PageAt,
  PageInfo,
  Project,
  UpdateOrganizationRequest,
} from './types';

// Organizations: the list, one organization, its projects, and the caller's
// standing in it. Everything about one organization is keyed under
// `organizationKey`, which the shared people, identity, group and access
// pages use too, so a write here invalidates their rows as well.

/** Every list of organizations, whatever it was narrowed by. */
export const organizationsKey = ['organizations'];

/**
 * Whether any organization exists on the instance, deleted ones included: one
 * row of an instance admin's `?all=true` listing, its total read. An instance
 * whose licence has lapsed still has its organizations to leave or empty.
 */
export const anyOrganizationQueryOptions = queryOptions({
  queryKey: [...organizationsKey, 'any'],
  queryFn: () =>
    fetchPage<unknown>(
      `${base}/organizations`,
      'organizations',
      { all: 'true' },
      { limit: 1, cursor: null },
    ).then((page) => page.totalCount > 0),
});

/** One page of organizations, and the licence's state the banner reads beside them. */
export interface OrganizationPage extends Page<Organization> {
  license: LicenseBanner;
}

async function fetchOrganizationPage(
  filters: OrganizationFilters,
  at: PageAt,
): Promise<OrganizationPage> {
  const query = pageQuery({ search: filters.search, all: filters.all ? 'true' : '' }, at);
  const r = await api<{ organizations: Organization[]; license: LicenseBanner } & PageInfo>(
    withQuery(`${base}/organizations`, query),
  );
  return {
    items: r.organizations ?? [],
    nextCursor: r.nextCursor ?? null,
    totalCount: r.totalCount ?? 0,
    offset: r.offset ?? 0,
    prevCursor: r.prevCursor ?? null,
    license: r.license,
  };
}

/** One page of the organization list; `all` is every one on the instance, for an instance admin. */
export const organizationPageQueryOptions = (params: OrganizationFilters & PageAt) =>
  queryOptions({
    queryKey: [...organizationsKey, params],
    queryFn: () => fetchOrganizationPage(params, params),
  });

/**
 * The licence's state as an organization admin may read it, for the banner
 * on every organization page: the list asked for one row, its `license` kept.
 */
export const licenseBannerQueryOptions = queryOptions({
  queryKey: [...organizationsKey, 'license'],
  queryFn: () =>
    fetchOrganizationPage({ search: '', all: false }, { limit: 1, cursor: null }).then(
      (page) => page.license,
    ),
});

export const organizationQueryOptions = (organization: string) =>
  queryOptions({
    queryKey: organizationKey(organization),
    queryFn: () => api<Organization>(organizationPath(organization)),
  });

/** No membership, no rules: what an instance admin who has not joined holds here. */
const noPermissions: OrganizationPermissions = { permissions: [], roles: [] };

/**
 * The caller's own rules at the organization. An instance admin who holds no
 * membership is refused this read; for them it is an empty document, and the
 * pages offer what instance admins may do without one.
 */
export const organizationPermissionsQueryOptions = (organization: string) =>
  queryOptions({
    queryKey: organizationKey(organization, 'permissions'),
    queryFn: () =>
      api<OrganizationPermissions>(`${organizationPath(organization)}/permissions`).catch(
        (error: unknown) => {
          if (error instanceof ApiError && (error.status === 403 || error.status === 404)) {
            return noPermissions;
          }
          throw error;
        },
      ),
  });

export const createOrganization = (input: CreateOrganizationRequest) =>
  post<CreatedOrganization>(`${base}/organizations`, input);

export const updateOrganization = (organization: string, input: UpdateOrganizationRequest) =>
  send<Organization>('PATCH', organizationPath(organization), input);

/** Soft delete, with the slug repeated. Refused while it still owns anything. */
export const deleteOrganization = (organization: string, slug: string) =>
  send<void>('DELETE', `${organizationPath(organization)}?confirm=${encodeURIComponent(slug)}`);

/** An instance admin takes the organization's admin role; audited, and no project roles come with it. */
export const joinOrganization = (organization: string) =>
  post<void>(`${organizationPath(organization)}:join`);

export const leaveOrganization = (organization: string) =>
  post<void>(`${organizationPath(organization)}:leave`);

export const restoreOrganization = (organization: string, slug?: string) =>
  post<Organization>(`${organizationPath(organization)}:restore`, slug ? { slug } : undefined);

/** Removes a deleted organization for good. */
export const purgeOrganization = (organization: string, slug: string) =>
  post<void>(`${organizationPath(organization)}:purge?confirm=${encodeURIComponent(slug)}`);

/** One page of the projects an organization owns, each with the caller's standing in it. */
export const organizationProjectPageQueryOptions = (
  organization: string,
  params: { search: string } & PageAt,
) =>
  queryOptions({
    queryKey: organizationKey(organization, 'projects', params),
    queryFn: () =>
      fetchPage<Project>(
        `${organizationPath(organization)}/projects`,
        'projects',
        { search: params.search },
        params,
      ),
  });

/**
 * Places a project in an organization, or takes it out with null. A project
 * moves between two organizations by way of the instance, in two steps.
 */
export const moveProject = (project: string, organizationId: string | null) =>
  send<Project>('PATCH', projectPath(project), { organizationId });

/** A new project the organization owns. */
export const createOrganizationProject = (
  organizationId: string,
  input: Pick<CreateProjectRequest, 'name' | 'slug' | 'description'>,
) => post<Project>(`${base}/projects`, { ...input, organizationId });
