import { useMemo, useState } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { ChevronDownIcon, ChevronRightIcon, CopyIcon, PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  FieldError,
  Icon,
  IconButton,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog, PageHeader, RoleCards, RoleDialog } from '@/components/platform';
import type { RoleDraft } from '@/components/platform';
import {
  createRole,
  deleteRole,
  describeError,
  permissionsQueryOptions,
  projectQueryOptions,
  rolesKey,
  rolesQueryOptions,
  setRoleHidden,
} from '@/lib/api';
import type { Role } from '@/lib/api';
import { can } from '@/lib/can';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/projects/$project/roles/')({
  component: RolesPage,
});

const crumbs: Crumb[] = [{ label: m.roles_title() }];

function RolesPage() {
  const { project } = Route.useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: roles } = useSuspenseQuery(rolesQueryOptions(project));
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const { data: projectRow } = useSuspenseQuery(projectQueryOptions(project));
  const mayCreate = can(permissions.permissions, 'role', 'create');
  const mayEdit = can(permissions.permissions, 'role', 'edit');
  const mayDelete = can(permissions.permissions, 'role', 'delete');
  const environments = useMemo(
    () => projectRow.environments.map((e) => e.slug),
    [projectRow.environments],
  );

  useHeader(crumbs);

  const builtIn = roles.filter((r) => r.builtIn);
  const custom = roles.filter((r) => !r.builtIn);

  // Null when closed; a role when it is being duplicated; "new" for an empty one.
  const [creating, setCreating] = useState<'new' | Role | null>(null);
  const [deleting, setDeleting] = useState<Role | null>(null);

  const create = useMutation({
    mutationFn: (draft: RoleDraft) =>
      createRole(project, {
        ...draft,
        permissions: creating === 'new' || creating === null ? [] : creating.permissions,
      }),
    onSuccess: async (role) => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
      setCreating(null);
      await navigate({
        to: '/projects/$project/roles/$slug',
        params: { project, slug: role.slug },
      });
    },
  });

  const remove = useMutation({
    mutationFn: (role: Role) => deleteRole(project, role.slug),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: rolesKey(project) });
      setDeleting(null);
    },
  });

  return (
    <section className="space-y-8">
      <PageHeader title={m.roles_title()} description={m.roles_intro()}>
        {mayCreate ? (
          <Button variant="primary" onClick={() => setCreating('new')}>
            <PlusIcon />
            {m.roles_new()}
          </Button>
        ) : null}
      </PageHeader>

      <section className="space-y-3">
        <div className="space-y-1">
          <h2 className="text-base font-semibold">{m.roles_built_in_title()}</h2>
          <p className="max-w-3xl text-sm leading-relaxed text-accent">
            {m.roles_built_in_intro()}
          </p>
        </div>
        <ul className="flex flex-col gap-2">
          {builtIn.map((role) => (
            <BuiltInRole
              key={role.slug}
              role={role}
              project={project}
              environments={environments}
              mayEdit={mayEdit}
              mayCreate={mayCreate}
              onDuplicate={() => setCreating(role)}
            />
          ))}
        </ul>
      </section>

      <section className="space-y-3">
        <h2 className="text-base font-semibold">{m.roles_custom_title()}</h2>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{m.roles_column_name()}</TableHead>
              <TableHead>{m.roles_column_slug()}</TableHead>
              <TableHead>{m.roles_column_assigned()}</TableHead>
              <TableHead variant="action" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {custom.length === 0 ? (
              <TableEmpty colSpan={4}>{m.roles_custom_empty()}</TableEmpty>
            ) : (
              custom.map((role) => (
                <TableRow key={role.slug}>
                  <TableCell>
                    <Link
                      to="/projects/$project/roles/$slug"
                      params={{ project, slug: role.slug }}
                      className="font-medium underline-offset-2 hover:underline"
                    >
                      <bdi>{role.name}</bdi>
                    </Link>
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
                    {m.roles_assigned_count({ count: role.assignedCount })}
                  </TableCell>
                  <TableCell variant="action">
                    {mayCreate ? (
                      <Button variant="ghost" size="sm" onClick={() => setCreating(role)}>
                        <CopyIcon />
                        {m.roles_duplicate()}
                      </Button>
                    ) : null}
                    {mayDelete ? (
                      <Button variant="ghost" size="sm" onClick={() => setDeleting(role)}>
                        {m.common_delete()}
                      </Button>
                    ) : null}
                  </TableCell>
                </TableRow>
              ))
            )}
          </TableBody>
        </Table>
      </section>

      <RoleDialog
        isOpen={creating !== null}
        onOpenChange={(open) => !open && setCreating(null)}
        from={creating === 'new' || creating === null ? null : creating}
        isPending={create.isPending}
        error={create.error}
        onSubmit={(draft) => create.mutate(draft)}
      />

      {deleting ? (
        <ConfirmDialog
          isOpen
          onOpenChange={(open) => !open && setDeleting(null)}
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
    </section>
  );
}

/**
 * One built-in role: its name, what it is for, and a switch that hides it
 * from this project's pickers. `admin` has no switch, because project
 * creation and the last-admin guard depend on it. No membership count: the
 * server always answers 0 for a slug that lives in code, not a row.
 */
function BuiltInRole({
  role,
  project,
  environments,
  mayEdit,
  mayCreate,
  onDuplicate,
}: {
  role: Role;
  project: string;
  environments: string[];
  mayEdit: boolean;
  mayCreate: boolean;
  onDuplicate: () => void;
}) {
  const queryClient = useQueryClient();
  const [isOpen, setIsOpen] = useState(false);
  const hide = useMutation({
    mutationFn: (hidden: boolean) => setRoleHidden(project, role.slug, hidden),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: rolesKey(project) }),
  });
  const lockedByInstance = role.hiddenBy === 'instance';

  return (
    <li className="rounded-lg border border-border bg-container">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
        <IconButton
          variant="ghost-muted"
          size="sm"
          aria-label={m.roles_show_rules({ role: role.name })}
          aria-expanded={isOpen}
          onClick={() => setIsOpen((open) => !open)}
        >
          {isOpen ? <ChevronDownIcon /> : <Icon icon={ChevronRightIcon} mirrors />}
        </IconButton>
        <div className="min-w-0">
          <p className="flex flex-wrap items-center gap-2 font-medium">
            <Link
              to="/projects/$project/roles/$slug"
              params={{ project, slug: role.slug }}
              className="underline-offset-2 hover:underline"
            >
              {role.name}
            </Link>
            <Badge variant="code" dir="ltr">
              {role.slug}
            </Badge>
            {role.hidden ? <Badge variant="outline">{m.roles_hidden_badge()}</Badge> : null}
          </p>
          {role.description ? <p className="text-sm text-accent">{role.description}</p> : null}
        </div>
        <span className="ms-auto flex flex-wrap items-center gap-3">
          {mayEdit && role.slug !== 'admin' ? (
            <span className="flex items-center gap-2">
              {lockedByInstance ? (
                <span className="text-xs text-accent">{m.roles_hidden_by_instance()}</span>
              ) : (
                <span className="text-xs text-accent">{m.roles_column_hidden()}</span>
              )}
              <Switch
                aria-label={m.roles_hidden_switch({ role: role.name })}
                checked={role.hidden}
                disabled={lockedByInstance || hide.isPending}
                onCheckedChange={(on) => hide.mutate(on)}
              />
            </span>
          ) : null}
          {mayCreate ? (
            <Button variant="ghost" size="sm" onClick={onDuplicate}>
              <CopyIcon />
              {m.roles_duplicate()}
            </Button>
          ) : null}
        </span>
      </div>
      <FieldError className="px-3 pb-2">
        {hide.isError ? describeError(hide.error) : null}
      </FieldError>
      {isOpen ? (
        <div className="border-t border-border p-3">
          <RoleCards permissions={role.permissions} environments={environments} />
        </div>
      ) : null}
    </li>
  );
}
