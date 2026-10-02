import { useState } from 'react';
import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Button,
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  Field,
  FieldLabel,
  Pagination,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { PrincipalLabel } from '../../PrincipalLabel';
import { RoleChips } from '../../RoleChips';
import {
  groupListQueryOptions,
  groupsQueryOptions,
  isOrganizationScope,
  membershipPageQueryOptions,
  membershipsQueryOptions,
  permissionsQueryOptions,
  rolesQueryOptions,
} from '@/lib/api';
import type { AccessScope, Group } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { m } from '@/paraglide/messages';
import { AddMemberDialog } from '../AddMemberDialog';
import type { Candidate } from '../AddMemberDialog';
import { ActionsCell, InheritedMark, MemberRows, PrivilegesCell } from '../MemberCells';
import { MemberPanels } from '../MemberPanels';
import type { MemberPanel } from '../MemberPanels';
import { MemberToolbar } from '../MemberToolbar';
import { membershipRoles, useAccessExtension } from '../extension';
import { memberName } from '../members';
import type { TabAddress } from '../members';

/** The instance groups that are members of the project, and adding one. */
export function GroupsTab({
  project,
  lastAdmin,
  address,
}: {
  project: AccessScope;
  lastAdmin: string | null;
  address: TabAddress;
}) {
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const extension = useAccessExtension();
  const roles = membershipRoles(project, useSuspenseQuery(rolesQueryOptions(project)).data);
  const columns = extension?.columns ?? [];
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  const typed = address.search ?? '';
  const role = address.role ?? '';
  const [isAdding, setIsAdding] = useState(false);
  const [panel, setPanel] = useState<MemberPanel>(null);

  const may = (action: string) => can(permissions.permissions, 'groups', action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges.
  const mayAdd = may('create') && may('grant-privileges');
  // The server narrows by the search text and the role, a role held
  // through a group included, so a match on a later page is never missed.
  const { data: page, pagination } = usePagination(
    { filters: { search: typed, role }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => membershipPageQueryOptions(project, 'group', params),
    (d) => d.items.length,
  );

  return (
    <>
      <MemberToolbar
        searchLabel={m.access_search_groups()}
        search={search}
        onSearch={setSearch}
        roles={roles}
        role={role}
        onRole={address.onRole}
      >
        {mayAdd ? (
          <span className="flex items-center gap-3">
            {extension?.growthRefusal}
            <Button
              variant="primary"
              isDisabled={!!extension?.growthRefusal}
              onClick={() => setIsAdding(true)}
            >
              <PlusIcon />
              {m.access_add_group()}
            </Button>
          </span>
        ) : null}
      </MemberToolbar>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.access_column_group()}</TableHead>
            <TableHead>{m.access_column_roles()}</TableHead>
            {columns.map((column) => (
              <TableHead key={column.key}>{column.header}</TableHead>
            ))}
            <TableHead>{m.access_column_privileges()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={4 + columns.length}>
              {typed !== '' || role !== ''
                ? m.access_empty_filtered()
                : extension
                  ? m.org_access_empty_groups()
                  : m.access_empty_groups()}
            </TableEmpty>
          ) : (
            <MemberRows items={page.items} colSpan={4 + columns.length}>
              {(membership) => (
                <TableRow key={membership.id}>
                  <TableCell>
                    <span className="flex items-center gap-2">
                      <PrincipalLabel
                        kind="group"
                        name={memberName(membership)}
                        slug={membership.group?.slug}
                        memberCount={membership.group?.memberCount}
                      />
                      <InheritedMark membership={membership} />
                    </span>
                  </TableCell>
                  <TableCell>
                    <RoleChips assignments={membership.roles} roles={roles} />
                  </TableCell>
                  {columns.map((column) => (
                    <TableCell key={column.key}>{column.cell(membership)}</TableCell>
                  ))}
                  <PrivilegesCell membership={membership} />
                  <ActionsCell
                    membership={membership}
                    isLastAdmin={membership.id === lastAdmin}
                    mayGrant={may('grant-privileges')}
                    mayRemove={may('delete')}
                    onOpen={setPanel}
                  />
                </TableRow>
              )}
            </MemberRows>
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      {isAdding ? (
        <AddMemberDialog
          project={project}
          kind="group"
          title={m.access_add_group_title()}
          roles={roles}
          picker={(chosen, onChoose) => (
            <GroupPicker project={project} chosen={chosen} onChoose={onChoose} />
          )}
          onClose={() => setIsAdding(false)}
        />
      ) : null}
      <MemberPanels
        project={project}
        panel={panel}
        lastAdmin={lastAdmin}
        onClose={() => setPanel(null)}
      />
    </>
  );
}

/** The instance's groups that are not members yet. */
function GroupPicker({
  project,
  chosen,
  onChoose,
}: {
  project: AccessScope;
  chosen: Candidate | null;
  onChoose: (candidate: Candidate | null) => void;
}) {
  // Who is in already, to leave out: every one of them, not the page on screen.
  const members = useQuery(membershipsQueryOptions(project, 'group')).data ?? [];
  // An organization offers its own groups; a project, the instance's.
  const groups = useQuery(
    isOrganizationScope(project) ? groupListQueryOptions(project) : groupsQueryOptions,
  );
  const [search, setSearch] = useState('');
  const offered = (groups.data ?? []).filter(
    (group) => !members.some((member) => member.subject.id === group.id),
  );
  const group = offered.find(({ id }) => id === chosen?.id) ?? null;

  return (
    <Field>
      <FieldLabel htmlFor="add-group">{m.access_add_group_label()}</FieldLabel>
      <Combobox<Group>
        items={offered}
        value={group}
        onValueChange={(value) => onChoose(value && { id: value.id, name: value.name })}
        inputValue={search}
        onInputValueChange={setSearch}
        itemToStringLabel={(value) => value.name}
        isItemEqualToValue={(item, value) => item.id === value.id}
        filter={(item, query) => {
          const q = query.trim().toLocaleLowerCase();
          return !q || item.name.toLocaleLowerCase().includes(q) || item.slug.includes(q);
        }}
      >
        <ComboboxInput id="add-group" autoComplete="off" />
        <ComboboxContent>
          <ComboboxEmpty>
            {groups.isPending ? (
              <Spinner className="text-accent" />
            ) : offered.length === 0 ? (
              m.access_add_group_empty()
            ) : (
              m.access_add_group_search_empty()
            )}
          </ComboboxEmpty>
          <ComboboxList>
            {(item: Group) => (
              <ComboboxItem key={item.id} value={item}>
                <bdi className="truncate">{item.name}</bdi>
                <bdi dir="ltr" className="truncate text-xs text-muted">
                  {item.slug}
                </bdi>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
    </Field>
  );
}
