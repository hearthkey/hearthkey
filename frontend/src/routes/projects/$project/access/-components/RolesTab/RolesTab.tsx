import { useState } from 'react';
import type { MouseEvent } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import {
  CopyIcon,
  EyeIcon,
  EyeOffIcon,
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
import { ConfirmDialog, RoleDialog } from '@/components/platform';
import type { RoleDraft } from '@/components/platform';
import {
  createRole,
  deleteRole,
  describeError,
  permissionsQueryOptions,
  rolePageQueryOptions,
  rolesKey,
  setRoleHidden,
} from '@/lib/api';
import type { Role } from '@/lib/api';
import { can } from '@/lib/can';
import { usePagination, useSearchBox } from '@/lib/pagination';
import type { TabAddress } from '../members';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/** A click on the row itself, never one that landed on a control inside it. */
const onRow = (open: () => void) => (event: MouseEvent) => {
  if (!(event.target as HTMLElement).closest('a,button')) open();
};

/**
 * The project's roles, built-in and custom, in one table. A row opens the
 * role's editor, which is read-only for a built-in one; the row menu
 * duplicates, hides or shows a built-in role in this project's pickers, and
 * deletes a custom one.
 */
export function RolesTab({ project, address }: { project: string; address: TabAddress }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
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
    void navigate({
      to: '/projects/$project/access/roles/$slug',
      params: { project, slug: role.slug },
    });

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
          <Button variant="primary" className="ms-auto" onClick={() => setCreating('new')}>
            <PlusIcon />
            {m.roles_new()}
          </Button>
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
                    <Link
                      to="/projects/$project/access/roles/$slug"
                      params={{ project, slug: role.slug }}
                      className="font-medium underline-offset-2 hover:underline"
                    >
                      <bdi>{role.name}</bdi>
                    </Link>
                    {role.hidden ? (
                      <Badge variant="outline">
                        {role.hiddenBy === 'instance'
                          ? m.roles_hidden_by_instance()
                          : m.roles_hidden_badge()}
                      </Badge>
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
                  {role.builtIn ? m.roles_built_in_badge() : m.roles_custom_badge()}
                </TableCell>
                {/* A built-in role lives in code, not a row, so the server
                    counts no memberships for it: no count rather than a 0. */}
                <TableCell className="whitespace-nowrap text-label">
                  {role.builtIn ? null : m.roles_assigned_count({ count: role.assignedCount })}
                </TableCell>
                <RoleActions
                  role={role}
                  mayCreate={may('create')}
                  // Admin cannot be hidden, and one the instance hides is not
                  // the project's to show.
                  mayHide={
                    may('edit') &&
                    role.builtIn &&
                    role.slug !== 'admin' &&
                    role.hiddenBy !== 'instance'
                  }
                  mayDelete={may('delete') && !role.builtIn}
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
