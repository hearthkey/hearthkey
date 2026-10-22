import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { IdCardIcon, PlusIcon } from 'lucide-react';
import {
  Avatar,
  Badge,
  Button,
  Input,
  Pagination,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableRow,
} from '@/components/primitive';
import {
  addGroupMember,
  createGroup,
  deleteGroup,
  groupListQueryOptions,
  groupMemberPageQueryOptions,
  groupMembersQueryOptions,
  groupQueryOptions,
  identityListQueryOptions,
  removeGroupMember,
  scopedGroupQueryKey,
  searchDirectoryUsers,
  updateGroup,
} from '@/lib/api';
import type {
  CreateGroupRequest,
  Group,
  GroupMember,
  GroupReach,
  GroupSource,
  OrganizationScope,
  UserRef,
} from '@/lib/api';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';
import { AddGroupMemberDialog } from '../AddGroupMemberDialog';
import { ConfirmDialog } from '../ConfirmDialog';
import { GroupFormDialog } from '../GroupFormDialog';
import { RoleChips } from '../RoleChips';

// Groups, as the instance's group pages and an organization's Groups tab
// both draw them: a list with member counts at the left, and one group's page
// at the right. A scope sends every call to the organization's own groups.

export interface GroupListProps {
  /** Absent: the instance's groups. Present: one organization's. */
  scope?: OrganizationScope;
  /** A row: a link to that group's page, which marks itself active. */
  link: (group: Group, className: string, children: ReactNode) => ReactNode;
  /** After New made one: where to go. */
  onCreated: (group: Group) => void;
  /** Whether the caller may make one here. */
  mayCreate?: boolean;
  /** Beside New when something turns it off (organizations turned off): why. */
  createRefusal?: ReactNode;
  /** The pane's heading: the page's own on the instance's page, a section's inside a tab. */
  heading?: 'h1' | 'h2';
}

/** The list pane: every group in the scope with its member count, and New. */
export function GroupList({
  scope,
  link,
  onCreated,
  mayCreate = true,
  createRefusal,
  heading: Heading = 'h1',
}: GroupListProps) {
  const { data: groups } = useSuspenseQuery(groupListQueryOptions(scope));
  const queryClient = useQueryClient();
  const [creating, setCreating] = useState(false);
  // Bumped each time "New" opens, so the dialog remounts with blank fields
  // rather than keeping what was last typed or last created.
  const [session, setSession] = useState(0);

  const create = useMutation({
    mutationFn: (input: CreateGroupRequest) => createGroup(input, scope),
    onSuccess: async (group: Group) => {
      setCreating(false);
      await queryClient.invalidateQueries({ queryKey: groupListQueryOptions(scope).queryKey });
      onCreated(group);
    },
  });

  return (
    <aside className="w-full shrink-0 rounded-lg border border-border bg-container lg:w-64">
      <div className="flex items-center gap-2 border-b border-border px-3 py-2.5">
        <Heading className="flex-1 text-sm font-semibold">{m.groups_title()}</Heading>
        {mayCreate ? (
          <Button
            size="sm"
            isDisabled={!!createRefusal}
            onClick={() => {
              setSession((n) => n + 1);
              setCreating(true);
            }}
          >
            <PlusIcon />
            {m.groups_new()}
          </Button>
        ) : null}
      </div>
      {mayCreate && createRefusal ? (
        <div className="border-b border-border px-3 py-2">{createRefusal}</div>
      ) : null}
      {groups.length === 0 ? (
        <p className="px-3 py-4 text-sm text-accent">{m.groups_empty()}</p>
      ) : (
        <nav aria-label={m.groups_title()} className="p-1.5">
          {groups.map((g) => (
            <div key={g.id}>
              {link(
                g,
                'flex items-center gap-2 rounded-md px-2.5 py-1.5 text-sm text-foreground hover:bg-foreground/5 data-[status=active]:bg-foreground/10 data-[status=active]:font-medium',
                <>
                  <bdi className="min-w-0 flex-1 truncate">{g.name}</bdi>
                  <span className="text-xs text-accent">{g.memberCount}</span>
                </>,
              )}
            </div>
          ))}
        </nav>
      )}
      <GroupFormDialog
        key={session}
        isOpen={creating}
        onOpenChange={setCreating}
        isPending={create.isPending}
        error={create.error}
        onSubmit={(values) => create.mutate(values)}
      />
    </aside>
  );
}

