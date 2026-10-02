import { useMemo } from 'react';
import type { ComponentType } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import {
  keepPreviousData,
  useQueries,
  useQuery,
  useSuspenseQueries,
  useSuspenseQuery,
} from '@tanstack/react-query';
import { Spinner, Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { PageHeader } from '@/components/platform';
import {
  adminMembershipsQueryOptions,
  assignmentSlug,
  membershipPageQueryOptions,
  permissionsQueryOptions,
  rolesQueryOptions,
  rolePageQueryOptions,
} from '@/lib/api';
import type { MemberKind, Role, Rule } from '@/lib/api';
import { can } from '@/lib/can';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { ensurePage, pagedSearch, storedPageSize, textParam, usePageSize } from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { requireProjectAccess } from '@/lib/project';
import { m } from '@/paraglide/messages';
import { GroupsTab } from './-components/GroupsTab';
import { IdentitiesTab } from './-components/IdentitiesTab';
import { RolesTab } from './-components/RolesTab';
import { UsersTab } from './-components/UsersTab';
import type { TabAddress } from './-components/members';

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
  Tab: ComponentType<{ project: string; lastAdmin: string | null; address: TabAddress }>;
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

/** The kinds a project admin can be: a person, or a group with someone in it. */
const adminKinds = (tabs: Kind[]) => tabs.filter((k) => k.kind !== 'identity');

/** A tab's first page with nothing narrowed: what it opens on, and whose total its count is. */
const firstPage = (project: string, kind: MemberKind, limit: number) =>
  membershipPageQueryOptions(project, kind, { search: '', role: '', limit, cursor: null });

/**
 * What the address says: the open tab, and that tab's table: its page,
 * its search text and, on a tab of members, its role filter. They belong to
 * the open tab; switching tab drops them.
 */
interface AccessSearch extends PagedSearch {
  tab?: AccessTab;
  role?: string;
}

/** The tabs the caller sees, in order: each kind it may read, then roles. */
const shownTabs = (permissions: Rule[]): AccessTab[] => [
  ...readableKinds(permissions).map((k) => k.tab),
  ...(can(permissions, 'role', 'read') ? ['roles' as const] : []),
];

/** The tab the address names when the caller sees it, else the first one shown. */
const openTab = (shown: AccessTab[], tab: AccessTab | undefined) =>
  tab && shown.includes(tab) ? tab : shown[0];

/** The role filter the address names, when the project has that role; else every role. */
const roleFilter = (roles: Role[], role: string | undefined) =>
  role && roles.some((r) => r.slug === role) ? role : '';

/** A tab that is not open: nothing narrowed, and nothing it could change. */
const closedAddress: TabAddress = {
  onSearch: () => {},
  onRole: () => {},
  onCursor: () => {},
};

export const Route = createFileRoute('/_project/access')({
  // The tab is in the address, so the role editor's way back, a reload and a
  // shared link all land on the tab that was open. Absent means the first one
  // the caller may read.
  validateSearch: (search: Record<string, unknown>): AccessSearch => ({
    tab: accessTabs.find((t) => t === search.tab),
    ...pagedSearch(search),
    role: textParam(search.role),
  }),
  loaderDeps: ({ search }) => ({
    project: search.project,
    tab: search.tab,
    search: search.search,
    role: search.role,
    cursor: search.cursor,
  }),
  beforeLoad: ({ context }) =>
    requireProjectAccess(
      context.queryClient,
      context.project,
      [...kinds.map((k) => k.subject), 'role'],
      'read',
    ),
  loader: async ({ context, deps, location }) => {
    const permissions = await context.queryClient.ensureQueryData(
      permissionsQueryOptions(context.project),
    );
    const tabs = readableKinds(permissions.permissions);
    const limit = storedPageSize();
    const roles = await context.queryClient.ensureQueryData(rolesQueryOptions(context.project));
    // The open tab's page, as the address names it; the other tabs' first
    // pages below are their counts.
    const tab = openTab(shownTabs(permissions.permissions), deps.tab);
    const at = { search: deps.search ?? '', limit, cursor: deps.cursor ?? null };
    const kind = tabs.find((k) => k.tab === tab)?.kind;
    const addressed: Promise<unknown> | null = kind
      ? context.queryClient.ensureQueryData(
          membershipPageQueryOptions(context.project, kind, {
            ...at,
            role: roleFilter(roles, deps.role),
          }),
        )
      : tab === 'roles'
        ? context.queryClient.ensureQueryData(rolePageQueryOptions(context.project, at))
        : null;
    await Promise.all([
      addressed ? ensurePage(addressed, location, deps.cursor) : null,
      ...tabs.map((k) =>
        context.queryClient.ensureQueryData(firstPage(context.project, k.kind, limit)),
      ),
      ...adminKinds(tabs).map((k) =>
        context.queryClient.ensureQueryData(adminMembershipsQueryOptions(context.project, k.kind)),
      ),
      can(permissions.permissions, 'role', 'read')
        ? context.queryClient.ensureQueryData(
            rolePageQueryOptions(context.project, { search: '', limit, cursor: null }),
          )
        : null,
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: AccessPage,
});

function AccessPage() {
  const { project: ref } = Route.useRouteContext();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(ref));
  const tabs = useMemo(() => readableKinds(permissions.permissions), [permissions.permissions]);
  const mayReadRoles = can(permissions.permissions, 'role', 'read');
  // Each tab's count is its unfiltered total, from the first page it opens
  // on (the same query, so no request of its own).
  const size = usePageSize();
  const totals = useQueries({
    queries: tabs.map((k) => ({
      ...firstPage(ref, k.kind, size),
      placeholderData: keepPreviousData,
    })),
  });
  const roles = useQuery({
    ...rolePageQueryOptions(ref, { search: '', limit: size, cursor: null }),
    enabled: mayReadRoles,
    placeholderData: keepPreviousData,
  });
  const admins = useSuspenseQueries({
    queries: adminKinds(tabs).map((k) => adminMembershipsQueryOptions(ref, k.kind)),
  });
  const { data: projectRoles } = useSuspenseQuery(rolesQueryOptions(ref));
  const shown = shownTabs(permissions.permissions);
  const tab = openTab(shown, search.tab);
  // Switching tab is a new entry, and the new tab starts with nothing of the
  // last one's: no search, no role, the first page.
  const setTab = (next: AccessTab) =>
    void navigate({ search: { tab: next === shown[0] ? undefined : next } });
  // The open tab's table, as the address holds it. Filters replace the entry
  // and start again at the first page; paging pushes one.
  const address: TabAddress = {
    search: search.search,
    role: roleFilter(projectRoles, search.role) || undefined,
    cursor: search.cursor,
    onSearch: (text) =>
      void navigate({
        search: (prev) => ({ ...prev, search: text, cursor: undefined }),
        replace: true,
      }),
    onRole: (role) =>
      void navigate({
        search: (prev) => ({ ...prev, role: role || undefined, cursor: undefined }),
        replace: true,
      }),
    onCursor: (cursor, replace) =>
      void navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
  };
  const addressOf = (value: AccessTab) => (value === tab ? address : closedAddress);
  const crumbs: Crumb[] = useMemo(() => [{ label: m.access_title() }], []);
  useHeader(crumbs);

  // A project keeps one non-temporary admin held by a user or by a group with
  // someone in it; the server refuses to drop the last one with last_admin.
  // Users and groups are separate tabs, each showing a page, so this is worked
  // out here across both kinds, from every member who holds `admin` (asked
  // for with `role=admin`, every page of it), never from a page on screen.
  // That query also returns people who hold it only through a group, and the
  // rows the organization grants; the direct, standing assignment is what
  // counts.
  const lastAdmin = useMemo(() => {
    const direct = admins
      .flatMap((list) => list.data)
      .filter(
        (member) =>
          !member.inherited &&
          member.subject.type !== 'identity' &&
          (member.subject.type !== 'group' || (member.group?.memberCount ?? 0) > 0) &&
          member.roles.some(
            (role) => assignmentSlug(role) === 'admin' && !role.isTemporary && !role.expired,
          ),
      );
    return direct.length === 1 ? direct[0].id : null;
  }, [admins]);

  return (
    <section className="space-y-4">
      <PageHeader title={m.access_title()} description={m.access_intro()} />

      <Tabs value={tab} onValueChange={(value) => setTab(value as AccessTab)}>
        <TabsList>
          {tabs.map((k, index) => (
            <TabsTab key={k.tab} value={k.tab} count={totals[index]?.data?.totalCount}>
              {k.label()}
            </TabsTab>
          ))}
          {mayReadRoles ? (
            <TabsTab value="roles" count={roles.data?.totalCount}>
              {m.access_tab_roles()}
            </TabsTab>
          ) : null}
        </TabsList>
        {tabs.map(({ tab: value, Tab }) => (
          <TabsPanel key={value} value={value}>
            <Tab project={ref} lastAdmin={lastAdmin} address={addressOf(value)} />
          </TabsPanel>
        ))}
        {mayReadRoles ? (
          <TabsPanel value="roles">
            <RolesTab project={ref} address={addressOf('roles')} />
          </TabsPanel>
        ) : null}
      </Tabs>
    </section>
  );
}
