import { useState } from 'react';
import type { MouseEvent, ReactNode } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import {
  CopyIcon,
  EyeIcon,
  EyeOffIcon,
  LockIcon,
  MoreHorizontalIcon,
  PlusIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Badge,
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  FieldError,
  IconButton,
  Input,
  Pagination,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog } from '../../ConfirmDialog';
import { RoleDialog } from '../../RoleDialog';
import type { RoleDraft } from '../../RoleDialog';
import {
  createRole,
  deleteRole,
  describeError,
  isOrganizationScope,
  permissionsQueryOptions,
  projectQueryOptions,
  rolePageQueryOptions,
  rolesKey,
  setRoleHidden,
} from '@/lib/api';
import type { AccessScope, Role } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { isOrganizationCustomRole } from '@/lib/roles';
import type { TabAddress } from '../members';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/** A click on the row itself, never one that landed on a control inside it. */
const onRow = (open: () => void) => (event: MouseEvent) => {
  if (!(event.target as HTMLElement).closest('a,button')) open();
};

/**
 * Which level hid a built-in role, as its badge says it. One the instance or
 * the project's organization hides is locked here, and says by whom.
 */
function HiddenBadge({ role, organization }: { role: Role; organization: string }) {
  if (role.hiddenBy === 'instance' || role.hiddenBy === 'organization') {
    return (
      <Badge variant="outline">
        <LockIcon />
        {role.hiddenBy === 'instance' ? (
          m.roles_hidden_by_instance()
        ) : (
          <Rich text={m.roles_hidden_by_organization({ organization })} tags={{ org: (s) => s }} />
        )}
      </Badge>
    );
  }
  return <Badge variant="outline">{m.roles_hidden_by_project()}</Badge>;
}

/**
 * The project's roles, built-in and custom, in one table, the custom roles
 * the project's organization defines last. A row opens the role's editor,
 * which is read-only for a built-in one and for an organization's; the row
 * menu duplicates, hides or shows a built-in role in this project's pickers
 * (one a level above hides is locked), and deletes the project's own custom
 * ones.
 */
