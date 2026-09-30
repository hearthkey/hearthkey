import { useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import {
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  useSuspenseQueries,
} from '@tanstack/react-query';
import type { UseMutationResult } from '@tanstack/react-query';
import { ChevronDownIcon, MoreVerticalIcon, PlusIcon, XIcon } from 'lucide-react';
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Avatar,
  Badge,
  Button,
  buttonVariants,
  Dialog,
  DialogBody,
  DialogContent,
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
  FieldError,
  FieldLabel,
  IconButton,
  Input,
  Pagination,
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
} from '@/components/primitive';
import { ConfirmDialog, CopyBox, PageHeader } from '@/components/platform';
import {
  assignableProjectRoles,
  deleteUser,
  describeError,
  groupsQueryOptions,
  instanceSettingsQueryOptions,
  inviteUser,
  mfaRequiredByPolicy,
  permissionsQueryOptions,
  projectsQueryOptions,
  removeUserPhoto,
  resendInvite,
  resetUserMfa,
  sendPasswordReset,
  setUserStatus,
  updateUserInstanceRole,
  userCountQueryOptions,
  userPageQueryOptions,
} from '@/lib/api';
import type {
  AdminUser,
  AssignableProjectRole,
  InstanceSettings,
  InstanceRole,
  InviteRequest,
  IssuedLink,
  UserStatus,
} from '@/lib/api';
import { can } from '@/lib/can';
import { cn } from '@/lib/cn';
import { fullTime, timeAgo } from '@/lib/format';
import { requireInstanceAdmin } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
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
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';

/** What the address says about the table: its page, its search text and the status shown. */
interface UsersSearch extends PagedSearch {
  status?: UserStatus;
}

const userStatuses: UserStatus[] = ['active', 'invited', 'disabled'];

