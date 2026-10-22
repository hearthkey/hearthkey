import { Fragment, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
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
import {
  assignableProjectRoles,
  deleteUser,
  describeError,
  groupListQueryOptions,
  permissionsQueryOptions,
  projectsQueryOptions,
  removeUserPhoto,
  resendInvite,
  resetUserMfa,
  sendPasswordReset,
  setUserStatus,
  statusQueryOptions,
  updateUserInstanceRole,
  userCountQueryOptions,
  userPageQueryOptions,
  usersKey,
} from '@/lib/api';
import type {
  AdminUser,
  AssignableProjectRole,
  InstanceRole,
  InviteProjectGrant,
  IssuedLink,
  OrganizationScope,
  UserStatus,
} from '@/lib/api';
import { can } from '@/lib/can';
import { cn } from '@/lib/cn';
import { fullTime, timeAgo } from '@/lib/format';
import { Rich } from '@/lib/i18n';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { roleName } from '@/lib/roles';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';
import { ConfirmDialog } from '../ConfirmDialog';
import { CopyBox } from '../CopyBox';

/** The table's part of its page's address, and how to change each part. */
export interface UserAdminAddress {
  search?: string;
  status?: UserStatus;
  cursor?: string;
  /** Replaces the entry with this search text, back at the first page. */
  onSearch: (text: string | undefined) => void;
  /** Replaces the entry with this status (undefined for every one), back at the first page. */
  onStatus: (status: UserStatus | undefined) => void;
  /** Moves to the page `cursor` starts, pushing an entry unless `replace`. */
  onCursor: (cursor: string | undefined, replace: boolean) => void;
}

/** One role the invite dialog offers for where the person is invited. */
export interface InviteRoleOption {
  value: string;
  label: string;
}

/** What the invite dialog collects; the page turns it into its own request. */
export interface UserInvite {
  email: string;
  /** One of `inviteRoles`. */
  role: string;
  groups: string[];
  /** Instance only: the projects the person joins, and as what. */
  projects: InviteProjectGrant[];
  sendMail: boolean;
}

export interface UserAdminProps {
  /** Absent: every account on the instance. Present: one organization's people. */
  scope?: OrganizationScope;
  address: UserAdminAddress;
  /** The roles the invite offers where the person is invited, the first one the default. */
  inviteRoles: InviteRoleOption[];
  /** What the invite's role field is called. */
  inviteRoleLabel: string;
  invite: (input: UserInvite) => Promise<IssuedLink>;
  /** Whether the caller may invite, and change and remove the accounts listed. */
  may: { invite: boolean; edit: boolean; delete: boolean };
  /** Beside the Invite button when something turns it off (organizations turned off): why. */
  inviteRefusal?: ReactNode;
  /** Whether a policy requires a second step of this person now, for the "None" badge. */
  requiresMfa?: (user: AdminUser) => boolean;
  /** Built-in project roles the invite's project picker leaves out. */
  hiddenProjectRoles?: string[];
  /**
   * A person who holds a membership here but whose account is not this
   * scope's: listed after the scope's own, with no account actions.
   */
  isExternal?: (user: AdminUser) => boolean;
}

type StatusFilter = 'all' | UserStatus;

/** The statuses counted above the table, in the order the sentence names them. */
const countedStatuses = ['active', 'invited', 'disabled'] as const;

type LinkActionInput =
  | { kind: 'invite'; input: UserInvite }
  | { kind: 'resend'; id: string }
  | { kind: 'copy-link'; id: string }
  | { kind: 'reset'; id: string };

type Panel =
  null | { mode: 'invite' } | { mode: 'result'; kind: 'invite' | 'reset'; email: string };

const emphasis = (s: string) => <span className="font-medium text-foreground">{s}</span>;

/** "Member" as an instance role: a different word than the project role of
 * the same slug, which the roles catalogue names "Developer" (`roleName`). */
function instanceRoleName(role: InstanceRole): string {
  return role === 'admin' ? m.role_admin() : m.admin_users_role_member();
}

/**
 * In place of an instance role, for a person an organization owns: the
 * organization, whose administrators manage the account.
 */
function OwnedBy({ user }: { user: AdminUser }) {
  return (
    <Badge variant="outline">
      <Rich
        text={m.admin_users_owned_by({ organization: user.organization?.name ?? '' })}
        tags={{ org: (s) => s }}
      />
    </Badge>
  );
}

/**
 * The people of a scope: every account on the instance (the instance's users
 * page), or one organization's own people and, after them, the members it
 * has from outside (its People tab). One page of them, searched and filtered
 * by status on the server; inviting, resending an invitation, a new link or
 * a password reset, enabling and disabling, resetting two-step and deleting.
 * An invitation's or a reset's link is a mutation answer shown once, never a
 * query. Someone's own row drops the actions that would lock them out.
 */
export function UserAdmin({
  scope,
  address,
  inviteRoles,
  inviteRoleLabel,
  invite,
  may,
  inviteRefusal,
  requiresMfa = () => false,
  hiddenProjectRoles = [],
  isExternal = () => false,
}: UserAdminProps) {
  const selfId = useSession()?.user.id;
  const queryClient = useQueryClient();
  const invalidate = () => queryClient.invalidateQueries({ queryKey: usersKey(scope) });
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  const status: StatusFilter = address.status ?? 'all';
  const [panel, setPanel] = useState<Panel>(null);
  const [detail, setDetail] = useState<AdminUser | null>(null);

  const runLinkAction = (vars: LinkActionInput): Promise<IssuedLink> => {
    switch (vars.kind) {
      case 'invite':
        return invite(vars.input);
      case 'resend':
        return resendInvite(vars.id, true, scope);
      case 'copy-link':
        return resendInvite(vars.id, false, scope);
      case 'reset':
        return sendPasswordReset(vars.id, true, scope);
    }
  };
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
    linkAction.mutate({ kind, id: user.id });
  }

  const [active, invited, disabled] = useSuspenseQueries({
    queries: countedStatuses.map((s) => userCountQueryOptions(s, scope)),
  }).map((q) => q.data);
  const counts = { active, invited, disabled };

  const { data: page, pagination } = usePagination(
    {
      filters: { status: address.status ?? ('' as const), search: address.search ?? '' },
      cursor: address.cursor,
      setCursor: address.onCursor,
    },
    (params) => userPageQueryOptions(params, scope),
    (d) => d.items.length,
  );
  // On the instance's list, wherever organizations are on or one owns
  // someone on this page; a scope's own list is all one organization's.
  const organizationsOn = useQuery(statusQueryOptions).data?.features.organizations ?? false;
  const showOrganization = !scope && (organizationsOn || page.items.some((u) => u.organization));
  const columns = (scope ? 7 : 8) + (showOrganization ? 1 : 0);
  // The scope's own people come first and its members from outside after
  // them, as the server orders them; the second kind gets a heading of its own.
  const firstExternal = page.items.findIndex(isExternal);

  return (
    <>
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
        <StatusFilterMenu
          value={status}
          onChange={(next) => address.onStatus(next === 'all' ? undefined : next)}
        />
        {may.invite ? (
          <div className="ms-auto flex items-center gap-3">
            {inviteRefusal}
            <Button
              variant="primary"
              isDisabled={!!inviteRefusal}
              onClick={() => {
                linkAction.reset();
                setPanel({ mode: 'invite' });
              }}
            >
              <PlusIcon />
              {m.admin_users_invite()}
            </Button>
          </div>
        ) : null}
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.admin_users_column_name()}</TableHead>
            <TableHead>{m.admin_users_column_email()}</TableHead>
            {showOrganization ? <TableHead>{m.admin_users_column_organization()}</TableHead> : null}
            {scope ? null : <TableHead>{m.admin_users_column_instance_role()}</TableHead>}
            <TableHead>{m.admin_users_column_status()}</TableHead>
            <TableHead>{m.admin_users_column_two_step()}</TableHead>
            <TableHead>{m.admin_users_column_groups()}</TableHead>
            <TableHead>{m.admin_users_column_last_sign_in()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={columns}>{m.admin_users_empty()}</TableEmpty>
          ) : (
            page.items.map((u, index) => (
              <Fragment key={u.id}>
                {index === firstExternal ? (
                  <TableRow className="hover:bg-transparent">
                    <TableCell colSpan={columns} className="pt-5 text-sm font-medium text-accent">
                      {m.admin_users_external_heading()}
                    </TableCell>
                  </TableRow>
                ) : null}
                <UserRow
                  scope={scope}
                  showOrganization={showOrganization}
                  user={u}
                  isSelf={u.id === selfId}
                  isExternal={isExternal(u)}
                  may={may}
                  requiresMfa={requiresMfa(u)}
                  onOpenDetail={setDetail}
                  onSendLink={sendLink}
                />
              </Fragment>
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
              scope={scope}
              roles={inviteRoles}
              roleLabel={inviteRoleLabel}
              hiddenProjectRoles={hiddenProjectRoles}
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
        scope={scope}
        user={detail}
        isSelf={detail?.id === selfId}
        requiresMfa={detail ? requiresMfa(detail) : false}
        onClose={() => setDetail(null)}
      />
    </>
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

/** "None" is highlighted only while a two-step policy currently requires it
 * of this person; otherwise it is a plain dash, which is also what an unread
 * policy leaves. */
function TwoStepSummary({ user, requiresMfa }: { user: AdminUser; requiresMfa: boolean }) {
  if (user.status !== 'active') return <span className="text-muted">{m.common_dash()}</span>;
  const factors: string[] = [];
  if (user.mfa.passkeys > 0) factors.push(m.admin_users_mfa_passkey());
  if (user.mfa.totp) factors.push(m.admin_users_mfa_app());
  if (factors.length > 0) return <span>{factors.join(', ')}</span>;
  if (requiresMfa) {
    return <Badge variant="warning">{m.admin_users_mfa_none()}</Badge>;
  }
  return <span className="text-muted">{m.common_dash()}</span>;
}

function UserRow({
  scope,
  showOrganization,
  user,
  isSelf,
  isExternal,
  may,
  requiresMfa,
  onOpenDetail,
  onSendLink,
}: {
  scope?: OrganizationScope;
  showOrganization: boolean;
  user: AdminUser;
  isSelf: boolean;
  isExternal: boolean;
  may: UserAdminProps['may'];
  requiresMfa: boolean;
  onOpenDetail: (user: AdminUser) => void;
  onSendLink: (kind: 'resend' | 'copy-link' | 'reset', user: AdminUser) => void;
}) {
  const queryClient = useQueryClient();
  const invalidate = () => queryClient.invalidateQueries({ queryKey: usersKey(scope) });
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
    mutationFn: (next: Exclude<UserStatus, 'invited'>) => setUserStatus(user.id, next, scope),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });
  const resetMfa = useMutation({
    mutationFn: () => resetUserMfa(user.id, scope),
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
    mutationFn: () => deleteUser(user.id, user.email, scope),
    onSuccess: async () => {
      closeConfirm();
      await invalidate();
    },
  });
  // A member from outside has an account that is not this scope's to change;
  // the instance's own pages have no such row.
  const hasMenu = !isExternal && (may.edit || may.delete);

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
          {isExternal ? <Badge variant="outline">{m.admin_users_external()}</Badge> : null}
        </span>
      </TableCell>
      <TableCell dir="ltr" className="text-accent">
        {user.email}
      </TableCell>
      {showOrganization ? (
        <TableCell className="text-label">
          {user.organization ? (
            <bdi>{user.organization.name}</bdi>
          ) : (
            <span className="text-muted">{m.common_dash()}</span>
          )}
        </TableCell>
      ) : null}
      {scope ? null : (
        <TableCell>
          {user.instanceRole === null ? (
            // Owned by an organization, which the column beside this names.
            <span className="text-muted">{m.common_dash()}</span>
          ) : (
            <Badge variant={user.instanceRole === 'admin' ? 'default' : 'outline'}>
              {instanceRoleName(user.instanceRole)}
            </Badge>
          )}
        </TableCell>
      )}
      <TableCell>
        <StatusBadge user={user} />
      </TableCell>
      <TableCell>
        <TwoStepSummary user={user} requiresMfa={requiresMfa} />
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
        {hasMenu ? (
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
                  {may.edit ? (
                    <>
                      <DropdownMenuItem onClick={() => onSendLink('resend', user)}>
                        {m.admin_users_resend_invite()}
                      </DropdownMenuItem>
                      <DropdownMenuItem onClick={() => onSendLink('copy-link', user)}>
                        {m.admin_users_copy_new_link()}
                      </DropdownMenuItem>
                    </>
                  ) : null}
                  {may.delete ? (
                    <>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        variant="danger"
                        onClick={() => setConfirm('cancel-invitation')}
                      >
                        {m.admin_users_cancel_invitation()}
                      </DropdownMenuItem>
                    </>
                  ) : null}
                </>
              ) : user.status === 'disabled' ? (
                <>
                  {may.edit ? (
                    <DropdownMenuItem onClick={() => setConfirm('enable')}>
                      {m.admin_users_enable()}
                    </DropdownMenuItem>
                  ) : null}
                  {may.delete ? (
                    <>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="danger" onClick={() => setConfirm('delete')}>
                        {m.admin_users_delete_ellipsis()}
                      </DropdownMenuItem>
                    </>
                  ) : null}
                </>
              ) : (
                <>
                  {/* The instance role and the photo are the instance's alone,
                      and an owned person holds no instance role. */}
                  {!scope && may.edit && user.instanceRole !== null ? (
                    <DropdownMenuItem onClick={() => setConfirm('change-role')}>
                      {m.admin_users_change_role()}
                    </DropdownMenuItem>
                  ) : null}
                  {may.edit ? (
                    <DropdownMenuItem onClick={() => onSendLink('reset', user)}>
                      {m.admin_users_send_reset_link()}
                    </DropdownMenuItem>
                  ) : null}
                  {!isSelf && may.edit ? (
                    <DropdownMenuItem onClick={() => setConfirm('reset-mfa')}>
                      {m.admin_users_reset_mfa()}
                    </DropdownMenuItem>
                  ) : null}
                  {!scope && user.photoUrl && may.edit ? (
                    <DropdownMenuItem onClick={() => setConfirm('remove-photo')}>
                      {m.admin_users_remove_photo()}
                    </DropdownMenuItem>
                  ) : null}
                  {!isSelf ? (
                    <>
                      <DropdownMenuSeparator />
                      {may.edit ? (
                        <DropdownMenuItem onClick={() => setConfirm('disable')}>
                          {m.admin_users_disable()}
                        </DropdownMenuItem>
                      ) : null}
                      {may.delete ? (
                        <DropdownMenuItem variant="danger" onClick={() => setConfirm('delete')}>
                          {m.admin_users_delete_ellipsis()}
                        </DropdownMenuItem>
                      ) : null}
                    </>
                  ) : null}
                </>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}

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
            scope={scope}
            user={user}
            mayDisable={may.edit}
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

/** One of a few roles, as a segmented row of buttons that behave as radios. */
function RoleToggle({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: InviteRoleOption[];
  value: string;
  onChange: (v: string) => void;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="inline-flex w-fit gap-0.5 rounded-md border border-border p-0.5"
    >
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-checked={value === option.value}
          onClick={() => onChange(option.value)}
          className={cn(
            'rounded px-3 py-1 text-sm font-medium transition-colors',
            value === option.value
              ? 'bg-primary text-primary-foreground'
              : 'text-foreground hover:bg-foreground/5',
          )}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

const instanceRoleOptions = (): InviteRoleOption[] =>
  (['member', 'admin'] as const).map((r) => ({ value: r, label: instanceRoleName(r) }));

function ChangeRoleDialog({
  user,
  onOpenChange,
}: {
  user: AdminUser;
  onOpenChange: (open: boolean) => void;
}) {
  // Offered only for an instance-level person, who always holds one.
  const [role, setRole] = useState<InstanceRole>(user.instanceRole ?? 'member');
  const queryClient = useQueryClient();
  const update = useMutation({
    mutationFn: () => updateUserInstanceRole(user.id, role),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: usersKey() });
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
          <RoleToggle
            label={m.admin_users_field_instance_role()}
            options={instanceRoleOptions()}
            value={role}
            onChange={(next) => setRole(next as InstanceRole)}
          />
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
  scope,
  user,
  mayDisable,
  onOpenChange,
  onDisableInstead,
}: {
  scope?: OrganizationScope;
  user: AdminUser;
  mayDisable: boolean;
  onOpenChange: (open: boolean) => void;
  onDisableInstead: () => void;
}) {
  const [typed, setTyped] = useState('');
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: () => deleteUser(user.id, typed.trim(), scope),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: usersKey(scope) });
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
          {mayDisable ? (
            <Button variant="primary" onClick={onDisableInstead} isDisabled={remove.isPending}>
              {m.admin_users_disable_instead()}
            </Button>
          ) : null}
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
  scope,
  roles,
  roleLabel,
  hiddenProjectRoles,
  isPending,
  error,
  onCancel,
  onSubmit,
}: {
  scope?: OrganizationScope;
  roles: InviteRoleOption[];
  roleLabel: string;
  hiddenProjectRoles: string[];
  isPending: boolean;
  error: unknown;
  onCancel: () => void;
  onSubmit: (input: UserInvite) => void;
}) {
  const [email, setEmail] = useState('');
  const [role, setRole] = useState(roles[0]?.value ?? '');
  const [groupIds, setGroupIds] = useState<string[]>([]);
  const [grants, setGrants] = useState<{ project: string; role: AssignableProjectRole }[]>([]);

  const groupsQuery = useQuery(groupListQueryOptions(scope));
  // Projects are offered on the instance's own invitation only: an
  // organization's people reach its projects through its Access tab.
  const projectsQuery = useQuery({ ...projectsQueryOptions, enabled: !scope });
  const projects = scope ? [] : (projectsQuery.data ?? []);
  const permissionQueries = useQueries({
    queries: projects.map((p) => permissionsQueryOptions(p.slug)),
  });
  const grantable = projects.filter((_p, i) => {
    const rules = permissionQueries[i]?.data?.permissions;
    return rules ? can(rules, 'member', 'grant-privileges') : false;
  });
  // With no policy read, nothing is known to be hidden, so every built-in is
  // offered; the server refuses a hidden one either way.
  const roleOptions = assignableProjectRoles.filter(
    (r) => r === 'admin' || !hiddenProjectRoles.includes(r),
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
      role,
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
          <FieldLabel>{roleLabel}</FieldLabel>
          <RoleToggle label={roleLabel} options={roles} value={role} onChange={setRole} />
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
        {scope ? null : (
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
        )}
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
  scope,
  user,
  isSelf,
  requiresMfa,
  onClose,
}: {
  scope?: OrganizationScope;
  user: AdminUser | null;
  isSelf: boolean;
  requiresMfa: boolean;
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
                  {scope ? null : (
                    <>
                      <dt className="text-accent">{m.admin_users_column_instance_role()}</dt>
                      <dd>
                        {user.instanceRole === null ? (
                          <OwnedBy user={user} />
                        ) : (
                          instanceRoleName(user.instanceRole)
                        )}
                      </dd>
                    </>
                  )}
                  <dt className="text-accent">{m.admin_users_column_status()}</dt>
                  <dd>
                    <StatusBadge user={user} />
                  </dd>
                  <dt className="text-accent">{m.admin_users_column_two_step()}</dt>
                  <dd>
                    <TwoStepSummary user={user} requiresMfa={requiresMfa} />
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

/** The instance's own choice for an invitation: its two instance roles, Member first. */
export const instanceInviteRoles = instanceRoleOptions;
