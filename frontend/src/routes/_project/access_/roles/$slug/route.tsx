import { useMemo } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { RoleEditor, roleViews } from '@/components/platform';
import type { RoleView } from '@/components/platform';
import {
  permissionsQueryOptions,
  projectQueryOptions,
  roleGlobFoldersQueryOptions,
  roleQueryOptions,
  rolesQueryOptions,
} from '@/lib/api';
import { can } from '@/lib/can';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { requireProjectAccess } from '@/lib/project';
import { isOrganizationCustomRole } from '@/lib/roles';
import { m } from '@/paraglide/messages';

/**
 * One role, opened from the Roles tab of the access page: editable when it is
 * custom and the caller may edit roles, read-only otherwise. The role list is
 * loaded too, because a save from here invalidates the same key the tab reads.
 */
export const Route = createFileRoute('/_project/access_/roles/$slug')({
  // The open tab is the address, so a reload or a link lands on it.
  validateSearch: (search: Record<string, unknown>): { view?: RoleView } => ({
    view: roleViews.find((v) => v === search.view),
  }),
  loaderDeps: ({ search }) => ({ project: search.project }),
  beforeLoad: ({ context }) =>
    requireProjectAccess(context.queryClient, context.project, 'role', 'read'),
  loader: async ({ context, params }) => {
    await Promise.all([
      context.queryClient.ensureQueryData(rolesQueryOptions(context.project)),
      context.queryClient.ensureQueryData(projectQueryOptions(context.project)),
      context.queryClient.ensureQueryData(roleQueryOptions(context.project, params.slug)),
      // The glob fields check themselves against the project's real folders.
      // Advisory only, so a failure here is not the page's failure.
      context.queryClient.prefetchQuery(roleGlobFoldersQueryOptions(context.project)),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: RoleEditorRoute,
});

function RoleEditorRoute() {
  const { slug } = Route.useParams();
  const { project } = Route.useRouteContext();
  const navigate = useNavigate();
  const moveTo = Route.useNavigate();
  const view = Route.useSearch({ select: (search) => search.view }) ?? 'rules';
  const { data: role } = useSuspenseQuery(roleQueryOptions(project, slug));
  const { data: projectRow } = useSuspenseQuery(projectQueryOptions(project));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  // An organization's role is read here and changed in the organization.
  const fromOrganization = isOrganizationCustomRole(role);
  const environments = useMemo(
    () => projectRow.environments.map((e) => e.slug),
    [projectRow.environments],
  );
  const folders = useQuery({ ...roleGlobFoldersQueryOptions(project), retry: false });
  const folderPaths = useMemo(
    () => (folders.data ? [...folders.data].sort() : null),
    [folders.data],
  );
  const crumbs: Crumb[] = useMemo(
    () => [
      {
        label: m.access_title(),
        onSelect: () => void navigate({ to: '/access', search: { tab: 'roles' } }),
      },
    ],
    [navigate],
  );

  return (
    // Keyed on the role, so opening another one starts from its own document.
    <RoleEditor
      key={`${project}/${slug}`}
      scope={project}
      slug={slug}
      environments={environments}
      folderPaths={folderPaths}
      mayEdit={!role.builtIn && !fromOrganization && can(permissions.permissions, 'role', 'edit')}
      mayCreate={can(permissions.permissions, 'role', 'create')}
      isDuplicable={(r) => r.builtIn || isOrganizationCustomRole(r)}
      // Each tab is a history entry, so Back returns to the one before.
      view={view}
      onView={(next) => void moveTo({ search: { view: next === 'rules' ? undefined : next } })}
      crumbs={crumbs}
      onRenamed={(next) =>
        navigate({ to: '/access/roles/$slug', params: { slug: next }, replace: true })
      }
      onCreated={(next) => navigate({ to: '/access/roles/$slug', params: { slug: next } })}
      note={
        fromOrganization ? (
          <Rich
            text={m.roles_organization_note({ organization: role.organization?.name ?? '' })}
            tags={{ org: (s) => s }}
          />
        ) : undefined
      }
    />
  );
}
