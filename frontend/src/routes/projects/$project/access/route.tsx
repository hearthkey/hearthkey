import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import {
  useMutation,
  useQuery,
  useQueryClient,
  useSuspenseQueries,
  useSuspenseQuery,
} from '@tanstack/react-query';
import { MoreHorizontalIcon, PlusIcon, XIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  IconButton,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
  Tabs,
  TabsList,
  TabsPanel,
  TabsTab,
  TextArea,
} from '@/components/primitive';
import {
  ConfirmDialog,
  EffectiveAccess,
  PageHeader,
  PrincipalLabel,
  RoleChips,
  RolePicker,
  RuleWords,
  heldRules,
} from '@/components/platform';
import {
  assignmentSlug,
  checkPermission,
  createMembership,
  createPrivilege,
  deleteMembership,
  deletePrivilege,
  describeError,
  directoryQueryOptions,
  groupsQueryOptions,
  identitiesQueryOptions,
  membershipsQueryOptions,
  permissionsQueryOptions,
  privilegesQueryOptions,
  projectQueryOptions,
  projectRolesQueryOptions,
  sameAssignment,
  updateMembershipRoles,
} from '@/lib/api';
import type {
  MemberKind,
  Membership,
  PermissionQuery,
  Privilege,
  ProjectRole,
  RoleAssignmentInput,
} from '@/lib/api';
import { can } from '@/lib/can';
import type { Rule } from '@/lib/can';
import { durationLeft, shortDate } from '@/lib/format';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { requireProjectAccess } from '@/lib/project';
import { m } from '@/paraglide/messages';

/**
 * A tab: one kind of member, and the subject its permissions are keyed by. The
 * words are functions, not strings: a message read at module scope would be
 * frozen in whatever locale happened to be current when the file loaded.
 */
interface Kind {
  kind: MemberKind;
  subject: string;
  label: () => string;
  column: () => string;
  empty: () => string;
}