/** The members table's part of its page's address, and how to change it. */
export interface GroupDetailAddress {
  search?: string;
  cursor?: string;
  /** Replaces the entry with this search text, back at the first page. */
  onSearch: (text: string | undefined) => void;
  /** Moves to the page `cursor` starts, pushing an entry unless `replace`. */
  onCursor: (cursor: string | undefined, replace: boolean) => void;
}

export interface GroupDetailProps {
  scope?: OrganizationScope;
  id: string;
  address: GroupDetailAddress;
  /** After a rename changed the slug: where the group's page is now. */
  onRenamed: (slug: string) => void;
  /** After it was deleted. */
  onDeleted: () => void;
  /** Whether the caller may change and delete it; its members follow `edit`. */
  may?: { edit: boolean; delete: boolean };
  /** Names the group in the header's path: the page's own, not a tab's part. */
  ownsHeader?: boolean;
}

function sourceLabel(source: GroupSource): string {
  if (source === 'oidc') return m.groups_source_oidc();
  if (source === 'scim') return m.groups_source_scim();
  if (source === 'ldap') return m.groups_source_ldap();
  return source;
}

/**
 * One group's page: its name, slug and description; its members, a paged
 * table searched on the server; and, read-only, what it reaches. A group a
 * directory owns is read-only here, and says so.
 */
