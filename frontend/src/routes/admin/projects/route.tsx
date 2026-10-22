import { useState } from 'react';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Checkbox,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  Input,
  RadioGroup,
  RadioGroupItem,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog, PageHeader } from '@/components/platform';
import {
  allProjectsQueryOptions,
  createInstancePrivilege,
  deleteInstancePrivilege,
  describeError,
  directoryUsersQueryOptions,
  groupsQueryOptions,
  instanceGrantDocument,
  instanceGrantSubjects,
  instanceGrantsOf,
  instancePrivilegesQueryOptions,
  joinProject,
  projectQueryOptions,
  restoreProject,
  statusQueryOptions,
} from '@/lib/api';
import type {
  AdminProject,
  InstanceGrantSubject,
  InstancePrivilege,
  InstancePrivilegeKind,
} from '@/lib/api';
import { cn } from '@/lib/cn';
import { shortDate } from '@/lib/format';
import { requireInstanceAdmin } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/admin/projects')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(allProjectsQueryOptions),
      context.queryClient.ensureQueryData(instancePrivilegesQueryOptions),
    ]),
  component: AdminProjectsPage,
});

const crumbs: Crumb[] = [{ label: m.shell_nav_all_projects() }];

function AdminProjectsPage() {
  useHeader(crumbs);
  return (
    <section className="space-y-6">
      <PageHeader title={m.admin_projects_title()} description={m.admin_projects_intro()} />
      <AllProjectsCard />
      <WhoCanCreateCard />
    </section>
  );
}