const kinds: Kind[] = [
  {
    kind: 'user',
    subject: 'member',
    label: () => m.access_tab_users(),
    column: () => m.access_column_person(),
    empty: () => m.access_empty_users(),
  },
  {
    kind: 'identity',
    subject: 'identity',
    label: () => m.access_tab_identities(),
    column: () => m.access_column_identity(),
    empty: () => m.access_empty_identities(),
  },
  {
    kind: 'group',
    subject: 'groups',
    label: () => m.access_tab_groups(),
    column: () => m.access_column_group(),
    empty: () => m.access_empty_groups(),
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

/** What is open beside the table. */
type Panel =
  | null
  | { mode: 'add'; kind: MemberKind }
  | { mode: 'roles' | 'grant' | 'privileges' | 'effective' | 'remove'; membership: Membership };

function AccessPage() {
  const { project: ref } = Route.useParams();
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(ref));
  const { data: roles } = useSuspenseQuery(projectRolesQueryOptions(ref));
  const tabs = useMemo(() => readableKinds(permissions.permissions), [permissions.permissions]);
  const lists = useSuspenseQueries({
    queries: tabs.map((k) => membershipsQueryOptions(ref, k.kind)),
  });
  const [tab, setTab] = useState<MemberKind>(tabs[0]?.kind ?? 'user');
  const [panel, setPanel] = useState<Panel>(null);
  const crumbs: Crumb[] = useMemo(() => [{ label: m.access_title() }], []);
  useHeader(crumbs);

  const current = tabs.find((k) => k.kind === tab) ?? tabs[0];
  const may = (subject: string, action: string) => can(permissions.permissions, subject, action);
  // Giving someone a role is a grant, so adding a member needs both the
  // create action and grant-privileges on that subject (D09, D10).
  const mayAdd =
    current !== undefined &&
    may(current.subject, 'create') &&
    may(current.subject, 'grant-privileges');
  const addableKinds = tabs.filter(
    (k) => may(k.subject, 'create') && may(k.subject, 'grant-privileges'),
  );

  // A project keeps one non-temporary admin held by a user or by a group with
  // someone in it; the server refuses to drop the last one with last_admin.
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
      <PageHeader title={m.access_title()} description={m.access_intro()}>
        {mayAdd ? (
          <Button variant="primary" onClick={() => setPanel({ mode: 'add', kind: tab })}>
            <PlusIcon />
            {m.access_add()}
          </Button>
        ) : null}
      </PageHeader>

      <Tabs value={tab} onValueChange={(value) => setTab(value as MemberKind)}>
        <TabsList>
          {tabs.map((k, index) => (
            <TabsTab key={k.kind} value={k.kind} count={lists[index].data.length}>
              {k.label()}
            </TabsTab>
          ))}
        </TabsList>
        {tabs.map((k, index) => (
          <TabsPanel key={k.kind} value={k.kind}>
            <MemberTable
              kind={k}
              memberships={lists[index].data}
              roles={roles}
              lastAdmin={lastAdmin}
              mayGrant={may(k.subject, 'grant-privileges')}
              mayRemove={may(k.subject, 'delete')}
              onOpen={setPanel}
            />
          </TabsPanel>
        ))}
      </Tabs>

      {panel?.mode === 'add' ? (
        <AddDialog
          project={ref}
          kind={panel.kind}
          kinds={addableKinds}
          roles={roles}
          members={lists.flatMap((list) => list.data)}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel?.mode === 'roles' ? (
        <ChangeRolesDialog
          project={ref}
          membership={panel.membership}
          roles={roles}
          isLastAdmin={panel.membership.id === lastAdmin}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel?.mode === 'grant' ? (
        <GrantDialog
          project={ref}
          membership={panel.membership}
          roles={roles}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel?.mode === 'privileges' ? (
        <PrivilegesSheet
          project={ref}
          membership={panel.membership}
          environments={project.environments}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel?.mode === 'effective' ? (
        <EffectiveAccessSheet
          project={ref}
          projectName={project.name}
          membership={panel.membership}
          roles={roles}
          environments={project.environments}
          onClose={() => setPanel(null)}
        />
      ) : null}
      {panel?.mode === 'remove' ? (
        <RemoveDialog project={ref} membership={panel.membership} onClose={() => setPanel(null)} />
      ) : null}
    </section>
  );
}

/** The name of whoever a membership belongs to, for a title or a confirmation. */
function memberName(membership: Membership): string {
  return (
    membership.user?.name ??
    membership.identity?.name ??
    membership.group?.name ??
    membership.subject.id
  );
}

function MemberTable({
  kind,
  memberships,
  roles,
  lastAdmin,
  mayGrant,
  mayRemove,
  onOpen,
}: {
  kind: Kind;
  memberships: Membership[];
  roles: ProjectRole[];
  lastAdmin: string | null;
  mayGrant: boolean;
  mayRemove: boolean;
  onOpen: (panel: Panel) => void;
}) {
  const columns = kind.kind === 'group' ? 4 : 5;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{kind.column()}</TableHead>
          <TableHead>{m.access_column_roles()}</TableHead>
          <TableHead>{m.access_column_privileges()}</TableHead>
          {kind.kind === 'group' ? null : <TableHead>{m.access_column_through()}</TableHead>}
          <TableHead variant="action" />
        </TableRow>
      </TableHeader>
      <TableBody>
        {memberships.length === 0 ? (
          <TableEmpty colSpan={columns}>{kind.empty()}</TableEmpty>
        ) : (
          memberships.map((membership) => (
            <MemberRow
              key={membership.id}
              kind={kind}
              membership={membership}
              roles={roles}
              isLastAdmin={membership.id === lastAdmin}
              mayGrant={mayGrant}
              mayRemove={mayRemove}
              onOpen={onOpen}
            />
          ))
        )}
      </TableBody>
    </Table>
  );
}

function MemberRow({
  kind,
  membership,
  roles,
  isLastAdmin,
  mayGrant,
  mayRemove,
  onOpen,
}: {
  kind: Kind;
  membership: Membership;
  roles: ProjectRole[];
  isLastAdmin: boolean;
  mayGrant: boolean;
  mayRemove: boolean;
  onOpen: (panel: Panel) => void;
}) {
  const name = memberName(membership);
  // Every grant this membership carries has run out, so the row is a leftover
  // record: the one thing to do with it is take it away.
  const allExpired = membership.roles.length > 0 && membership.roles.every((role) => role.expired);

  const through = [
    ...membership.viaGroups.map((group) => (
      <Rich
        key={group.slug}
        text={m.access_through_group({ slug: group.slug })}
        tags={{ name: (inner) => <span dir="ltr">{inner}</span> }}
      />
    )),
    ...(membership.roles.length > 0 ? [m.access_through_direct()] : []),
  ];

  return (
    <TableRow>
      <TableCell>
        <PrincipalLabel
          kind={kind.kind}
          name={name}
          photoUrl={membership.user?.photoUrl}
          status={membership.user?.status}
          slug={membership.group?.slug}
          memberCount={membership.group?.memberCount}
        />
      </TableCell>
      <TableCell>
        <RoleChips assignments={membership.roles} roles={roles} />
      </TableCell>
      <TableCell>
        {membership.privilegeCount === 0 ? (
          <span className="text-muted">{m.access_nothing()}</span>
        ) : (
          <span className="tabular-nums">{membership.privilegeCount}</span>
        )}
      </TableCell>
      {kind.kind === 'group' ? null : (
        <TableCell className="text-label">
          {through.length === 0 ? (
            <span className="text-muted">{m.access_nothing()}</span>
          ) : (
            through.map((part, index) => (
              <span key={index}>
                {index > 0 ? <span className="text-muted"> · </span> : null}
                {part}
              </span>
            ))
          )}
        </TableCell>
      )}
      <TableCell variant="action">
        {allExpired && mayRemove ? (
          <Button variant="ghost" size="sm" onClick={() => onOpen({ mode: 'remove', membership })}>
            {m.access_menu_remove()}
          </Button>
        ) : (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <IconButton
                  variant="ghost-muted"
                  size="sm"
                  aria-label={m.access_row_menu({ name })}
                />
              }
            >
              <MoreHorizontalIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {mayGrant ? (
                <>
                  <DropdownMenuItem onClick={() => onOpen({ mode: 'roles', membership })}>
                    {m.access_menu_change_roles()}
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => onOpen({ mode: 'grant', membership })}>
                    {m.access_menu_grant_temporarily()}
                  </DropdownMenuItem>
                  <DropdownMenuItem onClick={() => onOpen({ mode: 'privileges', membership })}>
                    {m.access_menu_privileges()}
                  </DropdownMenuItem>
                </>
              ) : null}
              <DropdownMenuItem onClick={() => onOpen({ mode: 'effective', membership })}>
                {m.access_menu_effective()}
              </DropdownMenuItem>
              {mayRemove ? (
                <>
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    variant="danger"
                    isDisabled={isLastAdmin}
                    onClick={() => onOpen({ mode: 'remove', membership })}
                  >
                    {m.access_menu_remove()}
                  </DropdownMenuItem>
                  {isLastAdmin ? (
                    <DropdownMenuLabel>{m.access_last_admin_note()}</DropdownMenuLabel>
                  ) : null}
                </>
              ) : null}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </TableCell>
    </TableRow>
  );
}

/** The relative ranges a grant can be given for, as the server words them. */
const durations = [
  { value: '', label: () => m.access_duration_forever() },
  { value: '1h', label: () => m.access_duration_1h() },
  { value: '4h', label: () => m.access_duration_4h() },
  { value: '8h', label: () => m.access_duration_8h() },
  { value: '1d', label: () => m.access_duration_1d() },
  { value: '7d', label: () => m.access_duration_7d() },
  { value: '30d', label: () => m.access_duration_30d() },
];

function DurationField({
  id,
  value,
  onChange,
  withoutEnd = true,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  /** A temporary grant has to end, so its picker leaves "No end" out. */
  withoutEnd?: boolean;
}) {
  const offered = durations.filter((d) => withoutEnd || d.value !== '');
  return (
    <Field>
      <FieldLabel htmlFor={id}>{m.access_duration_label()}</FieldLabel>
      <Select
        items={offered.map((d) => ({ value: d.value, label: d.label() }))}
        value={value}
        onValueChange={(next) => onChange(next as string)}
      >
        <SelectTrigger id={id}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {offered.map((d) => (
            <SelectItem key={d.value} value={d.value}>
              {d.label()}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

/** One role, as a write names it: a built-in by slug, a custom one by id. */
function roleInput(slug: string, roles: ProjectRole[], range: string): RoleAssignmentInput {
  const role = roles.find((r) => r.slug === slug);
  const input: RoleAssignmentInput =
    role && !role.builtIn && role.id ? { role: 'custom', customRoleId: role.id } : { role: slug };
  if (range) input.temporaryRange = range;
  return input;
}

function AddDialog({
  project,
  kind,
  kinds: addable,
  roles,
  members,
  onClose,
}: {
  project: string;
  kind: MemberKind;
  kinds: Kind[];
  roles: ProjectRole[];
  members: Membership[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const [pick, setPick] = useState<MemberKind>(kind);
  const [subject, setSubject] = useState<{ id: string; name: string } | null>(null);
  const [chosen, setChosen] = useState<string[]>([]);
  const [range, setRange] = useState('');
  const [search, setSearch] = useState('');

  const alreadyMember = (id: string) =>
    members.some((member) => member.subject.type === pick && member.subject.id === id);

  const directory = useQuery({
    ...directoryQueryOptions(search.trim()),
    enabled: pick === 'user' && search.trim().length > 1,
  });
  const identities = useQuery({ ...identitiesQueryOptions, enabled: pick === 'identity' });
  const groups = useQuery({ ...groupsQueryOptions, enabled: pick === 'group' });

  const add = useMutation({
    mutationFn: () =>
      createMembership(project, {
        subject: { type: pick, id: subject?.id ?? '' },
        roles: chosen.map((slug) => roleInput(slug, roles, range)),
      }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['project', project, 'memberships', pick] });
      onClose();
    },
  });

  function choose(next: MemberKind) {
    setPick(next);
    setSubject(null);
    setSearch('');
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (subject && chosen.length > 0) add.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.access_add_title()}</DialogTitle>
          <DialogDescription>{m.access_intro()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <form id="add-member" onSubmit={submit}>
            <FieldGroup>
              {addable.length > 1 ? (
                <Field>
                  <FieldLabel>{m.access_add_kind_label()}</FieldLabel>
                  <div className="flex flex-wrap gap-2">
                    {addable.map((k) => (
                      <Button
                        key={k.kind}
                        size="sm"
                        variant={pick === k.kind ? 'primary' : 'outline'}
                        aria-pressed={pick === k.kind}
                        onClick={() => choose(k.kind)}
                      >
                        {k.kind === 'user'
                          ? m.access_add_kind_users()
                          : k.kind === 'identity'
                            ? m.access_add_kind_identities()
                            : m.access_add_kind_groups()}
                      </Button>
                    ))}
                  </div>
                </Field>
              ) : null}

              {pick === 'user' ? (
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
                        .filter((person) => !alreadyMember(person.id))
                        .map((person) => ({
                          id: person.id,
                          name: person.name,
                          // The directory is the one place an email is shown.
                          note: person.email,
                        }))}
                      chosen={subject?.id}
                      onChoose={setSubject}
                    />
                  )}
                </Field>
              ) : null}

              {pick === 'identity' ? (
                <Field>
                  <FieldLabel>{m.access_add_identity_label()}</FieldLabel>
                  <Choices
                    empty={m.access_add_identity_empty()}
                    isPending={identities.isPending}
                    options={(identities.data ?? [])
                      .filter((identity) => !alreadyMember(identity.id))
                      .map((identity) => ({ id: identity.id, name: identity.name }))}
                    chosen={subject?.id}
                    onChoose={setSubject}
                  />
                </Field>
              ) : null}

              {pick === 'group' ? (
                <Field>
                  <FieldLabel>{m.access_add_group_label()}</FieldLabel>
                  <Choices
                    empty={m.access_add_group_empty()}
                    isPending={groups.isPending}
                    options={(groups.data ?? [])
                      .filter((group) => !alreadyMember(group.id))
                      .map((group) => ({ id: group.id, name: group.name, note: group.slug }))}
                    chosen={subject?.id}
                    onChoose={setSubject}
                  />
                </Field>
              ) : null}

              <Field>
                <FieldLabel>{m.access_add_roles_label()}</FieldLabel>
                <RolePicker roles={roles} value={chosen} onChange={setChosen} />
              </Field>

              <DurationField id="add-duration" value={range} onChange={setRange} />
              {!subject ? (
                <FieldDescription>{m.access_add_pick_subject()}</FieldDescription>
              ) : chosen.length === 0 ? (
                <FieldDescription>{m.access_add_pick_role()}</FieldDescription>
              ) : null}
              <FieldError>{add.isError ? describeError(add.error) : null}</FieldError>
            </FieldGroup>
          </form>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={add.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            form="add-member"
            variant="primary"
            isPending={add.isPending}
            isDisabled={!subject || chosen.length === 0}
          >
            {m.access_add_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** A list to pick one principal from. */
function Choices({
  options,
  chosen,
  onChoose,
  empty,
  isPending,
}: {
  options: { id: string; name: string; note?: string }[];
  chosen: string | undefined;
  onChoose: (option: { id: string; name: string }) => void;
  empty: string;
  isPending?: boolean;
}) {
  if (isPending) return <Spinner className="text-accent" />;
  if (options.length === 0) return <FieldDescription>{empty}</FieldDescription>;
  return (
    <ul className="max-h-56 space-y-1 overflow-y-auto rounded-md border border-border p-1">
      {options.map((option) => (
        <li key={option.id}>
          <Button
            isFullWidth
            variant={chosen === option.id ? 'primary' : 'ghost'}
            aria-pressed={chosen === option.id}
            className="justify-between"
            onClick={() => onChoose(option)}
          >
            <bdi className="truncate">{option.name}</bdi>
            {option.note ? (
              <bdi dir="ltr" className="truncate text-xs opacity-80">
                {option.note}
              </bdi>
            ) : null}
          </Button>
        </li>
      ))}
    </ul>
  );
}

function ChangeRolesDialog({
  project,
  membership,
  roles,
  isLastAdmin,
  onClose,
}: {
  project: string;
  membership: Membership;
  roles: ProjectRole[];
  isLastAdmin: boolean;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const permanent = membership.roles.filter((role) => !role.isTemporary);
  const temporary = membership.roles.filter((role) => role.isTemporary);
  const [chosen, setChosen] = useState(permanent.map(assignmentSlug));
  const [dropped, setDropped] = useState<string[]>([]);

  const save = useMutation({
    mutationFn: () =>
      updateMembershipRoles(project, membership.id, [
        ...chosen.map((slug) => roleInput(slug, roles, '')),
        // A temporary grant is left exactly as it was granted unless it is
        // taken away here; the set is replaced whole, so it has to be resent.
        ...temporary
          .filter((role) => !dropped.includes(role.id))
          .map((role) => sameAssignment(role)),
      ]),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ['project', project, 'memberships', membership.subject.type],
      });
      onClose();
    },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.access_change_roles_title({ name: memberName(membership) })}
              tags={{ name: (inner) => inner }}
            />
          </DialogTitle>
          <DialogDescription>{m.access_change_roles_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel>{m.access_add_roles_label()}</FieldLabel>
              <RolePicker
                roles={roles}
                value={chosen}
                onChange={setChosen}
                held={permanent.map(assignmentSlug)}
                locked={isLastAdmin ? ['admin'] : []}
              />
              {isLastAdmin ? (
                <FieldDescription>{m.access_last_admin_note()}</FieldDescription>
              ) : null}
            </Field>
            {temporary.length > 0 ? (
              <Field>
                <FieldLabel>{m.access_change_roles_temporary()}</FieldLabel>
                <div className="flex flex-wrap gap-2">
                  {temporary
                    .filter((role) => !dropped.includes(role.id))
                    .map((role) => (
                      <Button
                        key={role.id}
                        size="sm"
                        aria-label={m.access_change_roles_drop({
                          role: assignmentSlug(role),
                        })}
                        onClick={() => setDropped([...dropped, role.id])}
                      >
                        <RoleChips assignments={[role]} roles={roles} />
                        <XIcon />
                      </Button>
                    ))}
                </div>
                <FieldDescription>{m.access_change_roles_temporary_note()}</FieldDescription>
              </Field>
            ) : null}
            <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
          </FieldGroup>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={save.isPending}>
            {m.common_cancel()}
          </Button>
          <Button variant="primary" isPending={save.isPending} onClick={() => save.mutate()}>
            {m.common_save()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function GrantDialog({
  project,
  membership,
  roles,
  onClose,
}: {
  project: string;
  membership: Membership;
  roles: ProjectRole[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const offered = roles.filter((role) => !role.hidden);
  const [slug, setSlug] = useState(offered[0]?.slug ?? '');
  const [range, setRange] = useState('4h');

  const grant = useMutation({
    mutationFn: () =>
      updateMembershipRoles(project, membership.id, [
        ...membership.roles.map((role) => sameAssignment(role)),
        roleInput(slug, roles, range),
      ]),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ['project', project, 'memberships', membership.subject.type],
      });
      onClose();
    },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.access_grant_title()}</DialogTitle>
          <DialogDescription>{m.access_grant_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="grant-role">{m.access_grant_role_label()}</FieldLabel>
              <Select
                items={offered.map((role) => ({ value: role.slug, label: role.name }))}
                value={slug}
                onValueChange={(value) => setSlug(value as string)}
              >
                <SelectTrigger id="grant-role">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {offered.map((role) => (
                    <SelectItem key={role.slug} value={role.slug}>
                      <bdi>{role.name}</bdi>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <DurationField
              id="grant-duration"
              value={range}
              onChange={setRange}
              withoutEnd={false}
            />
            <FieldError>{grant.isError ? describeError(grant.error) : null}</FieldError>
          </FieldGroup>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={grant.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            variant="primary"
            isPending={grant.isPending}
            isDisabled={!slug || !range}
            onClick={() => grant.mutate()}
          >
            {m.access_grant_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** The two shorthands the add form offers, beside the document itself. */
const shorthands = {
  read: ['describeSecret', 'readValue'],
  write: ['describeSecret', 'readValue', 'create', 'edit', 'delete'],
};

function shorthandDocument(shape: 'read' | 'write', environment: string, path: string): Rule[] {
  const conditions: Record<string, unknown> = {};
  if (environment) conditions.environment = environment;
  if (path.trim()) conditions.secretPath = { $glob: path.trim() };
  const rule: Rule = { subject: 'secrets', action: shorthands[shape] };
  if (Object.keys(conditions).length > 0) rule.conditions = conditions as Rule['conditions'];
  return [rule];
}

function PrivilegesSheet({
  project,
  membership,
  environments,
  onClose,
}: {
  project: string;
  membership: Membership;
  environments: { slug: string; name: string }[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const privileges = useQuery(privilegesQueryOptions(project, membership.id));
  const [slug, setSlug] = useState('');
  const [shape, setShape] = useState<'read' | 'write' | 'json'>('read');
  const [environment, setEnvironment] = useState('');
  const [path, setPath] = useState('');
  const [range, setRange] = useState('');
  const [text, setText] = useState('');

  const invalidate = () =>
    Promise.all([
      queryClient.invalidateQueries({
        queryKey: ['project', project, 'memberships', membership.id, 'privileges'],
      }),
      queryClient.invalidateQueries({
        queryKey: ['project', project, 'memberships', membership.subject.type],
      }),
    ]);

  const parsed = useMemo(() => {
    if (shape !== 'json') return shorthandDocument(shape, environment, path);
    try {
      const document: unknown = JSON.parse(text);
      return Array.isArray(document) ? (document as Rule[]) : null;
    } catch {
      return null;
    }
  }, [shape, environment, path, text]);

  const add = useMutation({
    mutationFn: () =>
      createPrivilege(project, membership.id, {
        slug: slug.trim(),
        permissions: parsed ?? [],
        ...(range ? { temporaryRange: range } : {}),
      }),
    onSuccess: async () => {
      setSlug('');
      setText('');
      await invalidate();
    },
  });

  const remove = useMutation({
    mutationFn: (privilege: Privilege) => deletePrivilege(project, membership.id, privilege.slug),
    onSuccess: invalidate,
  });

  function pickShape(next: 'read' | 'write' | 'json') {
    // The JSON tab opens on the document the shorthand describes, so the two
    // views are always the same document.
    if (next === 'json' && shape !== 'json') {
      setText(JSON.stringify(shorthandDocument(shape, environment, path), null, 2));
    }
    setShape(next);
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (slug.trim() && parsed) add.mutate();
  }

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent>
        <SheetHeader>
          <SheetTitle>{m.access_privileges_title()}</SheetTitle>
          <SheetDescription>{m.access_privileges_description()}</SheetDescription>
        </SheetHeader>
        <SheetBody className="space-y-6">
          {privileges.isPending ? <Spinner className="text-accent" /> : null}
          {privileges.data?.length === 0 ? (
            <p className="text-sm text-accent">{m.access_privileges_empty()}</p>
          ) : null}
          <ul className="space-y-3">
            {(privileges.data ?? []).map((privilege) => (
              <li
                key={privilege.id}
                className="flex items-start gap-2 rounded-md border border-border p-3"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <bdi dir="ltr" className="font-mono text-[13px] font-medium">
                      {privilege.slug}
                    </bdi>
                    {privilege.expired && privilege.temporaryAccessEndTime ? (
                      <Badge variant="shaded">
                        {m.access_role_expired({
                          date: shortDate(privilege.temporaryAccessEndTime),
                        })}
                      </Badge>
                    ) : null}
                    {privilege.isTemporary &&
                    !privilege.expired &&
                    privilege.temporaryAccessEndTime ? (
                      <Badge variant="warning">
                        {m.access_role_left({
                          time: durationLeft(privilege.temporaryAccessEndTime),
                        })}
                      </Badge>
                    ) : null}
                  </div>
                  <ul className="space-y-0.5 text-sm text-accent">
                    {privilege.permissions.map((rule, index) => (
                      <li key={index}>
                        <RuleWords rule={rule} />
                      </li>
                    ))}
                  </ul>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={m.access_privileges_remove({ slug: privilege.slug })}
                  isPending={remove.isPending && remove.variables?.id === privilege.id}
                  onClick={() => remove.mutate(privilege)}
                >
                  {m.access_menu_remove()}
                </Button>
              </li>
            ))}
          </ul>
          <FieldError>{remove.isError ? describeError(remove.error) : null}</FieldError>

          <form onSubmit={submit} className="space-y-4 border-t border-border pt-4">
            <h3 className="text-sm font-medium">{m.access_privileges_add()}</h3>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="privilege-slug" hint={m.access_privileges_slug_hint()}>
                  {m.access_privileges_slug_label()}
                </FieldLabel>
                <Input
                  id="privilege-slug"
                  isMono
                  dir="ltr"
                  autoComplete="off"
                  value={slug}
                  onChange={(event) => setSlug(event.target.value)}
                />
              </Field>
              <Field>
                <FieldLabel>{m.access_privileges_shape_label()}</FieldLabel>
                <div className="flex flex-wrap gap-2">
                  {(['read', 'write', 'json'] as const).map((option) => (
                    <Button
                      key={option}
                      size="sm"
                      variant={shape === option ? 'primary' : 'outline'}
                      aria-pressed={shape === option}
                      onClick={() => pickShape(option)}
                    >
                      {option === 'read'
                        ? m.access_privileges_shape_read()
                        : option === 'write'
                          ? m.access_privileges_shape_write()
                          : m.access_privileges_shape_json()}
                    </Button>
                  ))}
                </div>
              </Field>
              {shape === 'json' ? (
                <Field>
                  <FieldLabel htmlFor="privilege-json">
                    {m.access_privileges_json_label()}
                  </FieldLabel>
                  <TextArea
                    id="privilege-json"
                    isMono
                    dir="ltr"
                    rows={8}
                    spellCheck={false}
                    value={text}
                    isError={parsed === null}
                    onChange={(event) => setText(event.target.value)}
                  />
                  {parsed === null ? (
                    <FieldError>{m.access_privileges_json_invalid()}</FieldError>
                  ) : null}
                </Field>
              ) : (
                <>
                  <Field>
                    <FieldLabel htmlFor="privilege-environment">
                      {m.access_privileges_environment_label()}
                    </FieldLabel>
                    <Select
                      items={[
                        { value: '', label: m.access_privileges_environment_any() },
                        ...environments.map((e) => ({ value: e.slug, label: e.slug })),
                      ]}
                      value={environment}
                      onValueChange={(value) => setEnvironment(value as string)}
                    >
                      <SelectTrigger id="privilege-environment">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="">{m.access_privileges_environment_any()}</SelectItem>
                        {environments.map((e) => (
                          <SelectItem key={e.slug} value={e.slug}>
                            <bdi dir="ltr">{e.slug}</bdi>
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="privilege-path" hint={m.access_privileges_path_hint()}>
                      {m.access_privileges_path_label()}
                    </FieldLabel>
                    <Input
                      id="privilege-path"
                      isMono
                      dir="ltr"
                      autoComplete="off"
                      spellCheck={false}
                      value={path}
                      onChange={(event) => setPath(event.target.value)}
                    />
                  </Field>
                </>
              )}
              <DurationField id="privilege-duration" value={range} onChange={setRange} />
              <FieldError>{add.isError ? describeError(add.error) : null}</FieldError>
            </FieldGroup>
            <Button
              type="submit"
              variant="primary"
              isPending={add.isPending}
              isDisabled={!slug.trim() || parsed === null}
            >
              {m.access_privileges_submit()}
            </Button>
          </form>
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}

function EffectiveAccessSheet({
  project,
  projectName,
  membership,
  roles,
  environments,
  onClose,
}: {
  project: string;
  projectName: string;
  membership: Membership;
  roles: ProjectRole[];
  environments: { slug: string; name: string }[];
  onClose: () => void;
}) {
  const privileges = useQuery(privilegesQueryOptions(project, membership.id));
  const check = useMutation({
    mutationFn: (query: Omit<PermissionQuery, 'subject'>) =>
      checkPermission(project, { ...query, subject: membership.subject }),
  });
  const rules = useMemo(
    () => heldRules(membership, roles, privileges.data ?? []),
    [membership, roles, privileges.data],
  );

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent initialFocus="panel">
        <SheetHeader>
          <SheetTitle>
            <PrincipalLabel
              kind={membership.subject.type}
              name={memberName(membership)}
              photoUrl={membership.user?.photoUrl}
              status={membership.user?.status}
            />
          </SheetTitle>
          <SheetDescription>
            <Rich
              text={m.access_effective_description({ project: projectName })}
              tags={{ name: (inner) => inner }}
            />
          </SheetDescription>
        </SheetHeader>
        <SheetBody>
          <EffectiveAccess
            environments={environments}
            roles={roles}
            rules={rules}
            counts={{
              roles:
                membership.roles.length +
                membership.viaGroups.reduce((total, group) => total + group.roles.length, 0),
              privileges: membership.privilegeCount,
            }}
            onCheck={(query) => check.mutate(query)}
            answer={check.data ?? null}
            isPending={check.isPending}
            error={check.error}
          />
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}

function RemoveDialog({
  project,
  membership,
  onClose,
}: {
  project: string;
  membership: Membership;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: () => deleteMembership(project, membership.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: ['project', project, 'memberships', membership.subject.type],
      });
      onClose();
    },
  });
  return (
    <ConfirmDialog
      isOpen
      onOpenChange={(open) => !open && onClose()}
      onConfirm={() => remove.mutate()}
      title={
        <Rich
          text={m.access_remove_title({ name: memberName(membership) })}
          tags={{ name: (inner) => inner }}
        />
      }
      description={m.access_remove_description()}
      confirmLabel={m.access_menu_remove()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}
