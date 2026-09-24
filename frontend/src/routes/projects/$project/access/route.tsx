import { useMemo, useState } from 'react';
import type { ComponentType } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useSuspenseQueries, useSuspenseQuery } from '@tanstack/react-query';
import { Spinner, Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { PageHeader } from '@/components/platform';
import {
  assignmentSlug,
  membershipsQueryOptions,
  permissionsQueryOptions,
  projectRolesQueryOptions,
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
import { UsersTab } from './-components/UsersTab';

/**
 * A tab: one kind of member, and the subject its permissions are keyed by. The
 * words are functions, not strings: a message read at module scope would be
 * frozen in whatever locale happened to be current when the file loaded.
 */
interface Kind {
  kind: MemberKind;
  subject: string;
  label: () => string;
  Tab: ComponentType<{ project: string; lastAdmin: string | null }>;
}

const kinds: Kind[] = [
  {
    kind: 'user',
    subject: 'member',
    label: () => m.access_tab_users(),
    Tab: UsersTab,
  },
  {
    kind: 'identity',
    subject: 'identity',
    label: () => m.access_tab_identities(),
    Tab: IdentitiesTab,
  },
  {
    kind: 'group',
    subject: 'groups',
    label: () => m.access_tab_groups(),
    Tab: GroupsTab,
  },
];

/** A tab the caller cannot read is not shown, and its list is not asked for. */
const readableKinds = (permissions: Rule[]) =>
  kinds.filter((k) => can(permissions, k.subject, 'read'));

export const Route = createFileRoute('/projects/$project/access')({
  beforeLoad: ({ context, params }) =>
    requireProjectAccess(context.queryClient, params.project, 'member', 'read'),
  loader: async ({ context, params }) => {
    const permissions = await context.queryClient.ensureQueryData(
      permissionsQueryOptions(params.project),
    );
    await Promise.all([
      context.queryClient.ensureQueryData(projectRolesQueryOptions(params.project)),
      ...readableKinds(permissions.permissions).map((k) =>
        context.queryClient.ensureQueryData(membershipsQueryOptions(params.project, k.kind)),
      ),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: AccessPage,
});

function AccessPage() {
  const { project: ref } = Route.useParams();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(ref));
  const tabs = useMemo(() => readableKinds(permissions.permissions), [permissions.permissions]);
  const lists = useSuspenseQueries({
    queries: tabs.map((k) => membershipsQueryOptions(ref, k.kind)),
  });
  const [tab, setTab] = useState<MemberKind>(tabs[0]?.kind ?? 'user');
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

      <Tabs value={tab} onValueChange={(value) => setTab(value as MemberKind)}>
        <TabsList>
          {tabs.map((k, index) => (
            <TabsTab key={k.kind} value={k.kind} count={lists[index].data.length}>
              {k.label()}
            </TabsTab>
          ))}
        </TabsList>
        {tabs.map(({ kind, Tab }) => (
          <TabsPanel key={kind} value={kind}>
            <Tab project={ref} lastAdmin={lastAdmin} />
          </TabsPanel>
        ))}
      </Tabs>
    </section>
  );
}
