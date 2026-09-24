import { useMemo, useState } from 'react';
import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Button,
  Field,
  FieldLabel,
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
  identitiesQueryOptions,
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

/** The machine identities that are members of the project, and adding one. */
export function IdentitiesTab({
  project,
  lastAdmin,
}: {
  project: string;
  lastAdmin: string | null;
}) {
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const { data: roles } = useSuspenseQuery(projectRolesQueryOptions(project));
  const { data: memberships } = useSuspenseQuery(membershipsQueryOptions(project, 'identity'));
  const [search, setSearch] = useState('');
  const [role, setRole] = useState('');
  const [isAdding, setIsAdding] = useState(false);
  const [panel, setPanel] = useState<MemberPanel>(null);

  const may = (action: string) => can(permissions.permissions, 'identity', action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges (D09, D10).
  const mayAdd = may('create') && may('grant-privileges');
  const rows = useMemo(
    () => narrow(memberships, search, role, (membership) => [membership.identity?.name]),
    [memberships, search, role],
  );

  return (
    <>
      <MemberToolbar
        searchLabel={m.access_search_identities()}
        search={search}
        onSearch={setSearch}
        roles={roles}
        role={role}
        onRole={setRole}
      >
        {mayAdd ? (
          <Button variant="primary" onClick={() => setIsAdding(true)}>
            <PlusIcon />
            {m.access_add_identity()}
          </Button>
        ) : null}
      </MemberToolbar>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.access_column_identity()}</TableHead>
            <TableHead>{m.access_column_roles()}</TableHead>
            <TableHead>{m.access_column_privileges()}</TableHead>
            <TableHead>{m.access_column_through()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.length === 0 ? (
            <TableEmpty colSpan={5}>
              {memberships.length === 0 ? m.access_empty_identities() : m.access_empty_filtered()}
            </TableEmpty>
          ) : (
            rows.map((membership) => (
              <TableRow key={membership.id}>
                <TableCell>
                  <PrincipalLabel kind="identity" name={memberName(membership)} />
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
          kind="identity"
          title={m.access_add_identity_title()}
          roles={roles}
          picker={(chosen, onChoose) => (
            <IdentityPicker members={memberships} chosen={chosen} onChoose={onChoose} />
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

/** The instance's identities that are not members yet. */
function IdentityPicker({
  members,
  chosen,
  onChoose,
}: {
  members: Membership[];
  chosen: Candidate | null;
  onChoose: (candidate: Candidate) => void;
}) {
  const identities = useQuery(identitiesQueryOptions);
  return (
    <Field>
      <FieldLabel>{m.access_add_identity_label()}</FieldLabel>
      <Choices
        empty={m.access_add_identity_empty()}
        isPending={identities.isPending}
        options={(identities.data ?? [])
          .filter((identity) => !members.some((member) => member.subject.id === identity.id))
          .map((identity) => ({ id: identity.id, name: identity.name }))}
        chosen={chosen?.id}
        onChoose={onChoose}
      />
    </Field>
  );
}
