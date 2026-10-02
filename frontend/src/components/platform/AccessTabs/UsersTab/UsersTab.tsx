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
  FieldDescription,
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
  directoryUsersQueryOptions,
  membershipPageQueryOptions,
  membershipsQueryOptions,
  permissionsQueryOptions,
  rolesQueryOptions,
} from '@/lib/api';
import type { AccessScope, UserRef } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { m } from '@/paraglide/messages';
import { AddMemberDialog } from '../AddMemberDialog';
import type { Candidate } from '../AddMemberDialog';
import {
  ActionsCell,
  InheritedMark,
  MemberRows,
  PrivilegesCell,
  ThroughCell,
} from '../MemberCells';
import { MemberPanels } from '../MemberPanels';
import type { MemberPanel } from '../MemberPanels';
import { MemberToolbar } from '../MemberToolbar';
import { membershipRoles, useAccessExtension } from '../extension';
import { memberName } from '../members';
import type { TabAddress } from '../members';

/** The users who are members of the project, and adding one from the directory. */
export function UsersTab({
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

  const may = (action: string) => can(permissions.permissions, 'member', action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges.
  const mayAdd = may('create') && may('grant-privileges');
  // The server narrows by the search text and the role, a role held
  // through a group included, so a match on a later page is never missed.
  const { data: page, pagination } = usePagination(
    { filters: { search: typed, role }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => membershipPageQueryOptions(project, 'user', params),
    (d) => d.items.length,
  );

  return (
    <>
      <MemberToolbar
        searchLabel={m.access_search_users()}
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
              {m.access_add_user()}
            </Button>
          </span>
        ) : null}
      </MemberToolbar>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.access_column_user()}</TableHead>
            <TableHead>{m.access_column_email()}</TableHead>
            <TableHead>{m.access_column_roles()}</TableHead>
            {columns.map((column) => (
              <TableHead key={column.key}>{column.header}</TableHead>
            ))}
            <TableHead>{m.access_column_privileges()}</TableHead>
            <TableHead>{m.access_column_through()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={6 + columns.length}>
              {typed !== '' || role !== ''
                ? m.access_empty_filtered()
                : extension
                  ? m.org_access_empty_users()
                  : m.access_empty_users()}
            </TableEmpty>
          ) : (
            <MemberRows items={page.items} colSpan={6 + columns.length}>
              {(membership) => (
                <TableRow key={membership.id}>
                  <TableCell>
                    <span className="flex items-center gap-2">
                      <PrincipalLabel
                        kind="user"
                        name={memberName(membership)}
                        photoUrl={membership.user?.photoUrl}
                        status={membership.user?.status}
                      />
                      <InheritedMark membership={membership} />
                    </span>
                  </TableCell>
                  <TableCell dir="ltr" className="text-accent">
                    {membership.user?.email}
                  </TableCell>
                  <TableCell>
                    <RoleChips assignments={membership.roles} roles={roles} />
                  </TableCell>
                  {columns.map((column) => (
                    <TableCell key={column.key}>{column.cell(membership)}</TableCell>
                  ))}
                  <PrivilegesCell membership={membership} />
                  <ThroughCell membership={membership} />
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
          kind="user"
          title={m.access_add_user()}
          roles={roles}
          picker={(chosen, onChoose) => (
            <DirectoryPicker project={project} chosen={chosen} onChoose={onChoose} />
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

/** Finding a person in the directory, which is the one place an email is shown. */
function DirectoryPicker({
  project,
  chosen,
  onChoose,
}: {
  project: AccessScope;
  chosen: Candidate | null;
  onChoose: (candidate: Candidate | null) => void;
}) {
  // Who is in already, to leave out: every one of them, not the page on screen.
  const members = useQuery(membershipsQueryOptions(project, 'user')).data ?? [];
  const [search, setSearch] = useState('');
  const [person, setPerson] = useState<UserRef | null>(null);
  const query = search.trim();
  const directory = useQuery({ ...directoryUsersQueryOptions(query), enabled: query.length > 1 });
  const found = (directory.data ?? []).filter(
    (candidate) => !members.some((member) => member.subject.id === candidate.id),
  );
  // The chosen person stays an item while the field shows their name, so the
  // search that name starts never drops them.
  const items = person && !found.some(({ id }) => id === person.id) ? [person, ...found] : found;

  return (
    <Field>
      <FieldLabel htmlFor="add-search" hint={m.access_add_search_hint()}>
        {m.access_add_search_label()}
      </FieldLabel>
      <Combobox<UserRef>
        items={items}
        filter={null}
        value={chosen?.id === person?.id ? person : null}
        onValueChange={(value) => {
          setPerson(value);
          onChoose(value && { id: value.id, name: value.name });
        }}
        inputValue={search}
        onInputValueChange={setSearch}
        itemToStringLabel={(value) => value.name}
        isItemEqualToValue={(item, value) => item.id === value.id}
      >
        <ComboboxInput id="add-search" autoComplete="off" />
        <ComboboxContent>
          <ComboboxEmpty>
            {query.length < 2 ? (
              m.access_add_search_prompt()
            ) : directory.isPending ? (
              <Spinner className="text-accent" />
            ) : (
              m.access_add_search_empty()
            )}
          </ComboboxEmpty>
          <ComboboxList>
            {(item: UserRef) => (
              <ComboboxItem key={item.id} value={item}>
                <bdi className="truncate">{item.name}</bdi>
                <bdi dir="ltr" className="truncate text-xs text-muted">
                  {item.email}
                </bdi>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {person && chosen?.id === person.id ? (
        <FieldDescription>
          <bdi dir="ltr">{person.email}</bdi>
        </FieldDescription>
      ) : null}
    </Field>
  );
}
