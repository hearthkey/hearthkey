import { useState } from 'react';
import { useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Button,
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldLabel,
  Pagination,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { IdentityCredentialsPanel } from '../../IdentityCredentialsPanel';
import { PrincipalLabel } from '../../PrincipalLabel';
import { RoleChips } from '../../RoleChips';
import {
  createIdentity,
  identitiesKey,
  identitiesQueryOptions,
  identityListQueryOptions,
  isOrganizationScope,
  membershipPageQueryOptions,
  membershipsQueryOptions,
  accountQueryOptions,
  meQueryOptions,
  permissionsQueryOptions,
  projectQueryOptions,
  rolesQueryOptions,
} from '@/lib/api';
import type { AccessScope, IdentityCredentials } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { Rich } from '@/lib/i18n';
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

/** The machine identities that are members of the project, and adding one. */
export function IdentitiesTab({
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
  // The organization a new identity belongs to: the one these memberships
  // are in, or the project's, which its layout has already read.
  const projectRow = useQuery({
    ...projectQueryOptions(isOrganizationScope(project) ? '' : project),
    enabled: !isOrganizationScope(project),
  }).data;
  const owner = extension?.organization ?? projectRow?.organization ?? null;
  const me = useQuery(meQueryOptions).data;
  const account = useQuery({ ...accountQueryOptions, enabled: owner === null }).data;
  // A new identity belongs where the project does: to its organization, which
  // must let the caller create one, else to the instance. `/auth/me`'s
  // `canCreateIdentities` also counts every organization's grant, so the
  // instance's own is `/account`'s.
  const mayCreateIdentity = owner
    ? (me?.organizations.find((o) => o.id === owner.id)?.canCreateIdentities ?? false)
    : me?.instanceRole === 'admin' || (account?.user.canCreateIdentities ?? false);
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  const typed = address.search ?? '';
  const role = address.role ?? '';
  const [isAdding, setIsAdding] = useState(false);
  const [panel, setPanel] = useState<MemberPanel>(null);
  const queryClient = useQueryClient();
  // The one time a new identity's secret is readable. It is held here, not
  // in a query or the mutation cache, and shown once the add dialog closes.
  const [created, setCreated] = useState<IdentityCredentials | null>(null);

  async function create(name: string) {
    const credentials = await createIdentity(owner ? { name, organizationId: owner.id } : { name });
    setCreated(credentials);
    await queryClient.invalidateQueries({ queryKey: identitiesQueryOptions.queryKey });
    if (isOrganizationScope(project)) {
      await queryClient.invalidateQueries({ queryKey: identitiesKey(project) });
    }
    return credentials.id;
  }

  const may = (action: string) => can(permissions.permissions, 'identity', action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges.
  const mayAdd = may('create') && may('grant-privileges');
  // The server narrows by the search text and the role, a role held
  // through a group included, so a match on a later page is never missed.
  const { data: page, pagination } = usePagination(
    { filters: { search: typed, role }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => membershipPageQueryOptions(project, 'identity', params),
    (d) => d.items.length,
  );

  return (
    <>
      <MemberToolbar
        searchLabel={m.access_search_identities()}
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
              {m.access_add_identity()}
            </Button>
          </span>
        ) : null}
      </MemberToolbar>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.access_column_identity()}</TableHead>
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
            <TableEmpty colSpan={5 + columns.length}>
              {typed !== '' || role !== ''
                ? m.access_empty_filtered()
                : extension
                  ? m.org_access_empty_identities()
                  : m.access_empty_identities()}
            </TableEmpty>
          ) : (
            <MemberRows items={page.items} colSpan={5 + columns.length}>
              {(membership) => (
                <TableRow key={membership.id}>
                  <TableCell>
                    <span className="flex items-center gap-2">
                      <PrincipalLabel kind="identity" name={memberName(membership)} />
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
          kind="identity"
          title={m.access_add_identity_title()}
          roles={roles}
          picker={(chosen, onChoose) => (
            <IdentityPicker
              project={project}
              chosen={chosen}
              onChoose={onChoose}
              mayCreate={mayCreateIdentity}
            />
          )}
          create={mayCreateIdentity ? create : undefined}
          onClose={() => setIsAdding(false)}
        />
      ) : null}
      {created && !isAdding ? (
        <Dialog
          open
          // Only its own button closes it: a stray click or key must not take
          // the secret with it.
          disablePointerDismissal
          onOpenChange={() => {}}
        >
          <DialogContent showCloseButton={false}>
            <DialogHeader>
              <DialogTitle>
                <Rich
                  text={m.identities_credentials_created_title({ name: created.name })}
                  tags={{ name: (inner) => inner }}
                />
              </DialogTitle>
              <DialogDescription>{m.identities_credentials_description()}</DialogDescription>
            </DialogHeader>
            <IdentityCredentialsPanel creds={created} onDone={() => setCreated(null)} />
          </DialogContent>
        </Dialog>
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

/**
 * The identities the caller manages that are not members yet, or, for
 * whoever may create one, a new one by the name typed, made when the dialog
 * adds it.
 */
function IdentityPicker({
  project,
  chosen,
  onChoose,
  mayCreate,
}: {
  project: AccessScope;
  chosen: Candidate | null;
  onChoose: (candidate: Candidate | null) => void;
  mayCreate: boolean;
}) {
  // Who is in already, to leave out: every one of them, not the page on screen.
  const members = useQuery(membershipsQueryOptions(project, 'identity')).data ?? [];
  // An organization offers its own identities; a project, the ones the caller manages.
  const identities = useQuery(
    isOrganizationScope(project) ? identityListQueryOptions(project) : identitiesQueryOptions,
  );
  const [search, setSearch] = useState('');
  const name = search.trim();
  const all = identities.data ?? [];
  const offered: Candidate[] = all
    .filter((identity) => !members.some((member) => member.subject.id === identity.id))
    .map((identity) => ({ id: identity.id, name: identity.name }));
  const fresh: Candidate | null =
    mayCreate && name && !identities.isPending && !all.some((identity) => identity.name === name)
      ? { id: '', name, isNew: true }
      : null;

  return (
    <Field>
      <FieldLabel htmlFor="add-identity" hint={m.access_add_identity_hint()}>
        {m.access_add_identity_label()}
      </FieldLabel>
      <Combobox<Candidate>
        items={fresh ? [...offered, fresh] : offered}
        value={chosen}
        onValueChange={onChoose}
        inputValue={search}
        onInputValueChange={(value) => {
          setSearch(value);
          // A new identity is named by the field, so changing the field
          // changes what would be made.
          if (chosen?.isNew && value.trim() !== chosen.name) onChoose(null);
        }}
        itemToStringLabel={(candidate) => candidate.name}
        isItemEqualToValue={(item, value) => item.id === value.id && item.name === value.name}
        filter={(candidate, query) =>
          !!candidate.isNew ||
          candidate.name.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase())
        }
      >
        <ComboboxInput id="add-identity" autoComplete="off" />
        <ComboboxContent>
          <ComboboxEmpty>
            {name ? m.access_add_identity_is_member() : m.access_add_identity_empty()}
          </ComboboxEmpty>
          <ComboboxList>
            {(candidate: Candidate) => (
              <ComboboxItem key={candidate.id || 'new'} value={candidate}>
                {candidate.isNew ? (
                  <span className="flex min-w-0 items-center gap-1.5 text-accent">
                    <PlusIcon className="size-4 shrink-0" />
                    <Rich
                      text={m.access_add_identity_create({ name: candidate.name })}
                      tags={{ name: (inner) => <bdi className="truncate">{inner}</bdi> }}
                    />
                  </span>
                ) : (
                  <bdi className="truncate">{candidate.name}</bdi>
                )}
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {chosen?.isNew ? (
        <FieldDescription>{m.access_add_identity_new_note()}</FieldDescription>
      ) : null}
    </Field>
  );
}
