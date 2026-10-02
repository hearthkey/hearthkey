import { useMemo } from 'react';
import { Link, Outlet, createFileRoute, useNavigate } from '@tanstack/react-router';
import { Spinner } from '@/components/primitive';
import { GroupList } from '@/components/platform';
import { groupsQueryOptions } from '@/lib/api';
import { requireInstanceAdmin } from '@/lib/guard';
import { useLeadingCrumb } from '@/lib/header';
import { m } from '@/paraglide/messages';

/**
 * The two-pane shell: a list of groups with their member counts at the
 * left, and the selected group's page as the outlet. Managing groups is a
 * flat instance-admin permission with nothing finer to hide with
 * `can()`, so the route guard is the whole story.
 */
export const Route = createFileRoute('/admin/groups')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(groupsQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: AdminGroupsLayout,
});

function AdminGroupsLayout() {
  const navigate = useNavigate();
  useLeadingCrumb(useMemo(() => ({ label: m.groups_title() }), []));

  return (
    <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
      <GroupList
        link={(group, className, children) => (
          <Link to="/admin/groups/$slug" params={{ slug: group.slug }} className={className}>
            {children}
          </Link>
        )}
        onCreated={(group) =>
          void navigate({ to: '/admin/groups/$slug', params: { slug: group.slug } })
        }
      />
      <div className="min-w-0 flex-1">
        <Outlet />
      </div>
    </div>
  );
}
