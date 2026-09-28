import { useMemo } from 'react';
import type { ComponentType } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useQuery, useSuspenseQueries, useSuspenseQuery } from '@tanstack/react-query';
import { Spinner, Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { PageHeader } from '@/components/platform';
import {
  assignmentSlug,
  membershipsQueryOptions,
  permissionsQueryOptions,
  projectRolesQueryOptions,
  rolesQueryOptions,
} from '@/lib/api';
import type { MemberKind } from '@/lib/api';
import { can } from '@/lib/can';
import type { Rule } from '@/lib/can';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { requireProjectAccess } from '@/lib/project';
import { m } from '@/paraglide/messages';
import { GroupsTab } from './-components/GroupsTab';
import { IdentitiesTab } from './-components/IdentitiesTab';
import { RolesTab } from './-components/RolesTab';
import { UsersTab } from './-components/UsersTab';

/**
 * A tab of members: one kind, and the subject its permissions are keyed by.
 * The words are functions, not strings: a message read at module scope would
 * be frozen in whatever locale happened to be current when the file loaded.
 */
interface Kind {
  kind: MemberKind;
  tab: AccessTab;
  subject: string;
  label: () => string;
  Tab: ComponentType<{ project: string; lastAdmin: string | null }>;
}

/** The tabs, as the address names them: the three kinds of member, and roles. */
type AccessTab = 'users' | 'identities' | 'groups' | 'roles';
const accessTabs: AccessTab[] = ['users', 'identities', 'groups', 'roles'];

const kinds: Kind[] = [
  {
    kind: 'user',
    tab: 'users',
    subject: 'member',
    label: () => m.access_tab_users(),
    Tab: UsersTab,
  },
  {
    kind: 'identity',
    tab: 'identities',
    subject: 'identity',
    label: () => m.access_tab_identities(),
    Tab: IdentitiesTab,
  },
  {
    kind: 'group',
    tab: 'groups',
    subject: 'groups',
    label: () => m.access_tab_groups(),
    Tab: GroupsTab,
  },
];

/** A tab the caller cannot read is not shown, and its list is not asked for. */
const readableKinds = (permissions: Rule[]) =>
  kinds.filter((k) => can(permissions, k.subject, 'read'));

export const Route = createFileRoute('/projects/$project/access')({
  // The tab is in the address, so the role editor's way back, a reload and a
  // shared link all land on the tab that was open. Absent means the first one
  // the caller may read.
  validateSearch: (search: Record<string, unknown>): { tab?: AccessTab } => ({
    tab: accessTabs.find((t) => t === search.tab),
  }),
  beforeLoad: ({ context, params }) =>
    requireProjectAccess(
      context.queryClient,
      params.project,
      [...kinds.map((k) => k.subject), 'role'],
      'read',
    ),
  loader: async ({ context, params }) => {
    const permissions = await context.queryClient.ensureQueryData(
      permissionsQueryOptions(params.project),
    );
    await Promise.all([
      context.queryClient.ensureQueryData(projectRolesQueryOptions(params.project)),
      ...readableKinds(permissions.permissions).map((k) =>
        context.queryClient.ensureQueryData(membershipsQueryOptions(params.project, k.kind)),
      ),
      can(permissions.permissions, 'role', 'read')
        ? context.queryClient.ensureQueryData(rolesQueryOptions(params.project))
        : null,
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: AccessPage,
});

function AccessPage() {
  const { project: ref } = Route.useParams();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(ref));
  const tabs = useMemo(() => readableKinds(permissions.permissions), [permissions.permissions]);
  const mayReadRoles = can(permissions.permissions, 'role', 'read');
  const lists = useSuspenseQueries({
    queries: tabs.map((k) => membershipsQueryOptions(ref, k.kind)),
  });
  const roles = useQuery({ ...rolesQueryOptions(ref), enabled: mayReadRoles });
  const shown = [...tabs.map((k) => k.tab), ...(mayReadRoles ? ['roles' as const] : [])];
  const tab = search.tab && shown.includes(search.tab) ? search.tab : shown[0];
  const setTab = (next: AccessTab) =>
    void navigate({ search: { tab: next === shown[0] ? undefined : next }, replace: true });
  const crumbs: Crumb[] = useMemo(() => [{ label: m.access_title() }], []);
  useHeader(crumbs);

  // A project keeps one non-temporary admin held by a user or by a group with
  // someone in it; the server refuses to drop the last one with last_admin.
  // Users and groups are separate tabs, so this is worked out across them here.
  const lastAdmin = useMemo(() => {
    const admins = lists
      .flatMap((list) => list.data)
      .filter(
        (member) =>
          member.subject.type !== 'identity' &&
          (member.subject.type !== 'group' || (member.group?.memberCount ?? 0) > 0) &&
          member.roles.some(
            (role) => assignmentSlug(role) === 'admin' && !role.isTemporary && !role.expired,
          ),
      );
    return admins.length === 1 ? admins[0].id : null;
  }, [lists]);

  return (
    <section className="space-y-4">
      <PageHeader title={m.access_title()} description={m.access_intro()} />

      <Tabs value={tab} onValueChange={(value) => setTab(value as AccessTab)}>
        <TabsList>
          {tabs.map((k, index) => (
            <TabsTab key={k.tab} value={k.tab} count={lists[index].data.length}>
              {k.label()}
            </TabsTab>
          ))}
          {mayReadRoles ? (
            <TabsTab value="roles" count={roles.data?.length}>
              {m.access_tab_roles()}
            </TabsTab>
          ) : null}
        </TabsList>
        {tabs.map(({ tab: value, Tab }) => (
          <TabsPanel key={value} value={value}>
            <Tab project={ref} lastAdmin={lastAdmin} />
          </TabsPanel>
        ))}
        {mayReadRoles ? (
          <TabsPanel value="roles">
            <RolesTab project={ref} />
          </TabsPanel>
        ) : null}
      </Tabs>
    </section>
  );
}
