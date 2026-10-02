import { useMemo } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { RoleEditor, roleViews } from '@/components/platform';
import type { RoleView } from '@/components/platform';
import { permissionsQueryOptions, roleQueryOptions, rolesQueryOptions } from '@/lib/api';
import { can } from '@/lib/can';
import { requireSession } from '@/lib/guard';
import type { Crumb } from '@/lib/header';
import { m } from '@/paraglide/messages';
import { organizationQueryOptions } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';

/**
 * One of an organization's roles, in the project role editor: its own three
 * are read-only and say what they are for; a custom role it defines for its
 * projects is edited here, in the project grammar, with no environments or
 * folders of its own to check against, since it applies in every project it
 * owns. Changing one is growth, which a lapsed licence turns off.
 */
export const Route = createFileRoute('/admin/(ee)/organizations/$org/roles/$slug')({
  validateSearch: (search: Record<string, unknown>): { view?: RoleView } => ({
    view: roleViews.find((v) => v === search.view),
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: async ({ context, params }) => {
    const scope = { organization: params.org };
    await Promise.all([
      context.queryClient.ensureQueryData(organizationQueryOptions(params.org)),
      context.queryClient.ensureQueryData(permissionsQueryOptions(scope)),
      context.queryClient.ensureQueryData(rolesQueryOptions(scope)),
      context.queryClient.ensureQueryData(roleQueryOptions(scope, params.slug)),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: OrganizationRoleRoute,
});

const noEnvironments: string[] = [];

function OrganizationRoleRoute() {
  const { org, slug } = Route.useParams();
  const navigate = useNavigate();
  const moveTo = Route.useNavigate();
  const view = Route.useSearch({ select: (search) => search.view }) ?? 'rules';
  const scope = useMemo(() => ({ organization: org }), [org]);
  const { data: organization } = useSuspenseQuery(organizationQueryOptions(org));
  const { data: role } = useSuspenseQuery(roleQueryOptions(scope, slug));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(scope));
  const growth = useLicensedGrowth();
  const crumbs: Crumb[] = useMemo(
    () => [
      {
        label: m.orgs_title(),
        onSelect: () => void navigate({ to: '/admin/organizations' }),
      },
      {
        label: <bdi>{organization.name}</bdi>,
        onSelect: () =>
          void navigate({
            to: '/admin/organizations/$org',
            params: { org },
            search: { tab: 'roles' },
          }),
      },
    ],
    [navigate, org, organization.name],
  );

  return (
    <RoleEditor
      key={`${org}/${slug}`}
      scope={scope}
      slug={slug}
      environments={noEnvironments}
      folderPaths={null}
      mayEdit={!role.builtIn && growth && can(permissions.permissions, 'role', 'edit')}
      mayCreate={growth && can(permissions.permissions, 'role', 'create')}
      // The organization's own roles are written for the organization, so
      // they are no start for a role its projects use.
      isDuplicable={(r) => !r.builtIn}
      view={view}
      onView={(next) => void moveTo({ search: { view: next === 'rules' ? undefined : next } })}
      crumbs={crumbs}
      onRenamed={(next) =>
        navigate({
          to: '/admin/organizations/$org/roles/$slug',
          params: { org, slug: next },
          replace: true,
        })
      }
      onCreated={(next) =>
        navigate({ to: '/admin/organizations/$org/roles/$slug', params: { org, slug: next } })
      }
      note={
        role.builtIn ? (
          m.org_roles_built_in_note()
        ) : !growth ? (
          <NeedsLicense />
        ) : (
          m.org_roles_custom_note()
        )
      }
    />
  );
}