export function RolesTab({
  project,
  address,
  renderLink,
  onOpen,
  createRefusal,
}: {
  project: AccessScope;
  address: TabAddress;
  /**
   * An organization's roles open in its own editor: the link a role's name
   * is, and where a click on its row or a new role goes. A project's open at
   * `/access/roles/$slug`.
   */
  renderLink?: (role: Role, className: string, children: ReactNode) => ReactNode;
  onOpen?: (role: Role) => void;
  /** Beside New role when making one is off (organizations turned off): why. */
  createRefusal?: ReactNode;
}) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const inOrganization = isOrganizationScope(project);
  // In a project, a custom role its organization defines only reads.
  const fromOrganization = (role: Role) => !inOrganization && isOrganizationCustomRole(role);
  // The project's organization, for naming who hid a role; its layout has read it.
  const organization = useQuery({
    ...projectQueryOptions(inOrganization ? '' : project),
    enabled: !inOrganization,
  }).data?.organization;
  const may = (action: string) => can(permissions.permissions, 'role', action);
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  // Null when closed; a role when it is being duplicated; "new" for an empty one.
  const [creating, setCreating] = useState<'new' | Role | null>(null);
  const [deleting, setDeleting] = useState<Role | null>(null);

  const typed = address.search ?? '';
  const { data: page, pagination } = usePagination(
    { filters: { search: typed }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => rolePageQueryOptions(project, params),
    (d) => d.items.length,
  );

  const open = (role: Role) =>
    onOpen
      ? onOpen(role)
      : void navigate({
          to: '/access/roles/$slug',
          params: { slug: role.slug },
        });
  const linkClass = 'font-medium underline-offset-2 hover:underline';

  const create = useMutation({
    mutationFn: (draft: RoleDraft) =>
      createRole(project, {
        ...draft,
        permissions: creating === 'new' || creating === null ? [] : creating.permissions,
      }),
    onSuccess: async (role) => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
      setCreating(null);
      open(role);
    },
  });
  const remove = useMutation({
    mutationFn: (role: Role) => deleteRole(project, role.slug),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
      setDeleting(null);
    },
  });
  const hide = useMutation({
    mutationFn: ({ role, hidden }: { role: Role; hidden: boolean }) =>
      setRoleHidden(project, role.slug, hidden),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rolesKey(project) }),
  });

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <Input
          type="search"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
          placeholder={m.roles_search()}
          aria-label={m.roles_search()}
          className="max-w-56"
        />
        {may('create') ? (
          <span className="ms-auto flex items-center gap-3">
            {createRefusal}
            <Button
              variant="primary"
              isDisabled={!!createRefusal}
              onClick={() => setCreating('new')}
            >
              <PlusIcon />
              {m.roles_new()}
            </Button>
          </span>
        ) : null}
      </div>
      <FieldError className="mb-2">{hide.isError ? describeError(hide.error) : null}</FieldError>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.roles_column_name()}</TableHead>
            <TableHead>{m.roles_column_slug()}</TableHead>
            <TableHead>{m.roles_column_type()}</TableHead>
            <TableHead>{m.roles_column_assigned()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={5}>{m.roles_empty_filtered()}</TableEmpty>
          ) : (
            page.items.map((role) => (
              <TableRow key={role.slug} onClick={onRow(() => open(role))}>
                <TableCell>
                  <p className="flex flex-wrap items-center gap-2">
                    {renderLink ? (
                      renderLink(role, linkClass, <bdi>{role.name}</bdi>)
                    ) : (
                      <Link
                        to="/access/roles/$slug"
                        params={{ slug: role.slug }}
                        className={linkClass}
                      >
                        <bdi>{role.name}</bdi>
                      </Link>
                    )}
                    {role.hidden ? (
                      <HiddenBadge role={role} organization={organization?.name ?? ''} />
                    ) : null}
                  </p>
                  {role.description ? (
                    <p dir="auto" className="text-sm text-accent">
                      {role.description}
                    </p>
                  ) : null}
                </TableCell>
                <TableCell>
                  <Badge variant="code" dir="ltr">
                    {role.slug}
                  </Badge>
                </TableCell>
                <TableCell className="whitespace-nowrap text-label">
                  {role.builtIn ? (
                    m.roles_built_in_badge()
                  ) : fromOrganization(role) ? (
                    <Rich
                      text={m.roles_organization_badge({
                        organization: role.organization?.name ?? '',
                      })}
                      tags={{ org: (s) => s }}
                    />
                  ) : (
                    m.roles_custom_badge()
                  )}
                </TableCell>
                {/* A built-in role lives in code, not a row, so the server
                    counts no memberships for it: no count rather than a 0.
                    An organization's role is counted across its projects,
                    which is the organization's to show. */}
                <TableCell className="whitespace-nowrap text-label">
                  {role.builtIn || fromOrganization(role)
                    ? null
                    : m.roles_assigned_count({ count: role.assignedCount })}
                </TableCell>
                <RoleActions
                  role={role}
                  // An organization's own roles are written in its own
                  // grammar, so they are no start for a project role.
                  mayCreate={may('create') && !createRefusal && !(inOrganization && role.builtIn)}
                  // Admin cannot be hidden, and one the instance or the
                  // organization hides is not the project's to show. An
                  // organization hides project roles in its policy instead.
                  mayHide={
                    !inOrganization &&
                    may('edit') &&
                    role.builtIn &&
                    role.slug !== 'admin' &&
                    role.hiddenBy !== 'instance' &&
                    role.hiddenBy !== 'organization'
                  }
                  mayDelete={may('delete') && !role.builtIn && !fromOrganization(role)}
                  onDuplicate={() => setCreating(role)}
                  onHide={(hidden) => hide.mutate({ role, hidden })}
                  onDelete={() => setDeleting(role)}
                />
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      <RoleDialog
        isOpen={creating !== null}
        onOpenChange={(isOpen) => !isOpen && setCreating(null)}
        from={creating === 'new' || creating === null ? null : creating}
        isPending={create.isPending}
        error={create.error}
        onSubmit={(draft) => create.mutate(draft)}
      />
      {deleting ? (
        <ConfirmDialog
          isOpen
          onOpenChange={(isOpen) => !isOpen && setDeleting(null)}
          onConfirm={() => remove.mutate(deleting)}
          title={
            <Rich
              text={m.roles_delete_confirm_title({ name: deleting.name })}
              tags={{ name: (s) => s }}
            />
          }
          description={m.roles_delete_confirm_description()}
          confirmLabel={m.common_delete()}
          isPending={remove.isPending}
          error={remove.error}
        />
      ) : null}
    </>
  );
}

function RoleActions({
  role,
  mayCreate,
  mayHide,
  mayDelete,
  onDuplicate,
  onHide,
  onDelete,
}: {
  role: Role;
  mayCreate: boolean;
  mayHide: boolean;
  mayDelete: boolean;
  onDuplicate: () => void;
  onHide: (hidden: boolean) => void;
  onDelete: () => void;
}) {
  if (!mayCreate && !mayHide && !mayDelete) return <TableCell variant="action" />;
  return (
    // A menu is portalled but still a child in the React tree, so a click
    // inside it would reach the row's own handler without this.
    <TableCell variant="action" onClick={(event) => event.stopPropagation()}>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <IconButton
              variant="ghost-muted"
              size="sm"
              aria-label={m.roles_row_menu({ role: role.name })}
              tooltip={m.common_actions()}
            />
          }
        >
          <MoreHorizontalIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {mayCreate ? (
            <DropdownMenuItem onClick={onDuplicate}>
              <CopyIcon />
              {m.roles_duplicate()}
            </DropdownMenuItem>
          ) : null}
          {mayHide ? (
            <DropdownMenuItem onClick={() => onHide(!role.hidden)}>
              {role.hidden ? <EyeIcon /> : <EyeOffIcon />}
              {role.hidden ? m.roles_show_in_project() : m.roles_hide_in_project()}
            </DropdownMenuItem>
          ) : null}
          {mayDelete ? (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem variant="danger" onClick={onDelete}>
                <Trash2Icon />
                {m.common_delete()}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
    </TableCell>
  );
}
