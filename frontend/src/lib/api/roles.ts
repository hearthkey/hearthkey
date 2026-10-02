import { queryOptions } from '@tanstack/react-query';
import { api, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import { projectKey, projectPath } from './projects';
import { accessKey, accessPath } from './scope';
import type { AccessScope } from './scope';
import type {
  Folder,
  Membership,
  PageAt,
  Role,
  RoleAssignee,
  RoleFilters,
  RoleRequest,
} from './types';

// Roles in one project: the four built-ins the server ships as Go values and
// the custom roles that are rows. A role is a name and a permission document;
// the document is always read and written whole. With an organization as the
// scope: its three built-in roles, then the custom roles it defines for its
// projects.

const rolesPath = (project: AccessScope) => `${accessPath(project)}/roles`;

const rolePath = (project: AccessScope, slug: string) =>
  `${rolesPath(project)}/${encodeURIComponent(slug)}`;

/** Everything about this project's roles, for invalidating after a write. */
export const rolesKey = (project: AccessScope) => accessKey(project, 'roles');

/** Every role, built-ins first, then the custom roles. */
export const rolesQueryOptions = (project: AccessScope) =>
  queryOptions({
    queryKey: rolesKey(project),
    queryFn: () => fetchAll<Role>(rolesPath(project), 'roles'),
  });

/**
 * One page of the roles table: the built-ins in their fixed order, then the
 * custom roles by slug, one sequence the page cuts wherever it falls.
 */
export const rolePageQueryOptions = (project: AccessScope, params: RoleFilters & PageAt) =>
  queryOptions({
    queryKey: accessKey(project, 'roles', params),
    queryFn: () => fetchPage<Role>(rolesPath(project), 'roles', { search: params.search }, params),
  });

export const roleQueryOptions = (project: AccessScope, slug: string) =>
  queryOptions({
    queryKey: [...rolesKey(project), slug],
    queryFn: () => api<Role>(rolePath(project, slug)),
  });

export const createRole = (project: AccessScope, input: RoleRequest) =>
  post<Role>(rolesPath(project), input);

export const updateRole = (project: AccessScope, slug: string, input: Partial<RoleRequest>) =>
  send<Role>('PATCH', rolePath(project, slug), input);

/** The one field a built-in accepts. Needs `role: edit`; `admin` answers role_cannot_be_hidden. */
export const setRoleHidden = (project: AccessScope, slug: string, hidden: boolean) =>
  send<Role>('PATCH', rolePath(project, slug), { hidden });

export const deleteRole = (project: AccessScope, slug: string) =>
  send<void>('DELETE', rolePath(project, slug));

// Who holds a role is read off the project's memberships, the shape the
// access page owns: every membership, then every assignment of this slug.
const assigneeName = (m: Membership) =>
  m.user?.name ?? m.identity?.name ?? m.group?.name ?? m.subject.id;

export const roleAssigneesQueryOptions = (project: AccessScope, slug: string) =>
  queryOptions({
    queryKey: accessKey(project, 'role-assignees', slug),
    queryFn: async () => {
      const memberships = await fetchAll<Membership>(
        `${accessPath(project)}/memberships`,
        'memberships',
      );
      // An organization's custom roles are held as project roles.
      return memberships.flatMap((m) =>
        [...m.roles, ...m.projectRoles]
          .filter((r) => r.role === slug || r.customRoleSlug === slug)
          .map((r): RoleAssignee => ({
            id: m.id,
            kind: m.subject.type,
            name: assigneeName(m),
            endsAt: r.temporaryAccessEndTime,
            expired: r.expired,
          })),
      );
    },
  });

/**
 * Every folder path in one project, for the glob fields in the role editor: a
 * pattern is checked against the project's real folders as it is typed. The
 * tree is the project's, shared by its environments, so this is one read.
 * Advisory only, so a caller with no `secret-folders: read` simply sees no
 * hint. The secrets page owns folders; this is the one read roles need.
 */
export const roleGlobFoldersQueryOptions = (project: string) =>
  queryOptions({
    queryKey: projectKey(project, 'role-glob-folders'),
    queryFn: () =>
      fetchAll<Pick<Folder, 'path'>>(`${projectPath(project)}/folders`, 'folders', {
        path: '/',
        recursive: 'true',
      }).then((folders) => folders.map((f) => f.path)),
  });