export const Route = createFileRoute('/admin/users')({
  validateSearch: (search: Record<string, unknown>): UsersSearch => ({
    ...pagedSearch(search),
    status: userStatuses.find((s) => s === search.status),
  }),
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loaderDeps: ({ search }) => ({
    search: search.search,
    status: search.status,
    cursor: search.cursor,
  }),
  loader: ({ context, deps, location }) =>
    Promise.all([
      // The page the address names, at the size this browser last chose, and
      // the counts above the table, each one row asked for and `totalCount` read.
      ensurePage(
        context.queryClient.ensureQueryData(
          userPageQueryOptions({
            status: deps.status ?? '',
            search: deps.search ?? '',
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
      ...countedStatuses.map((status) =>
        context.queryClient.ensureQueryData(userCountQueryOptions(status)),
      ),
      // Garnish, not the page: the policy only decides whether a missing
      // second step is worth highlighting and which built-in roles the invite
      // dialog offers. Prefetched so the first paint has it, and swallowed so
      // a server that cannot answer it still shows the user list.
      context.queryClient.ensureQueryData(instanceSettingsQueryOptions).catch(() => null),
    ]),
  component: AdminUsersPage,
});

const crumbs: Crumb[] = [{ label: m.admin_users_title() }];

const emphasis = (s: string) => <span className="font-medium text-foreground">{s}</span>;

/** "Member" as an instance role: a different word than the project role of
 * the same slug, which the roles catalogue names "Developer" (`roleName`). */
function instanceRoleName(role: InstanceRole): string {
  return role === 'admin' ? m.role_admin() : m.admin_users_role_member();
}

type StatusFilter = 'all' | UserStatus;

/** The statuses counted above the table, in the order the sentence names them. */
const countedStatuses = ['active', 'invited', 'disabled'] as const;

type LinkActionInput =
  | { kind: 'invite'; input: InviteRequest }
  | { kind: 'resend'; id: string }
  | { kind: 'copy-link'; id: string }
  | { kind: 'reset'; id: string };

function runLinkAction(vars: LinkActionInput): Promise<IssuedLink> {
  switch (vars.kind) {
    case 'invite':
      return inviteUser(vars.input);
    case 'resend':
      return resendInvite(vars.id, true);
    case 'copy-link':
      return resendInvite(vars.id, false);
    case 'reset':
      return sendPasswordReset(vars.id, true);
  }
}

type Panel =
  null | { mode: 'invite' } | { mode: 'result'; kind: 'invite' | 'reset'; email: string };

function AdminUsersPage() {
  // Undefined while it loads, and for good if it fails: everything that reads
  // it falls back to what it would say with the policy turned off.
  const { data: policy } = useQuery(instanceSettingsQueryOptions);
  const selfId = useSession()?.user.id;
  const queryClient = useQueryClient();
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['users'] });

  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  const [search, setSearch] = useSearchBox(address.search, (text) =>
    navigate({ search: (prev) => ({ ...prev, search: text, cursor: undefined }), replace: true }),
  );
  const status: StatusFilter = address.status ?? 'all';
  const setStatus = (next: StatusFilter) =>
    void navigate({
      search: (prev) => ({ ...prev, status: next === 'all' ? undefined : next, cursor: undefined }),
      replace: true,
    });
  const [panel, setPanel] = useState<Panel>(null);
  const [detail, setDetail] = useState<AdminUser | null>(null);

  const linkAction = useMutation({ mutationFn: runLinkAction, onSuccess: invalidate });
  // The dialog stays open through pending and success on purpose, the same
  // rule the identity client secret already follows: the link is shown once,
  // and only its own button dismisses that.
  const locked = panel?.mode === 'result' && (linkAction.isPending || linkAction.isSuccess);

  function closePanel() {
    setPanel(null);
    linkAction.reset();
  }

  function sendLink(kind: 'resend' | 'copy-link' | 'reset', user: AdminUser) {
    setPanel({ mode: 'result', kind: kind === 'reset' ? 'reset' : 'invite', email: user.email });
    linkAction.mutate(kind === 'reset' ? { kind, id: user.id } : { kind, id: user.id });
  }

  const [active, invited, disabled] = useSuspenseQueries({
    queries: countedStatuses.map((s) => userCountQueryOptions(s)),
  }).map((q) => q.data);
  const counts = { active, invited, disabled };

  const { data: page, pagination } = usePagination(
    {
      filters: { status: address.status ?? ('' as const), search: address.search ?? '' },
      cursor: address.cursor,
      setCursor: (cursor, replace) =>
        navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
    },
    userPageQueryOptions,
    (d) => d.items.length,
  );

  useHeader(crumbs);

  return (
    <section className="space-y-4">
      <PageHeader title={m.admin_users_title()} description={m.admin_users_intro()} />
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm text-accent">{m.admin_users_counts(counts)}</span>
        <Input
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={m.admin_users_placeholder_search()}
          aria-label={m.admin_users_search_label()}
          className="max-w-56"
        />
        <StatusFilterMenu value={status} onChange={setStatus} />
        <Button
          variant="primary"
          className="ms-auto"
          onClick={() => {
            linkAction.reset();
            setPanel({ mode: 'invite' });
          }}
        >
          <PlusIcon />
          {m.admin_users_invite()}
        </Button>
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.admin_users_column_name()}</TableHead>
            <TableHead>{m.admin_users_column_email()}</TableHead>
            <TableHead>{m.admin_users_column_instance_role()}</TableHead>
            <TableHead>{m.admin_users_column_status()}</TableHead>
            <TableHead>{m.admin_users_column_two_step()}</TableHead>
            <TableHead>{m.admin_users_column_groups()}</TableHead>
            <TableHead>{m.admin_users_column_last_sign_in()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={8}>{m.admin_users_empty()}</TableEmpty>
          ) : (
            page.items.map((u) => (
              <UserRow
                key={u.id}
                user={u}
                isSelf={u.id === selfId}
                policy={policy}
                onOpenDetail={setDetail}
                onSendLink={sendLink}
              />
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      <Dialog
        open={panel !== null}
        onOpenChange={(open) => {
          if (open) return;
          if (locked) return;
          closePanel();
        }}
      >
        <DialogContent showCloseButton={!locked}>
          {panel?.mode === 'invite' ? (
            <InviteForm
              policy={policy}
              isPending={linkAction.isPending}
              error={linkAction.isError ? linkAction.error : null}
              onCancel={closePanel}
              onSubmit={(input) =>
                linkAction.mutate(
                  { kind: 'invite', input },
                  {
                    onSuccess: () =>
                      setPanel({ mode: 'result', kind: 'invite', email: input.email }),
                  },
                )
              }
            />
          ) : panel?.mode === 'result' ? (
            <LinkResultPanel
              kind={panel.kind}
              email={panel.email}
              mutation={linkAction}
              onDone={closePanel}
            />
          ) : null}
        </DialogContent>
      </Dialog>

      <UserDetailSheet
        user={detail}
        isSelf={detail?.id === selfId}
        policy={policy}
        onClose={() => setDetail(null)}
      />
    </section>
  );
}

function StatusFilterMenu({
  value,
  onChange,
}: {
  value: StatusFilter;
  onChange: (v: StatusFilter) => void;
}) {
  const options: { value: StatusFilter; label: string }[] = [
    { value: 'all', label: m.admin_users_filter_all_statuses() },
    { value: 'active', label: m.admin_users_status_active() },
    { value: 'invited', label: m.admin_users_status_invited() },
    { value: 'disabled', label: m.admin_users_status_disabled() },
  ];
  const current = options.find((o) => o.value === value) ?? options[0]!;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger className={buttonVariants({ variant: 'outline', size: 'sm' })}>
        {current.label}
        <ChevronDownIcon className="size-3.5" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start">
        {options.map((o) => (
          <DropdownMenuItem
            key={o.value}
            role="menuitemradio"
            aria-checked={o.value === value}
            onClick={() => onChange(o.value)}
          >
            {o.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Hours between an ISO timestamp and now, floored at zero. A plain helper
 * rather than inline in a component's body, which may not call `Date.now`. */
function hoursUntil(iso: string): number {
  return Math.max(0, Math.round((new Date(iso).getTime() - Date.now()) / 3_600_000));
}

function StatusBadge({ user }: { user: AdminUser }) {
  if (user.status === 'active')
    return <Badge variant="success">{m.admin_users_status_active()}</Badge>;
  if (user.status === 'disabled') {
    return <Badge variant="shaded">{m.admin_users_status_disabled()}</Badge>;
  }
  const hours = user.inviteExpiresAt ? hoursUntil(user.inviteExpiresAt) : null;
  return (
    <Badge variant="info">
      {hours === null
        ? m.admin_users_status_invited()
        : m.admin_users_status_invited_hours({ hours })}
    </Badge>
  );
}

/** "None" is highlighted only while the instance's two-step policy currently
 * requires it of this person (D06 enforcement); otherwise it is a plain dash,
 * which is also what an unread policy leaves. */
function TwoStepSummary({ user, policy }: { user: AdminUser; policy?: InstanceSettings }) {
  if (user.status !== 'active') return <span className="text-muted">{m.common_dash()}</span>;
  const factors: string[] = [];
  if (user.mfa.passkeys > 0) factors.push(m.admin_users_mfa_passkey());
  if (user.mfa.totp) factors.push(m.admin_users_mfa_app());
  if (factors.length > 0) return <span>{factors.join(', ')}</span>;
  if (policy && mfaRequiredByPolicy(policy, user)) {
    return <Badge variant="warning">{m.admin_users_mfa_none()}</Badge>;
  }
  return <span className="text-muted">{m.common_dash()}</span>;
}

function UserRow({
  user,
  isSelf,
  policy,
  onOpenDetail,
  onSendLink,
}: {
  user: AdminUser;
  isSelf: boolean;
  policy?: InstanceSettings;
  onOpenDetail: (user: AdminUser) => void;
  onSendLink: (kind: 'resend' | 'copy-link' | 'reset', user: AdminUser) => void;
}) {
  const queryClient = useQueryClient();
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['users'] });
  const [confirm, setConfirm] = useState<
    | null
    | 'enable'
    | 'disable'
    | 'reset-mfa'
    | 'remove-photo'
    | 'cancel-invitation'
    | 'delete'
    | 'change-role'
  >(null);
  const closeConfirm = () => setConfirm(null);

  const setStatus = useMutation({
    mutationFn: (next: Exclude<UserStatus, 'invited'>) => setUserStatus(user.id, next),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });
  const resetMfa = useMutation({
    mutationFn: () => resetUserMfa(user.id),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });
  const removePhoto = useMutation({
    mutationFn: () => removeUserPhoto(user.id),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });
  const cancelInvitation = useMutation({
    mutationFn: () => deleteUser(user.id, user.email),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });

  return (
    <TableRow onClick={() => onOpenDetail(user)}>
      <TableCell className="font-medium">
        <span className="inline-flex min-w-0 items-center gap-2">
          <Avatar name={user.name || user.email} photoUrl={user.photoUrl} size="sm" />
          {user.name ? (
            <bdi className="truncate">{user.name}</bdi>
          ) : (
            <span className="truncate text-muted">{m.admin_users_name_not_set()}</span>
          )}
          {isSelf ? <span className="text-accent">{m.admin_users_you()}</span> : null}
        </span>
      </TableCell>
      <TableCell dir="ltr" className="text-accent">
        {user.email}
      </TableCell>
      <TableCell>
        <Badge variant={user.instanceRole === 'admin' ? 'default' : 'outline'}>
          {instanceRoleName(user.instanceRole)}
        </Badge>
      </TableCell>
      <TableCell>
        <StatusBadge user={user} />
      </TableCell>
      <TableCell>
        <TwoStepSummary user={user} policy={policy} />
      </TableCell>
      <TableCell className="text-accent">
        {user.groups.length > 0 ? (
          <bdi>{user.groups.map((g) => g.name).join(', ')}</bdi>
        ) : (
          <span className="text-muted">{m.common_dash()}</span>
        )}
      </TableCell>
      <TableCell className="text-accent">
        {user.lastLoginAt ? (
          <time dateTime={user.lastLoginAt} title={fullTime(user.lastLoginAt)}>
            {timeAgo(user.lastLoginAt)}
          </time>
        ) : (
          <span className="text-muted">{m.common_dash()}</span>
        )}
      </TableCell>
      <TableCell variant="action" onClick={(e) => e.stopPropagation()}>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <IconButton
                variant="ghost-muted"
                size="xs"
                aria-label={m.admin_users_row_menu({ name: user.name || user.email })}
                tooltip={m.common_actions()}
              />
            }
          >
            <MoreVerticalIcon />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            {user.status === 'invited' ? (
              <>
                <DropdownMenuItem onClick={() => onSendLink('resend', user)}>
                  {m.admin_users_resend_invite()}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onSendLink('copy-link', user)}>
                  {m.admin_users_copy_new_link()}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="danger" onClick={() => setConfirm('cancel-invitation')}>
                  {m.admin_users_cancel_invitation()}
                </DropdownMenuItem>
              </>
            ) : user.status === 'disabled' ? (
              <>
                <DropdownMenuItem onClick={() => setConfirm('enable')}>
                  {m.admin_users_enable()}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="danger" onClick={() => setConfirm('delete')}>
                  {m.admin_users_delete_ellipsis()}
                </DropdownMenuItem>
              </>
            ) : (
              <>
                <DropdownMenuItem onClick={() => setConfirm('change-role')}>
                  {m.admin_users_change_role()}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={() => onSendLink('reset', user)}>
                  {m.admin_users_send_reset_link()}
                </DropdownMenuItem>
                {!isSelf ? (
                  <DropdownMenuItem onClick={() => setConfirm('reset-mfa')}>
                    {m.admin_users_reset_mfa()}
                  </DropdownMenuItem>
                ) : null}
                {user.photoUrl ? (
                  <DropdownMenuItem onClick={() => setConfirm('remove-photo')}>
                    {m.admin_users_remove_photo()}
                  </DropdownMenuItem>
                ) : null}
                {!isSelf ? (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem onClick={() => setConfirm('disable')}>
                      {m.admin_users_disable()}
                    </DropdownMenuItem>
                    <DropdownMenuItem variant="danger" onClick={() => setConfirm('delete')}>
                      {m.admin_users_delete_ellipsis()}
                    </DropdownMenuItem>
                  </>
                ) : null}
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>

        <ConfirmDialog
          isOpen={confirm === 'enable'}
          onOpenChange={(o) => !o && closeConfirm()}
          title={
            <Rich
              text={m.admin_users_confirm_enable_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          }
          description={m.admin_users_confirm_enable_description()}
          confirmLabel={m.admin_users_enable()}
          variant="primary"
          isPending={setStatus.isPending}
          error={setStatus.error}
          onConfirm={() => setStatus.mutate('active')}
        />
        <ConfirmDialog
          isOpen={confirm === 'disable'}
          onOpenChange={(o) => !o && closeConfirm()}
          title={
            <Rich
              text={m.admin_users_confirm_disable_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          }
          description={m.admin_users_confirm_disable_description()}
          confirmLabel={m.admin_users_disable()}
          isPending={setStatus.isPending}
          error={setStatus.error}
          onConfirm={() => setStatus.mutate('disabled')}
        />
        <ConfirmDialog
          isOpen={confirm === 'reset-mfa'}
          onOpenChange={(o) => !o && closeConfirm()}
          title={
            <Rich
              text={m.admin_users_confirm_reset_mfa_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          }
          description={
            <Rich
              text={m.admin_users_confirm_reset_mfa_description({
                name: user.firstName || user.name,
              })}
              tags={{ name: emphasis }}
            />
          }
          confirmLabel={m.admin_users_reset_mfa()}
          isPending={resetMfa.isPending}
          error={resetMfa.error}
          onConfirm={() => resetMfa.mutate()}
        />
        <ConfirmDialog
          isOpen={confirm === 'remove-photo'}
          onOpenChange={(o) => !o && closeConfirm()}
          title={
            <Rich
              text={m.admin_users_confirm_remove_photo_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          }
          confirmLabel={m.admin_users_remove_photo()}
          isPending={removePhoto.isPending}
          error={removePhoto.error}
          onConfirm={() => removePhoto.mutate()}
        />
        <ConfirmDialog
          isOpen={confirm === 'cancel-invitation'}
          onOpenChange={(o) => !o && closeConfirm()}
          title={
            <Rich
              text={m.admin_users_cancel_invitation_confirm_title({ email: user.email })}
              tags={{ email: emphasis }}
            />
          }
          description={m.admin_users_cancel_invitation_confirm_description()}
          confirmLabel={m.admin_users_cancel_invitation()}
          isPending={cancelInvitation.isPending}
          error={cancelInvitation.error}
          onConfirm={() => cancelInvitation.mutate()}
        />
        {confirm === 'delete' ? (
          <DeleteUserDialog
            user={user}
            onOpenChange={(o) => !o && closeConfirm()}
            onDisableInstead={() => {
              closeConfirm();
              setStatus.mutate('disabled');
            }}
          />
        ) : null}
        {confirm === 'change-role' ? (
          <ChangeRoleDialog user={user} onOpenChange={(o) => !o && closeConfirm()} />
        ) : null}
      </TableCell>
    </TableRow>
  );
}

function InstanceRoleToggle({
  value,
  onChange,
}: {
  value: InstanceRole;
  onChange: (v: InstanceRole) => void;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={m.admin_users_field_instance_role()}
      className="inline-flex w-fit gap-0.5 rounded-md border border-border p-0.5"
    >
      {(['member', 'admin'] as const).map((r) => (
        <button
          key={r}
          type="button"
          role="radio"
          aria-checked={value === r}
          onClick={() => onChange(r)}
          className={cn(
            'rounded px-3 py-1 text-sm font-medium transition-colors',
            value === r
              ? 'bg-primary text-primary-foreground'
              : 'text-foreground hover:bg-foreground/5',
          )}
        >
          {instanceRoleName(r)}
        </button>
      ))}
    </div>
  );
}

function ChangeRoleDialog({
  user,
  onOpenChange,
}: {
  user: AdminUser;
  onOpenChange: (open: boolean) => void;
}) {
  const [role, setRole] = useState(user.instanceRole);
  const queryClient = useQueryClient();
  const update = useMutation({
    mutationFn: () => updateUserInstanceRole(user.id, role),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['users'] });
      onOpenChange(false);
    },
  });
  return (
    <Dialog open onOpenChange={(o) => !update.isPending && onOpenChange(o)}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.admin_users_change_role_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          </DialogTitle>
        </DialogHeader>
        <DialogBody className="space-y-4">
          <InstanceRoleToggle value={role} onChange={setRole} />
          <FieldError>{update.isError ? describeError(update.error) : null}</FieldError>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)} isDisabled={update.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            variant="primary"
            isPending={update.isPending}
            isDisabled={role === user.instanceRole}
            onClick={() => update.mutate()}
          >
            {m.common_save()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function DeleteUserDialog({
  user,
  onOpenChange,
  onDisableInstead,
}: {
  user: AdminUser;
  onOpenChange: (open: boolean) => void;
  onDisableInstead: () => void;
}) {
  const [typed, setTyped] = useState('');
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: () => deleteUser(user.id, typed.trim()),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['users'] });
      onOpenChange(false);
    },
  });
  return (
    <AlertDialog
      open
      onOpenChange={(o) => {
        if (!o && remove.isPending) return;
        if (!o) setTyped('');
        onOpenChange(o);
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            <Rich
              text={m.admin_users_delete_title({ name: user.name })}
              tags={{ name: emphasis }}
            />
          </AlertDialogTitle>
          <AlertDialogDescription>{m.admin_users_delete_description()}</AlertDialogDescription>
        </AlertDialogHeader>
        <Field>
          <FieldLabel htmlFor="delete-user-email">
            <Rich
              text={m.common_type_to_confirm({ value: user.email })}
              tags={{
                value: (s) => (
                  <span dir="ltr" className="font-medium text-foreground">
                    {s}
                  </span>
                ),
              }}
            />
          </FieldLabel>
          <Input
            id="delete-user-email"
            dir="ltr"
            autoComplete="off"
            autoFocus
            spellCheck={false}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
          />
        </Field>
        <FieldError>{remove.isError ? describeError(remove.error) : null}</FieldError>
        <AlertDialogFooter>
          <AlertDialogCancel isDisabled={remove.isPending}>{m.common_cancel()}</AlertDialogCancel>
          <Button variant="primary" onClick={onDisableInstead} isDisabled={remove.isPending}>
            {m.admin_users_disable_instead()}
          </Button>
          <Button
            variant="danger"
            isPending={remove.isPending}
            isDisabled={typed.trim() !== user.email}
            onClick={() => remove.mutate()}
          >
            {m.common_delete()}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function InviteForm({
  policy,
  isPending,
  error,
  onCancel,
  onSubmit,
}: {
  policy?: InstanceSettings;
  isPending: boolean;
  error: unknown;
  onCancel: () => void;
  onSubmit: (input: InviteRequest) => void;
}) {
  const [email, setEmail] = useState('');
  const [instanceRole, setInstanceRole] = useState<InstanceRole>('member');
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [grants, setGrants] = useState<{ project: string; role: AssignableProjectRole }[]>([]);

  const groupsQuery = useQuery(groupsQueryOptions);
  const projectsQuery = useQuery(projectsQueryOptions);
  const projects = projectsQuery.data ?? [];
  const permissionQueries = useQueries({
    queries: projects.map((p) => permissionsQueryOptions(p.slug)),
  });
  const grantable = projects.filter((_p, i) => {
    const rules = permissionQueries[i]?.data?.permissions;
    return rules ? can(rules, 'member', 'grant-privileges') : false;
  });
  // With no policy read, nothing is known to be hidden, so every built-in is
  // offered; the server refuses a hidden one either way.
  const hiddenRoles = policy?.hiddenBuiltInRoles ?? [];
  const roleOptions = assignableProjectRoles.filter(
    (r) => r === 'admin' || !hiddenRoles.includes(r),
  );
  const defaultRole = roleOptions.includes('member') ? 'member' : (roleOptions[0] ?? 'admin');

  const groups = groupsQuery.data ?? [];
  const selectedGroups = groups.filter((g) => groupIds.includes(g.id));
  const availableGroups = groups.filter((g) => !groupIds.includes(g.id));
  const addedProjectSlugs = new Set(grants.map((g) => g.project));
  const offeredProjects = grantable.filter((p) => !addedProjectSlugs.has(p.slug));

  function projectName(slug: string): string {
    return projects.find((p) => p.slug === slug)?.name ?? slug;
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    onSubmit({
      email: email.trim(),
      instanceRole,
      groups: groupIds,
      projects: grants.map((g) => ({ project: g.project, roles: [g.role] })),
      sendMail: true,
    });
  }

  return (
    <form onSubmit={submit}>
      <DialogHeader>
        <DialogTitle>{m.admin_users_invite()}</DialogTitle>
      </DialogHeader>
      <DialogBody className="space-y-4">
        <Field>
          <FieldLabel htmlFor="invite-email">{m.admin_users_field_email()}</FieldLabel>
          <Input
            id="invite-email"
            type="email"
            dir="ltr"
            autoFocus
            required
            autoComplete="off"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </Field>
        <Field>
          <FieldLabel>{m.admin_users_field_instance_role()}</FieldLabel>
          <InstanceRoleToggle value={instanceRole} onChange={setInstanceRole} />
        </Field>
        <Field>
          <FieldLabel hint={m.common_optional()}>{m.admin_users_field_groups()}</FieldLabel>
          <div className="flex flex-wrap items-center gap-1.5">
            {selectedGroups.map((g) => (
              <Badge key={g.id} variant="shaded" className="gap-1 py-1 ps-2 pe-1">
                <bdi>{g.name}</bdi>
                <IconButton
                  type="button"
                  variant="ghost-muted"
                  size="xs"
                  className="size-4 rounded-sm"
                  aria-label={m.admin_users_remove_group({ name: g.name })}
                  tooltip={m.common_remove()}
                  onClick={() => setGroupIds((ids) => ids.filter((id) => id !== g.id))}
                >
                  <XIcon className="size-3" />
                </IconButton>
              </Badge>
            ))}
            <DropdownMenu>
              <DropdownMenuTrigger
                disabled={availableGroups.length === 0}
                className={buttonVariants({ variant: 'ghost', size: 'xs' })}
              >
                <PlusIcon />
                {m.admin_users_add_group()}
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start">
                {availableGroups.length === 0 ? (
                  <DropdownMenuLabel>{m.admin_users_no_groups_yet()}</DropdownMenuLabel>
                ) : (
                  availableGroups.map((g) => (
                    <DropdownMenuItem
                      key={g.id}
                      onClick={() => setGroupIds((ids) => [...ids, g.id])}
                    >
                      <bdi>{g.name}</bdi>
                    </DropdownMenuItem>
                  ))
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          {/* The picker is the only thing the group list is for, so its
              failure says so here and leaves the rest of the invite alone. */}
          <FieldError>{groupsQuery.isError ? m.admin_users_groups_unavailable() : null}</FieldError>
        </Field>
        <Field>
          <FieldLabel hint={m.common_optional()}>{m.admin_users_field_projects()}</FieldLabel>
          <div className="space-y-1.5">
            {grants.map((g, i) => (
              <div key={g.project} className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate text-sm">
                  <bdi>{projectName(g.project)}</bdi>
                </span>
                <DropdownMenu>
                  <DropdownMenuTrigger
                    className={buttonVariants({ variant: 'outline', size: 'xs' })}
                  >
                    {roleName(g.role)}
                    <ChevronDownIcon className="size-3" />
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    {roleOptions.map((r) => (
                      <DropdownMenuItem
                        key={r}
                        role="menuitemradio"
                        aria-checked={g.role === r}
                        onClick={() =>
                          setGrants((rows) =>
                            rows.map((row, j) => (j === i ? { ...row, role: r } : row)),
                          )
                        }
                      >
                        {roleName(r)}
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
                <IconButton
                  type="button"
                  variant="ghost-muted"
                  size="xs"
                  aria-label={m.admin_users_remove_project({ name: projectName(g.project) })}
                  tooltip={m.common_remove()}
                  onClick={() => setGrants((rows) => rows.filter((_row, j) => j !== i))}
                >
                  <XIcon />
                </IconButton>
              </div>
            ))}
            {offeredProjects.length > 0 ? (
              <DropdownMenu>
                <DropdownMenuTrigger className={buttonVariants({ variant: 'ghost', size: 'sm' })}>
                  <PlusIcon />
                  {m.admin_users_add_project()}
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start">
                  {offeredProjects.map((p) => (
                    <DropdownMenuItem
                      key={p.slug}
                      onClick={() =>
                        setGrants((rows) => [...rows, { project: p.slug, role: defaultRole }])
                      }
                    >
                      <bdi>{p.name}</bdi>
                    </DropdownMenuItem>
                  ))}
                </DropdownMenuContent>
              </DropdownMenu>
            ) : grants.length === 0 ? (
              <p className="text-sm text-accent">{m.admin_users_no_grantable_projects()}</p>
            ) : null}
          </div>
        </Field>
        <FieldError>{error ? describeError(error) : null}</FieldError>
      </DialogBody>
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onCancel} isDisabled={isPending}>
          {m.common_cancel()}
        </Button>
        <Button type="submit" variant="primary" isPending={isPending} isDisabled={!email.trim()}>
          {m.admin_users_invite_submit()}
        </Button>
      </DialogFooter>
    </form>
  );
}

function LinkResultPanel({
  kind,
  email,
  mutation,
  onDone,
}: {
  kind: 'invite' | 'reset';
  email: string;
  mutation: UseMutationResult<IssuedLink, unknown, LinkActionInput>;
  onDone: () => void;
}) {
  const result = mutation.data;
  const title =
    kind === 'invite'
      ? m.admin_users_invite_link_title({ email })
      : m.admin_users_reset_link_title({ email });
  return (
    <>
      <DialogHeader>
        <DialogTitle>
          <Rich text={title} tags={{ email: emphasis }} />
        </DialogTitle>
      </DialogHeader>
      <DialogBody className="space-y-4">
        {mutation.isPending ? (
          <div className="flex justify-center py-6">
            <Spinner className="text-accent" />
          </div>
        ) : mutation.isError ? (
          <FieldError>{describeError(mutation.error)}</FieldError>
        ) : result ? (
          <>
            <p
              className={cn(
                'rounded-md border px-3 py-2 text-sm',
                result.mailSent
                  ? 'border-info/20 bg-info/10 text-info'
                  : 'border-warning/20 bg-warning/10 text-warning',
              )}
            >
              {result.mailSent ? (
                <Rich text={m.admin_users_link_sent({ email })} tags={{ email: emphasis }} />
              ) : (
                <Rich
                  text={m.admin_users_link_no_mail({ name: email })}
                  tags={{ name: emphasis }}
                />
              )}
            </p>
            <CopyBox
              label={
                kind === 'invite'
                  ? m.admin_users_link_label_invite()
                  : m.admin_users_link_label_reset()
              }
              value={result.link}
            />
            <p className="text-sm text-accent">{m.admin_users_link_hint()}</p>
          </>
        ) : null}
      </DialogBody>
      <DialogFooter>
        {mutation.isPending ? null : mutation.isError ? (
          <Button variant="ghost" onClick={onDone}>
            {m.common_cancel()}
          </Button>
        ) : (
          <Button variant="primary" onClick={onDone}>
            {m.admin_users_link_done()}
          </Button>
        )}
      </DialogFooter>
    </>
  );
}

function UserDetailSheet({
  user,
  isSelf,
  policy,
  onClose,
}: {
  user: AdminUser | null;
  isSelf: boolean;
  policy?: InstanceSettings;
  onClose: () => void;
}) {
  return (
    <Sheet open={user !== null} onOpenChange={(o) => !o && onClose()}>
      <SheetContent>
        {user ? (
          <>
            <SheetHeader>
              <div className="flex items-center gap-3">
                <Avatar name={user.name || user.email} photoUrl={user.photoUrl} size="lg" />
                <div className="min-w-0">
                  <SheetTitle className="flex items-center gap-2">
                    {user.name ? (
                      <bdi className="truncate">{user.name}</bdi>
                    ) : (
                      <span className="text-muted">{m.admin_users_name_not_set()}</span>
                    )}
                    {isSelf ? (
                      <span className="text-sm font-normal text-accent">{m.admin_users_you()}</span>
                    ) : null}
                  </SheetTitle>
                  <SheetDescription dir="ltr">{user.email}</SheetDescription>
                </div>
              </div>
            </SheetHeader>
            <SheetBody className="space-y-6">
              <section>
                <h3 className="mb-2 text-sm font-medium text-accent">
                  {m.admin_users_detail_groups()}
                </h3>
                {user.groups.length > 0 ? (
                  <div className="flex flex-wrap gap-1">
                    {user.groups.map((g) => (
                      <Badge key={g.id} variant="shaded">
                        <bdi>{g.name}</bdi>
                      </Badge>
                    ))}
                  </div>
                ) : (
                  <p className="text-sm text-accent">{m.admin_users_detail_no_groups()}</p>
                )}
              </section>
              <section>
                <h3 className="mb-2 text-sm font-medium text-accent">
                  {m.admin_users_detail_security()}
                </h3>
                <dl className="grid grid-cols-2 gap-x-3 gap-y-2 text-sm">
                  <dt className="text-accent">{m.admin_users_column_instance_role()}</dt>
                  <dd>{instanceRoleName(user.instanceRole)}</dd>
                  <dt className="text-accent">{m.admin_users_column_status()}</dt>
                  <dd>
                    <StatusBadge user={user} />
                  </dd>
                  <dt className="text-accent">{m.admin_users_column_two_step()}</dt>
                  <dd>
                    <TwoStepSummary user={user} policy={policy} />
                  </dd>
                  <dt className="text-accent">{m.admin_users_detail_last_login()}</dt>
                  <dd>
                    {user.lastLoginAt ? (
                      <time dateTime={user.lastLoginAt} title={fullTime(user.lastLoginAt)}>
                        {timeAgo(user.lastLoginAt)}
                      </time>
                    ) : (
                      m.admin_users_never()
                    )}
                  </dd>
                </dl>
              </section>
              <p className="text-sm text-accent">{m.admin_users_detail_more_soon()}</p>
            </SheetBody>
          </>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