function AllProjectsCard() {
  const { data: projects } = useSuspenseQuery(allProjectsQueryOptions);
  const deletedCount = projects.filter((p) => p.deletedAt).length;
  // Wherever organizations are on or one owns a project: an instance without
  // them would otherwise show a column of dashes.
  const organizationsOn = useQuery(statusQueryOptions).data?.features.organizations ?? false;
  const showOrganization = organizationsOn || projects.some((p) => p.organization);

  return (
    <div className="rounded-lg border border-border bg-container">
      {/* The page's own <h1> already says "All projects"; this row is just the count. */}
      <div className="flex items-center justify-end px-4 py-3">
        <span className="flex items-center text-sm text-accent">
          <span>{m.admin_projects_summary_total({ count: projects.length })}</span>
          {deletedCount > 0 ? (
            <span className="ms-2 border-s border-border ps-2">
              {m.admin_projects_summary_deleted({ count: deletedCount })}
            </span>
          ) : null}
        </span>
      </div>
      <Table containerClassName="rounded-none border-x-0 border-b-0">
        <TableHeader>
          <TableRow>
            <TableHead>{m.admin_projects_column_project()}</TableHead>
            {showOrganization ? (
              <TableHead>{m.admin_projects_column_organization()}</TableHead>
            ) : null}
            <TableHead>{m.admin_projects_column_admins()}</TableHead>
            <TableHead>{m.admin_projects_column_you()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {projects.length === 0 ? (
            <TableEmpty colSpan={showOrganization ? 5 : 4}>{m.admin_projects_empty()}</TableEmpty>
          ) : (
            projects.map((project) => (
              <ProjectRow key={project.id} project={project} showOrganization={showOrganization} />
            ))
          )}
        </TableBody>
      </Table>
    </div>
  );
}

function ProjectRow({
  project,
  showOrganization,
}: {
  project: AdminProject;
  showOrganization: boolean;
}) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [showJoin, setShowJoin] = useState(false);
  const [showRestore, setShowRestore] = useState(false);

  const invalidateLists = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: allProjectsQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: ['projects'] }),
    ]);

  const join = useMutation({
    mutationFn: () => joinProject(project.id),
    onSuccess: async () => {
      await invalidateLists();
      const fresh = await queryClient.fetchQuery(projectQueryOptions(project.id));
      setShowJoin(false);
      await navigate(projectHome(fresh));
    },
  });

  const restore = useMutation({
    mutationFn: (slug: string) => restoreProject(project.id, slug || undefined),
    onSuccess: async () => {
      await invalidateLists();
      setShowRestore(false);
    },
  });

  return (
    <TableRow>
      <TableCell className="font-medium">
        <bdi className="truncate">{project.name}</bdi>
      </TableCell>
      {showOrganization ? (
        <TableCell className="text-label">
          {project.organization ? (
            <bdi>{project.organization.name}</bdi>
          ) : (
            <span className="text-muted">{m.common_dash()}</span>
          )}
        </TableCell>
      ) : null}
      <TableCell className="text-label">
        {project.admins.length > 0 ? (
          <bdi>{project.admins.map((a) => a.name).join(', ')}</bdi>
        ) : (
          <span className="text-muted">{m.admin_projects_no_admins()}</span>
        )}
      </TableCell>
      <TableCell>
        {project.deletedAt ? (
          <Badge>{m.admin_projects_deleted_badge({ date: shortDate(project.deletedAt) })}</Badge>
        ) : project.isMember ? (
          <Badge>{roleName(project.roles[0] ?? 'admin')}</Badge>
        ) : (
          <span className="text-muted">{m.admin_projects_not_member()}</span>
        )}
      </TableCell>
      <TableCell variant="action">
        {project.deletedAt ? (
          <Button variant="ghost" size="sm" onClick={() => setShowRestore(true)}>
            {m.admin_projects_restore_button()}
          </Button>
        ) : !project.isMember ? (
          <Button variant="ghost" size="sm" onClick={() => setShowJoin(true)}>
            {m.admin_projects_join_button()}
          </Button>
        ) : null}
      </TableCell>

      <ConfirmDialog
        isOpen={showJoin}
        onOpenChange={setShowJoin}
        onConfirm={() => join.mutate()}
        title={
          <Rich
            text={m.admin_projects_join_confirm_title({ name: project.name })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.admin_projects_join_confirm_description()}
        confirmLabel={m.admin_projects_join_confirm_confirm()}
        variant="primary"
        isPending={join.isPending}
        error={join.error ? describeError(join.error) : null}
      />
      <RestoreDialog
        project={project}
        isOpen={showRestore}
        onOpenChange={setShowRestore}
        onSubmit={(slug) => restore.mutate(slug)}
        isPending={restore.isPending}
        error={restore.error}
      />
    </TableRow>
  );
}

