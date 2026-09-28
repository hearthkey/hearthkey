import { useMemo, useState } from 'react';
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
import { PrincipalLabel, RoleChips } from '@/components/platform';
import {
  directoryQueryOptions,
  membershipsQueryOptions,
  permissionsQueryOptions,
  projectRolesQueryOptions,
} from '@/lib/api';
import type { DirectoryUser, Membership } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination } from '@/lib/pagination';
import { m } from '@/paraglide/messages';
import { AddMemberDialog } from '../AddMemberDialog';
import type { Candidate } from '../AddMemberDialog';
import { ActionsCell, PrivilegesCell, ThroughCell } from '../MemberCells';
import { MemberPanels } from '../MemberPanels';
import type { MemberPanel } from '../MemberPanels';
import { MemberToolbar } from '../MemberToolbar';
import { memberName, narrow } from '../members';

/** The users who are members of the project, and adding one from the directory. */
export function UsersTab({ project, lastAdmin }: { project: string; lastAdmin: string | null }) {
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const { data: roles } = useSuspenseQuery(projectRolesQueryOptions(project));
  const { data: memberships } = useSuspenseQuery(membershipsQueryOptions(project, 'user'));
  const [search, setSearch] = useState('');
  const [role, setRole] = useState('');
  const [isAdding, setIsAdding] = useState(false);
  const [panel, setPanel] = useState<MemberPanel>(null);

  const may = (action: string) => can(permissions.permissions, 'member', action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges (D09, D10).
  const mayAdd = may('create') && may('grant-privileges');
  const rows = useMemo(
    () => narrow(memberships, search, role, (membership) => [membership.user?.name]),
    [memberships, search, role],
  );
  const page = usePagination(rows, JSON.stringify([search, role]));

  return (
    <>
      <MemberToolbar
        searchLabel={m.access_search_users()}
        search={search}
        onSearch={setSearch}
        roles={roles}
        role={role}
        onRole={setRole}
      >
        {mayAdd ? (
          <Button variant="primary" onClick={() => setIsAdding(true)}>
            <PlusIcon />
            {m.access_add_user()}
          </Button>
        ) : null}
      </MemberToolbar>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.access_column_user()}</TableHead>
            <TableHead>{m.access_column_roles()}</TableHead>
            <TableHead>{m.access_column_privileges()}</TableHead>
            <TableHead>{m.access_column_through()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.length === 0 ? (
            <TableEmpty colSpan={5}>
              {memberships.length === 0 ? m.access_empty_users() : m.access_empty_filtered()}
            </TableEmpty>
          ) : (
            page.items.map((membership) => (
              <TableRow key={membership.id}>
                <TableCell>
                  <PrincipalLabel
                    kind="user"
                    name={memberName(membership)}
                    photoUrl={membership.user?.photoUrl}
                    status={membership.user?.status}
                  />
                </TableCell>
                <TableCell>
                  <RoleChips assignments={membership.roles} roles={roles} />
                </TableCell>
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
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...page} />

      {isAdding ? (
        <AddMemberDialog
          project={project}
          kind="user"
          title={m.access_add_user()}
          roles={roles}
          picker={(chosen, onChoose) => (
            <DirectoryPicker members={memberships} chosen={chosen} onChoose={onChoose} />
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
  members,
  chosen,
  onChoose,
}: {
  members: Membership[];
  chosen: Candidate | null;
  onChoose: (candidate: Candidate | null) => void;
}) {
  const [search, setSearch] = useState('');
  const [person, setPerson] = useState<DirectoryUser | null>(null);
  const query = search.trim();
  const directory = useQuery({ ...directoryQueryOptions(query), enabled: query.length > 1 });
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
      <Combobox<DirectoryUser>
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
            {(item: DirectoryUser) => (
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