export function GroupDetail({
  scope,
  id,
  address,
  onRenamed,
  onDeleted,
  may = { edit: true, delete: true },
  ownsHeader = true,
}: GroupDetailProps) {
  const { data: group } = useSuspenseQuery(groupQueryOptions(id, scope));
  // The search box belongs to the group it was typed in.
  const [search, setSearch] = useSearchBox(address.search, address.onSearch, { scope: id });
  const typed = address.search ?? '';
  const { data: page, pagination } = usePagination(
    { filters: { search: typed }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => groupMemberPageQueryOptions(id, params, scope),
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

  const crumbs = useMemo(() => [{ label: <bdi>{group.name}</bdi> }], [group.name]);

  const isLocal = group.source === 'local';
  const canEdit = isLocal && may.edit;
  const canDelete = isLocal && may.delete;
  const listKey = groupListQueryOptions(scope).queryKey;
  const invalidateGroups = () => queryClient.invalidateQueries({ queryKey: listKey });
  // The group itself too: its member count heads the members card.
  const invalidateMembers = () =>
    queryClient.invalidateQueries({ queryKey: scopedGroupQueryKey(id, scope) });

  const save = useMutation({
    mutationFn: (values: { name: string; slug: string; description: string }) => {
      const input: { name?: string; slug?: string; description?: string } = {};
      if (values.name !== group.name) input.name = values.name;
      if (values.slug !== group.slug) input.slug = values.slug;
      if (values.description !== group.description) input.description = values.description;
      return Object.keys(input).length ? updateGroup(id, input, scope) : Promise.resolve(group);
    },
    onSuccess: async (saved) => {
      setEditing(false);
      await Promise.all([invalidateGroups(), invalidateMembers()]);
      if (saved.slug !== group.slug) onRenamed(saved.slug);
    },
  });

  const remove = useMutation({
    mutationFn: () => deleteGroup(id, scope),
    onSuccess: async () => {
      setDeleting(false);
      await invalidateGroups();
      onDeleted();
    },
  });

  const removeMember = useMutation({
    mutationFn: (memberId: string) => removeGroupMember(id, memberId, scope),
    onMutate: (memberId) => setRemovingId(memberId),
    onSuccess: () => Promise.all([invalidateMembers(), invalidateGroups()]),
    onSettled: () => setRemovingId(null),
  });

  const addUser = (userId: string) =>
    addGroupMember(id, { type: 'user', id: userId }, scope).then(() =>
      Promise.all([invalidateMembers(), invalidateGroups()]),
    );
  const addIdentity = (identityId: string) =>
    addGroupMember(id, { type: 'identity', id: identityId }, scope).then(() =>
      Promise.all([invalidateMembers(), invalidateGroups()]),
    );

  // The add dialog offers the identities not in the group yet, which takes
  // every identity and every member, not a page of either: read only while
  // it is open.
  const identities = useQuery({ ...identityListQueryOptions(scope), enabled: adding });
  const allMembers = useQuery({ ...groupMembersQueryOptions(id, scope), enabled: adding });
  const availableIdentities = (identities.data ?? []).filter(
    (i) => !(allMembers.data ?? []).some((member) => member.identity?.id === i.id),
  );

  return (
    <div className="space-y-4">
      {ownsHeader ? <HeaderCrumbs crumbs={crumbs} /> : null}
      {!isLocal ? (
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
            {/* On the instance's page, a group an organization owns says whose it is. */}
            {!scope && group.organization ? (
              <Badge variant="outline" className="font-normal">
                <Rich
                  text={m.groups_owned_by({ organization: group.organization.name })}
                  tags={{ org: (s) => s }}
                />
              </Badge>
            ) : null}
          </h2>
          {group.description ? (
            <p className="text-[15px] text-accent">{group.description}</p>
          ) : null}
        </div>
        {canEdit || canDelete ? (
          <div className="flex gap-2">
            {canEdit ? (
              <Button size="sm" onClick={() => setEditing(true)}>
                {m.groups_edit()}
              </Button>
            ) : null}
            {canDelete ? (
              <Button size="sm" variant="danger" onClick={() => setDeleting(true)}>
                {m.common_delete()}
              </Button>
            ) : null}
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
            {canEdit ? (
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
                    canWrite={canEdit}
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
                // A project reached both directly and through the organization is two rows.
                group.projects.map((reach) => (
                  <ReachRow key={`${reach.id}:${reach.inherited}`} reach={reach} />
                ))
              )}
              {/* An organization's group holds no instance role. */}
              {scope || group.organization ? null : (
                <TableRow>
                  <TableCell className="text-accent">{m.groups_reaches_instance_role()}</TableCell>
                  <TableCell className="text-accent">
                    {group.instanceRole
                      ? roleName(group.instanceRole)
                      : m.groups_reaches_instance_role_none()}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
          <p className="border-t border-border px-4 py-2.5 text-xs text-accent">
            {m.groups_reaches_hint()}
            {group.projects.some((r) => r.inherited) ? (
              <> {m.groups_reaches_inherited_hint()}</>
            ) : null}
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

/** Owns the header's path while it is mounted. */
function HeaderCrumbs({ crumbs }: { crumbs: Crumb[] }) {
  useHeader(crumbs);
  return null;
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

function UserPrincipal({ person }: { person: UserRef }) {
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
        <span className="flex flex-wrap items-center gap-2">
          <bdi>{reach.name}</bdi>
          {reach.inherited ? (
            <Badge variant="shaded">
              <Rich
                text={m.groups_reaches_inherited({ organization: reach.organization?.name ?? '' })}
                tags={{ org: (s) => s }}
              />
            </Badge>
          ) : null}
        </span>
      </TableCell>
      <TableCell>
        {/* No project roles list here to name a custom role by; RoleChips falls
            back to its slug, same as this page always showed one. */}
        <RoleChips assignments={reach.roles} roles={[]} />
      </TableCell>
    </TableRow>
  );
}
