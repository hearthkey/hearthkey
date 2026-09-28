import { queryOptions } from '@tanstack/react-query';
import type { Rule } from '../can';
import { api, post, send } from './client';
import { fetchAll, fetchPage } from './paging';
import type { PageAt } from './paging';
import { projectKey, projectPath } from './projects';

// Roles in one project: the four built-ins the server ships as Go values and
// the custom roles that are rows. A role is a name and a permission document;
// the document is always read and written whole.

export interface Role {
  /** Null on a built-in role: it is not a row. */
  id: string | null;
  slug: string;
  name: string;
  description: string;
  builtIn: boolean;
  permissions: Rule[];
  /** How many memberships hold it. */
  assignedCount: number;
  /** Built-ins only, and never `admin`: a hidden role is offered in no picker. */
  hidden: boolean;
  /** Which level hid it. `instance` is a ceiling a project cannot lift. */
  hiddenBy: 'instance' | 'project' | null;
  createdAt: string;
  updatedAt: string;
}

const rolesPath = (project: string) => `${projectPath(project)}/roles`;

const rolePath = (project: string, slug: string) =>
  `${rolesPath(project)}/${encodeURIComponent(slug)}`;

/** Everything about this project's roles, for invalidating after a write. */
export const rolesKey = (project: string) => projectKey(project, 'roles');

/** Every role, built-ins first, then the custom roles. */
export const rolesQueryOptions = (project: string) =>
  queryOptions({
    queryKey: rolesKey(project),
    queryFn: () => fetchAll<Role>(rolesPath(project), 'roles'),
  });

/** What the roles table narrows by: a piece of the name or slug. */
export interface RoleFilters {
  search: string;
}

/**
 * One page of the roles table: the built-ins in their fixed order, then the
 * custom roles by slug, one sequence the page cuts wherever it falls.
 */
export const rolePageQueryOptions = (project: string, params: RoleFilters & PageAt) =>
  queryOptions({
    queryKey: projectKey(project, 'roles', params),
    queryFn: () => fetchPage<Role>(rolesPath(project), 'roles', { search: params.search }, params),
  });

export const roleQueryOptions = (project: string, slug: string) =>
  queryOptions({
    queryKey: [...rolesKey(project), slug],
    queryFn: () => api<Role>(rolePath(project, slug)),
  });

/** What a custom role is created and updated with. A built-in accepts none of it. */
export interface RoleInput {
  slug: string;
  name: string;
  description: string;
  permissions: Rule[];
}

export const createRole = (project: string, input: RoleInput) =>
  post<Role>(rolesPath(project), input);

export const updateRole = (project: string, slug: string, input: Partial<RoleInput>) =>
  send<Role>('PATCH', rolePath(project, slug), input);

/** The one field a built-in accepts. Needs `role: edit`; `admin` answers role_cannot_be_hidden. */
export const setRoleHidden = (project: string, slug: string, hidden: boolean) =>
  send<Role>('PATCH', rolePath(project, slug), { hidden });

export const deleteRole = (project: string, slug: string) =>
  send<void>('DELETE', rolePath(project, slug));

/** Who holds one role, for the editor's "Assigned to" tab. */
export interface RoleAssignee {
  /** The membership the assignment sits on. */
  id: string;
  kind: 'user' | 'identity' | 'group';
  name: string;
  /** Set only while the assignment is temporary. */
  endsAt: string | null;
  expired: boolean;
}

// The membership shape of P2 §5, read here for the one question this page
// asks: who holds this role. The access page owns memberships; only the
// fields that answer that question are named.
interface WireAssignment {
  role: string;
  customRoleSlug: string | null;
  temporaryAccessEndTime: string | null;
  expired: boolean;
}

interface WireMembership {
  id: string;
  subject: { type: 'user' | 'identity' | 'group'; id: string };
  user: { name: string } | null;
  identity: { name: string } | null;
  group: { name: string } | null;
  roles: WireAssignment[];
}

const assigneeName = (m: WireMembership) =>
  m.user?.name ?? m.identity?.name ?? m.group?.name ?? m.subject.id;

export const roleAssigneesQueryOptions = (project: string, slug: string) =>
  queryOptions({
    queryKey: projectKey(project, 'role-assignees', slug),
    queryFn: async () => {
      const memberships = await fetchAll<WireMembership>(
        `${projectPath(project)}/memberships`,
        'memberships',
      );
      return memberships.flatMap((m) =>
        m.roles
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
      fetchAll<{ path: string }>(`${projectPath(project)}/folders`, 'folders', {
        path: '/',
        recursive: 'true',
      }).then((folders) => folders.map((f) => f.path)),
  });