function RestoreDialog({
  project,
  isOpen,
  onOpenChange,
  onSubmit,
  isPending,
  error,
}: {
  project: AdminProject;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onSubmit: (slug: string) => void;
  isPending: boolean;
  error: unknown;
}) {
  const [slug, setSlug] = useState('');
  return (
    <Dialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open) setSlug('');
        onOpenChange(open);
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.admin_projects_restore_dialog_title({ name: project.name })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          </DialogTitle>
          <DialogDescription>{m.admin_projects_restore_dialog_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody className="space-y-3">
          <Field>
            <FieldLabel htmlFor="restore-slug" hint={m.admin_projects_restore_slug_optional()}>
              {m.admin_projects_restore_slug_label()}
            </FieldLabel>
            <Input
              id="restore-slug"
              dir="ltr"
              value={slug}
              onChange={(e) => setSlug(e.target.value)}
              placeholder={project.slug}
              autoComplete="off"
              spellCheck={false}
            />
            <FieldDescription>{m.admin_projects_restore_slug_hint()}</FieldDescription>
          </Field>
          <FieldError>{error ? describeError(error) : null}</FieldError>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)} isDisabled={isPending}>
            {m.common_cancel()}
          </Button>
          <Button variant="primary" isPending={isPending} onClick={() => onSubmit(slug.trim())}>
            {m.admin_projects_restore_confirm()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** What an instance privilege lets its holder create, in words. */
function grantLabel(subject: InstanceGrantSubject): string {
  switch (subject) {
    case 'project':
      return m.admin_projects_grant_project();
    case 'identity':
      return m.admin_projects_grant_identity();
    case 'organization':
      return m.admin_projects_grant_organization();
  }
}

function privilegeName(privilege: InstancePrivilege): string {
  return privilege.user?.name ?? privilege.group?.name ?? '';
}

function WhoCanCreateCard() {
  const queryClient = useQueryClient();
  const { data: privileges } = useSuspenseQuery(instancePrivilegesQueryOptions);
  const [showAdd, setShowAdd] = useState(false);
  const [pendingRemove, setPendingRemove] = useState<InstancePrivilege | null>(null);

  const remove = useMutation({
    mutationFn: (id: string) => deleteInstancePrivilege(id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: instancePrivilegesQueryOptions.queryKey });
      setPendingRemove(null);
    },
  });

  return (
    <div className="rounded-lg border border-border bg-container">
      <div className="flex items-center justify-between px-4 py-3">
        <h2 className="text-sm font-semibold">{m.admin_projects_privilege_heading()}</h2>
        <Button size="sm" onClick={() => setShowAdd(true)}>
          <PlusIcon />
          {m.admin_projects_privilege_add_button()}
        </Button>
      </div>
      <Table containerClassName="rounded-none border-x-0 border-b-0">
        <TableBody>
          <TableRow>
            <TableCell className="font-medium">{m.admin_projects_privilege_admins_row()}</TableCell>
            <TableCell className="text-label">{m.admin_projects_privilege_always()}</TableCell>
            <TableCell variant="action" />
          </TableRow>
          {privileges.map((privilege) => (
            <PrivilegeRow
              key={privilege.id}
              privilege={privilege}
              onRemove={() => setPendingRemove(privilege)}
            />
          ))}
        </TableBody>
      </Table>
      {privileges.length === 0 ? (
        <p className="px-4 py-3 text-sm text-accent">{m.admin_projects_privilege_empty()}</p>
      ) : null}

      <AddPrivilegeDialog isOpen={showAdd} onOpenChange={setShowAdd} />

      <ConfirmDialog
        isOpen={pendingRemove !== null}
        onOpenChange={(open) => !open && setPendingRemove(null)}
        onConfirm={() => {
          if (pendingRemove) remove.mutate(pendingRemove.id);
        }}
        title={
          pendingRemove ? (
            <Rich
              text={m.admin_projects_privilege_remove_confirm_title({
                name: privilegeName(pendingRemove),
              })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          ) : null
        }
        description={m.admin_projects_privilege_remove_confirm_description()}
        confirmLabel={m.common_remove()}
        isPending={remove.isPending}
        error={remove.error ? describeError(remove.error) : null}
      />
    </div>
  );
}

function PrivilegeRow({
  privilege,
  onRemove,
}: {
  privilege: InstancePrivilege;
  onRemove: () => void;
}) {
  const isGroup = privilege.subject.type === 'group';
  return (
    <TableRow>
      <TableCell className="font-medium">
        <span
          className={cn(
            'inline-flex items-center gap-2',
            privilege.expired && 'text-muted line-through',
          )}
        >
          {isGroup ? (
            <Badge variant="shaded">{m.admin_projects_privilege_group_badge()}</Badge>
          ) : null}
          <bdi>{privilegeName(privilege)}</bdi>
        </span>
      </TableCell>
      <TableCell className="text-label">
        <span className="flex flex-wrap items-center gap-2">
          <span className="flex flex-wrap gap-1">
            {instanceGrantsOf(privilege.permissions).map((subject) => (
              <Badge key={subject} variant="outline">
                {grantLabel(subject)}
              </Badge>
            ))}
          </span>
          {isGroup && privilege.group ? (
            <span>
              {m.admin_projects_privilege_member_count({ count: privilege.group.memberCount })}
            </span>
          ) : null}
          {privilege.isTemporary && privilege.temporaryAccessEndTime ? (
            <Badge variant={privilege.expired ? 'shaded' : 'warning'}>
              {privilege.expired
                ? m.admin_projects_privilege_expired()
                : m.admin_projects_privilege_until({
                    date: shortDate(privilege.temporaryAccessEndTime),
                  })}
            </Badge>
          ) : null}
        </span>
      </TableCell>
      <TableCell variant="action">
        <Button variant="ghost" size="sm" onClick={onRemove}>
          {m.common_remove()}
        </Button>
      </TableCell>
    </TableRow>
  );
}

