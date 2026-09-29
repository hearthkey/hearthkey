import { useMemo, useState } from 'react';
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { IdCardIcon, PlusIcon } from 'lucide-react';
import {
  Avatar,
  Badge,
  Button,
  Input,
  Pagination,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableRow,
} from '@/components/primitive';
import {
  AddGroupMemberDialog,
  ConfirmDialog,
  GroupFormDialog,
  RoleChips,
} from '@/components/platform';
import {
  addGroupMember,
  deleteGroup,
  groupBySlug,
  groupKey,
  groupMemberPageQueryOptions,
  groupMembersQueryOptions,
  groupQueryOptions,
  groupsQueryOptions,
  identitiesQueryOptions,
  removeGroupMember,
  searchDirectoryUsers,
  updateGroup,
} from '@/lib/api';
import type { PersonRef, GroupMember, GroupReach, GroupSource } from '@/lib/api';
import { useHeader } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import {
  ensurePage,
  pagedSearch,
  storedPageSize,
  usePagination,
  useSearchBox,
} from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/admin/groups/$slug')({
  // The members table's page and search text are the address (P2 §9).
  validateSearch: (search: Record<string, unknown>): PagedSearch => pagedSearch(search),
  loaderDeps: ({ search }) => ({ search: search.search, cursor: search.cursor }),
  loader: async ({ context, params, deps, location }) => {
    const groups = await context.queryClient.ensureQueryData(groupsQueryOptions);
    const ref = groupBySlug(groups, params.slug);
    // Nothing here resolves the slug through the server: `GET /groups` already
    // named every one the caller may manage, so a slug missing from it never
    // exists (or existed and was deleted since), and the list is where to look.
    if (!ref) throw redirect({ to: '/admin/groups' });
    await Promise.all([
      context.queryClient.ensureQueryData(groupQueryOptions(ref.id)),
      ensurePage(
        context.queryClient.ensureQueryData(
          groupMemberPageQueryOptions(ref.id, {
            search: deps.search ?? '',
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: GroupDetailRoute,
});

function GroupDetailRoute() {
  const { slug } = Route.useParams();
  const { data: groups } = useSuspenseQuery(groupsQueryOptions);
  const ref = groupBySlug(groups, slug);
  // The loader already sent an unknown slug back to the list; this only
  // covers the render between a delete succeeding and that navigation landing.
  if (!ref) return null;
  return <GroupDetail id={ref.id} />;
}

function sourceLabel(source: GroupSource): string {
  if (source === 'oidc') return m.groups_source_oidc();
  if (source === 'scim') return m.groups_source_scim();
  if (source === 'ldap') return m.groups_source_ldap();
  return source;
}

function GroupDetail({ id }: { id: string }) {
  const { data: group } = useSuspenseQuery(groupQueryOptions(id));
  const address = Route.useSearch();
  const navigate = useNavigate();
  const moveTo = Route.useNavigate();
  // The search box belongs to the group it was typed in.
  const [search, setSearch] = useSearchBox(
    address.search,
    (text) =>
      moveTo({ search: (prev) => ({ ...prev, search: text, cursor: undefined }), replace: true }),
    { scope: id },
  );
  const typed = address.search ?? '';
  const { data: page, pagination } = usePagination(
    {
      filters: { search: typed },
      cursor: address.cursor,
      setCursor: (cursor, replace) => moveTo({ search: (prev) => ({ ...prev, cursor }), replace }),
    },
    (params) => groupMemberPageQueryOptions(id, params),
    (d) => d.items.length,
  );
  const queryClient = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [adding, setAdding] = useState(false);
  // Bumped each time "Add" opens, so the search dialog remounts empty rather
  // than keeping the previous search.
  const [addSession, setAddSession] = useState(0);
  const [removingId, setRemovingId] = useState<string | null>(null);

  useHeader(useMemo(() => [{ label: <bdi>{group.name}</bdi> }], [group.name]));

  const canWrite = group.source === 'local';
  const invalidateGroups = () => queryClient.invalidateQueries({ queryKey: ['groups'] });
  // The group itself too: its member count heads the members card.
  const invalidateMembers = () => queryClient.invalidateQueries({ queryKey: groupKey(id) });

  const save = useMutation({
    mutationFn: (values: { name: string; slug: string; description: string }) => {
      const input: { name?: string; slug?: string; description?: string } = {};
      if (values.name !== group.name) input.name = values.name;
      if (values.slug !== group.slug) input.slug = values.slug;
      if (values.description !== group.description) input.description = values.description;
      return Object.keys(input).length ? updateGroup(id, input) : Promise.resolve(group);
    },
    onSuccess: async (saved) => {
      setEditing(false);
      await Promise.all([
        invalidateGroups(),
        queryClient.invalidateQueries({ queryKey: groupKey(id) }),
      ]);
      if (saved.slug !== group.slug) {
        void navigate({ to: '/admin/groups/$slug', params: { slug: saved.slug }, replace: true });
      }
    },
  });

  const remove = useMutation({
    mutationFn: () => deleteGroup(id),
    onSuccess: async () => {
      setDeleting(false);
      await invalidateGroups();
      void navigate({ to: '/admin/groups' });
    },
  });

  const removeMember = useMutation({
    mutationFn: (memberId: string) => removeGroupMember(id, memberId),
    onMutate: (memberId) => setRemovingId(memberId),
    onSuccess: () => Promise.all([invalidateMembers(), invalidateGroups()]),
    onSettled: () => setRemovingId(null),
  });

  const addUser = (userId: string) =>
    addGroupMember(id, { type: 'user', id: userId }).then(() =>
      Promise.all([invalidateMembers(), invalidateGroups()]),
    );
  const addIdentity = (identityId: string) =>
    addGroupMember(id, { type: 'identity', id: identityId }).then(() =>
      Promise.all([invalidateMembers(), invalidateGroups()]),
    );

  // The add dialog offers the identities not in the group yet, which takes
  // every identity and every member, not a page of either: read only while
  // it is open.
  const identities = useQuery({ ...identitiesQueryOptions, enabled: adding });
  const allMembers = useQuery({ ...groupMembersQueryOptions(id), enabled: adding });
  const availableIdentities = (identities.data ?? []).filter(
    (i) => !(allMembers.data ?? []).some((member) => member.identity?.id === i.id),
  );

  return (
    <div className="space-y-4">
      {!canWrite ? (
        <div className="rounded-lg border border-border bg-container px-3 py-2 text-sm text-accent">
          {m.groups_read_only_banner({ source: sourceLabel(group.source) })}
        </div>
      ) : null}

      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="flex flex-wrap items-center gap-2 text-lg font-semibold">
            <bdi>{group.name}</bdi>
            <span dir="ltr" className="font-mono text-[13px] font-normal text-accent">
              {group.slug}
            </span>
          </h2>
          {group.description ? (
            <p className="text-[15px] text-accent">{group.description}</p>
          ) : null}
        </div>
        {canWrite ? (
          <div className="flex gap-2">
            <Button size="sm" onClick={() => setEditing(true)}>
              {m.groups_edit()}
            </Button>
            <Button size="sm" variant="danger" onClick={() => setDeleting(true)}>
              {m.common_delete()}
            </Button>
          </div>
        ) : null}
      </div>

      <div className="grid gap-4 md:grid-cols-2 md:items-start">
        <section className="rounded-lg border border-border bg-container">
          <div className="flex items-center gap-2 border-b border-border px-4 py-2.5">
            <h3 className="flex-1 text-sm font-semibold">
              {m.groups_members_title()}{' '}
              <span className="font-normal text-accent">{group.memberCount}</span>
            </h3>
            {canWrite ? (
              <Button
                size="sm"
                onClick={() => {
                  setAddSession((n) => n + 1);
                  setAdding(true);
                }}
              >
                <PlusIcon />
                {m.groups_members_add()}
              </Button>
            ) : null}
          </div>
          {group.memberCount > 0 ? (
            <div className="border-b border-border px-4 py-2.5">
              <Input
                type="search"
                size="sm"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={m.groups_members_search()}
                aria-label={m.groups_members_search()}
              />
            </div>
          ) : null}
          <Table containerClassName="rounded-none border-0">
            <TableBody>
              {page.items.length === 0 ? (
                <TableEmpty colSpan={2}>
                  {typed === '' ? m.groups_members_empty() : m.groups_members_empty_filtered()}
                </TableEmpty>
              ) : (
                page.items.map((member) => (
                  <MemberRow
                    key={member.id}
                    member={member}
                    canWrite={canWrite}
                    isRemoving={removingId === member.id}
                    onRemove={() => removeMember.mutate(member.id)}
                  />
                ))
              )}
            </TableBody>
          </Table>
          <Pagination {...pagination} className="mt-0 border-t border-border px-4 py-2" />
        </section>

        <section className="rounded-lg border border-border bg-container">
          <div className="border-b border-border px-4 py-2.5">
            <h3 className="text-sm font-semibold">{m.groups_reaches_title()}</h3>
          </div>
          <Table containerClassName="rounded-none border-0">
            <TableBody>
              {group.projects.length === 0 ? (
                <TableRow>
                  <TableCell colSpan={2} className="text-accent">
                    {m.groups_reaches_empty()}
                  </TableCell>
                </TableRow>
              ) : (
                group.projects.map((reach) => <ReachRow key={reach.id} reach={reach} />)
              )}
              <TableRow>
                <TableCell className="text-accent">{m.groups_reaches_instance_role()}</TableCell>
                <TableCell className="text-accent">
                  {group.instanceRole
                    ? roleName(group.instanceRole)
                    : m.groups_reaches_instance_role_none()}
                </TableCell>
              </TableRow>
            </TableBody>
          </Table>
          <p className="border-t border-border px-4 py-2.5 text-xs text-accent">
            {m.groups_reaches_hint()}
          </p>
        </section>
      </div>

      <GroupFormDialog
        key={group.id}
        isOpen={editing}
        onOpenChange={setEditing}
        group={group}
        isPending={save.isPending}
        error={save.error}
        onSubmit={(values) => save.mutate(values)}
      />
      <ConfirmDialog
        isOpen={deleting}
        onOpenChange={setDeleting}
        onConfirm={() => remove.mutate()}
        title={
          <Rich
            text={m.groups_delete_confirm_title({ name: group.name })}
            tags={{ name: (s) => s }}
          />
        }
        description={m.groups_delete_confirm_description()}
        confirmLabel={m.common_delete()}
        isPending={remove.isPending}
        error={remove.error}
      />
      <AddGroupMemberDialog
        key={addSession}
        isOpen={adding}
        onOpenChange={setAdding}
        identities={availableIdentities}
        onSearchUsers={searchDirectoryUsers}
        onAddUser={addUser}
        onAddIdentity={addIdentity}
      />
    </div>
  );
}

function MemberRow({
  member,
  canWrite,
  isRemoving,
  onRemove,
}: {
  member: GroupMember;
  canWrite: boolean;
  isRemoving: boolean;
  onRemove: () => void;
}) {
  return (
    <TableRow>
      <TableCell>
        {member.user ? (
          <UserPrincipal person={member.user} />
        ) : member.identity ? (
          <IdentityPrincipal identity={member.identity} />
        ) : null}
      </TableCell>
      <TableCell variant="action">
        {canWrite ? (
          <Button variant="ghost" size="sm" onClick={onRemove} isPending={isRemoving}>
            {m.groups_members_remove()}
          </Button>
        ) : null}
      </TableCell>
    </TableRow>
  );
}

function UserPrincipal({ person }: { person: PersonRef }) {
  return (
    <span className="inline-flex items-center gap-2">
      <Avatar name={person.name} photoUrl={person.photoUrl} size="sm" />
      <bdi>{person.name}</bdi>
      {person.status === 'invited' ? (
        <Badge variant="info">{m.groups_member_status_invited()}</Badge>
      ) : null}
      {person.status === 'disabled' ? (
        <Badge variant="shaded">{m.groups_member_status_disabled()}</Badge>
      ) : null}
    </span>
  );
}

function IdentityPrincipal({ identity }: { identity: { id: string; name: string } }) {
  return (
    <span className="inline-flex items-center gap-2">
      <Avatar name={identity.name} size="sm" shape="square">
        <IdCardIcon className="size-3.5" />
      </Avatar>
      <span dir="ltr" className="font-mono text-[13px]">
        {identity.name}
      </span>
      <Badge>{m.groups_member_badge_identity()}</Badge>
    </span>
  );
}

function ReachRow({ reach }: { reach: GroupReach }) {
  return (
    <TableRow>
      <TableCell>
        <bdi>{reach.name}</bdi>
      </TableCell>
      <TableCell>
        {/* No project roles list here to name a custom role by; RoleChips falls
            back to its slug, same as this page always showed one. */}
        <RoleChips assignments={reach.roles} roles={[]} />
      </TableCell>
    </TableRow>
  );
}
