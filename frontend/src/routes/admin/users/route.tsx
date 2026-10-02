import { createFileRoute } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { PageHeader, UserAdmin, instanceInviteRoles } from '@/components/platform';
import {
  instanceSettingsQueryOptions,
  inviteUser,
  mfaRequiredByPolicy,
  userCountQueryOptions,
  userPageQueryOptions,
} from '@/lib/api';
import type { InstanceRole, UserStatus } from '@/lib/api';
import { requireInstanceAdmin } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { ensurePage, pagedSearch, storedPageSize } from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { m } from '@/paraglide/messages';

/** What the address says about the table: its page, its search text and the status shown. */
interface UsersSearch extends PagedSearch {
  status?: UserStatus;
}

const userStatuses: UserStatus[] = ['active', 'invited', 'disabled'];

/** The statuses counted above the table, in the order the sentence names them. */
const countedStatuses = ['active', 'invited', 'disabled'] as const;

export const Route = createFileRoute('/admin/users')({
  validateSearch: (search: Record<string, unknown>): UsersSearch => ({
    ...pagedSearch(search),
    status: userStatuses.find((s) => s === search.status),
  }),
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loaderDeps: ({ search }) => ({
    search: search.search,
    status: search.status,
    cursor: search.cursor,
  }),
  loader: ({ context, deps, location }) =>
    Promise.all([
      // The page the address names, at the size this browser last chose, and
      // the counts above the table, each one row asked for and `totalCount` read.
      ensurePage(
        context.queryClient.ensureQueryData(
          userPageQueryOptions({
            status: deps.status ?? '',
            search: deps.search ?? '',
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
      ...countedStatuses.map((status) =>
        context.queryClient.ensureQueryData(userCountQueryOptions(status)),
      ),
      // Garnish, not the page: the policy only decides whether a missing
      // second step is worth highlighting and which built-in roles the invite
      // dialog offers. Prefetched so the first paint has it, and swallowed so
      // a server that cannot answer it still shows the user list.
      context.queryClient.ensureQueryData(instanceSettingsQueryOptions).catch(() => null),
    ]),
  component: AdminUsersPage,
});

const crumbs: Crumb[] = [{ label: m.admin_users_title() }];

/** Every account on the instance: the shared people table, at instance scope. */
function AdminUsersPage() {
  // Undefined while it loads, and for good if it fails: everything that reads
  // it falls back to what it would say with the policy turned off.
  const { data: policy } = useQuery(instanceSettingsQueryOptions);
  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  useHeader(crumbs);

  return (
    <section className="space-y-4">
      <PageHeader title={m.admin_users_title()} description={m.admin_users_intro()} />
      <UserAdmin
        address={{
          search: address.search,
          status: address.status,
          cursor: address.cursor,
          onSearch: (text) =>
            void navigate({
              search: (prev) => ({ ...prev, search: text, cursor: undefined }),
              replace: true,
            }),
          onStatus: (status) =>
            void navigate({
              search: (prev) => ({ ...prev, status, cursor: undefined }),
              replace: true,
            }),
          onCursor: (cursor, replace) =>
            void navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
        }}
        inviteRoles={instanceInviteRoles()}
        inviteRoleLabel={m.admin_users_field_instance_role()}
        invite={(input) =>
          inviteUser({
            email: input.email,
            instanceRole: input.role as InstanceRole,
            groups: input.groups,
            projects: input.projects,
            sendMail: input.sendMail,
          })
        }
        may={{ invite: true, edit: true, delete: true }}
        requiresMfa={(user) => (policy ? mfaRequiredByPolicy(policy, user) : false)}
        hiddenProjectRoles={policy?.hiddenBuiltInRoles ?? []}
      />
    </section>
  );
}
