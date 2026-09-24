import { useMemo, useState } from 'react';
import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Button,
  Field,
  FieldDescription,
  FieldLabel,
  Input,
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
import type { Membership } from '@/lib/api';
import { can } from '@/lib/can';
import { m } from '@/paraglide/messages';
import { AddMemberDialog } from '../AddMemberDialog';
import type { Candidate } from '../AddMemberDialog';
import { Choices } from '../Choices';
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
            rows.map((membership) => (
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

      {isAdding ? (
        <AddMemberDialog
          project={project}
          kind="user"
          title={m.access_add_title()}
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
  onChoose: (candidate: Candidate) => void;
}) {
  const [search, setSearch] = useState('');
  const directory = useQuery({
    ...directoryQueryOptions(search.trim()),
    enabled: search.trim().length > 1,
  });

  return (
    <Field>
      <FieldLabel htmlFor="add-search" hint={m.access_add_search_hint()}>
        {m.access_add_search_label()}
      </FieldLabel>
      <Input
        id="add-search"
        value={search}
        autoComplete="off"
        onChange={(event) => setSearch(event.target.value)}
      />
      {search.trim().length < 2 ? (
        <FieldDescription>{m.access_add_search_prompt()}</FieldDescription>
      ) : (
        <Choices
          empty={m.access_add_search_empty()}
          isPending={directory.isPending}
          options={(directory.data ?? [])
            .filter((person) => !members.some((member) => member.subject.id === person.id))
            .map((person) => ({ id: person.id, name: person.name, note: person.email }))}
          chosen={chosen?.id}
          onChoose={onChoose}
        />
      )}
    </Field>
  );
}