type DurationChoice = 'forever' | '1d' | '7d' | '30d';

function durationLabel(choice: DurationChoice): string {
  switch (choice) {
    case 'forever':
      return m.admin_projects_add_duration_forever();
    case '1d':
      return m.admin_projects_add_duration_1d();
    case '7d':
      return m.admin_projects_add_duration_7d();
    case '30d':
      return m.admin_projects_add_duration_30d();
  }
}

function AddPrivilegeDialog({
  isOpen,
  onOpenChange,
}: {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const queryClient = useQueryClient();
  const [mode, setMode] = useState<InstancePrivilegeKind>('user');
  const [query, setQuery] = useState('');
  const [groupFilter, setGroupFilter] = useState('');
  const [selected, setSelected] = useState<{
    type: InstancePrivilegeKind;
    id: string;
    name: string;
  } | null>(null);
  const [duration, setDuration] = useState<DurationChoice>('forever');
  const [grants, setGrants] = useState<InstanceGrantSubject[]>(['project']);

  const search = useQuery({ ...directoryUsersQueryOptions(query), enabled: isOpen });
  const groups = useQuery({ ...groupsQueryOptions, enabled: isOpen });
  const filteredGroups = (groups.data ?? []).filter((g) =>
    g.name.toLowerCase().includes(groupFilter.trim().toLowerCase()),
  );

  const create = useMutation({
    mutationFn: () => {
      if (!selected) throw new Error('nothing selected');
      return createInstancePrivilege({
        subject: { type: selected.type, id: selected.id },
        permissions: instanceGrantDocument(grants),
        temporaryRange: duration === 'forever' ? undefined : duration,
      });
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: instancePrivilegesQueryOptions.queryKey });
      reset();
      onOpenChange(false);
    },
  });

  function reset() {
    setMode('user');
    setQuery('');
    setGroupFilter('');
    setSelected(null);
    setDuration('forever');
    setGrants(['project']);
  }

  function close(open: boolean) {
    if (!open) reset();
    onOpenChange(open);
  }

  return (
    <Dialog open={isOpen} onOpenChange={close}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.admin_projects_add_title()}</DialogTitle>
        </DialogHeader>
        <DialogBody className="space-y-5">
          <div className="flex gap-1 rounded-md border border-border p-0.5">
            <Button
              type="button"
              size="sm"
              variant={mode === 'user' ? 'primary' : 'ghost'}
              className="flex-1"
              onClick={() => {
                setMode('user');
                setSelected(null);
              }}
            >
              {m.admin_projects_add_type_person()}
            </Button>
            <Button
              type="button"
              size="sm"
              variant={mode === 'group' ? 'primary' : 'ghost'}
              className="flex-1"
              onClick={() => {
                setMode('group');
                setSelected(null);
              }}
            >
              {m.admin_projects_add_type_group()}
            </Button>
          </div>

          {selected ? (
            <div className="flex items-center justify-between rounded-md border border-border px-3 py-2 text-sm">
              <bdi className="truncate font-medium">{selected.name}</bdi>
              <Button variant="ghost" size="sm" onClick={() => setSelected(null)}>
                {m.admin_projects_add_change()}
              </Button>
            </div>
          ) : mode === 'user' ? (
            <Field>
              <FieldLabel htmlFor="privilege-search">
                {m.admin_projects_add_search_label()}
              </FieldLabel>
              <Input
                id="privilege-search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                autoFocus
                autoComplete="off"
              />
              <div className="max-h-40 space-y-0.5 overflow-y-auto">
                {query.trim() === '' ? (
                  <p className="px-1 py-1 text-xs text-accent">
                    {m.admin_projects_add_search_hint()}
                  </p>
                ) : search.data && search.data.length === 0 ? (
                  <p className="px-1 py-1 text-xs text-accent">
                    {m.admin_projects_add_search_empty()}
                  </p>
                ) : (
                  (search.data ?? []).map((person) => (
                    <button
                      key={person.id}
                      type="button"
                      className="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-start text-sm hover:bg-foreground/5"
                      onClick={() =>
                        setSelected({ type: 'user', id: person.id, name: person.name })
                      }
                    >
                      <bdi className="truncate">{person.name}</bdi>
                      <span dir="ltr" className="ms-2 shrink-0 text-xs text-accent">
                        {person.email}
                      </span>
                    </button>
                  ))
                )}
              </div>
            </Field>
          ) : (
            <Field>
              <FieldLabel htmlFor="privilege-group-filter">
                {m.admin_projects_add_group_label()}
              </FieldLabel>
              <Input
                id="privilege-group-filter"
                value={groupFilter}
                onChange={(e) => setGroupFilter(e.target.value)}
                autoFocus
                autoComplete="off"
              />
              <div className="max-h-40 space-y-0.5 overflow-y-auto">
                {filteredGroups.length === 0 ? (
                  <p className="px-1 py-1 text-xs text-accent">
                    {m.admin_projects_add_group_empty()}
                  </p>
                ) : (
                  filteredGroups.map((group) => (
                    <button
                      key={group.id}
                      type="button"
                      className="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-start text-sm hover:bg-foreground/5"
                      onClick={() => setSelected({ type: 'group', id: group.id, name: group.name })}
                    >
                      <bdi className="truncate">{group.name}</bdi>
                      <span className="ms-2 shrink-0 text-xs text-accent">
                        {m.admin_projects_privilege_member_count({ count: group.memberCount })}
                      </span>
                    </button>
                  ))
                )}
              </div>
            </Field>
          )}

          <Field>
            <FieldLabel id="privilege-grants-label">
              {m.admin_projects_add_grants_label()}
            </FieldLabel>
            <div
              role="group"
              aria-labelledby="privilege-grants-label"
              className="flex flex-wrap gap-x-4 gap-y-2"
            >
              {instanceGrantSubjects.map((subject) => (
                <Checkbox
                  key={subject}
                  checked={grants.includes(subject)}
                  onCheckedChange={(checked) =>
                    setGrants((current) =>
                      instanceGrantSubjects.filter((s) =>
                        s === subject ? checked : current.includes(s),
                      ),
                    )
                  }
                >
                  {grantLabel(subject)}
                </Checkbox>
              ))}
            </div>
          </Field>

          <Field>
            <RadioGroup<DurationChoice>
              aria-labelledby="privilege-duration-label"
              value={duration}
              onValueChange={setDuration}
              className="gap-1.5"
            >
              <FieldLabel id="privilege-duration-label">
                {m.admin_projects_add_duration_label()}
              </FieldLabel>
              <div className="flex flex-wrap gap-x-4 gap-y-2">
                {(['forever', '1d', '7d', '30d'] as const).map((choice) => (
                  <label key={choice} className="flex items-center gap-2 text-sm">
                    <RadioGroupItem value={choice} />
                    {durationLabel(choice)}
                  </label>
                ))}
              </div>
            </RadioGroup>
          </Field>

          <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={() => close(false)} isDisabled={create.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            variant="primary"
            isDisabled={!selected || grants.length === 0}
            isPending={create.isPending}
            onClick={() => create.mutate()}
          >
            {m.admin_projects_add_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
