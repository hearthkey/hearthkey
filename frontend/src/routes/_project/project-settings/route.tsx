import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { createFileRoute, Link, useBlocker, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { ArrowDownIcon, ArrowUpIcon, GripVerticalIcon, PlusIcon } from 'lucide-react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  FieldNotice,
  IconButton,
  Input,
  RadioGroup,
  RadioGroupItem,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableRow,
  TextArea,
} from '@/components/primitive';
import {
  ConfirmDialog,
  EnvironmentPicker,
  PageHeader,
  ProjectColorPicker,
} from '@/components/platform';
import {
  ApiError,
  createEnvironment,
  deleteEnvironment,
  deleteProject,
  describeError,
  leaveProject,
  meQueryOptions,
  permissionsQueryOptions,
  projectKey,
  projectQueryOptions,
  tookSecondStep,
  updateEnvironment,
  updateProject,
} from '@/lib/api';
import type {
  Environment,
  Project,
  ProjectColor,
  SecretOverwrite,
  UpdateEnvironmentRequest,
  UpdateProjectRequest,
} from '@/lib/api';
import { can } from '@/lib/can';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { requireProjectAccess } from '@/lib/project';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/_project/project-settings')({
  beforeLoad: ({ context }) =>
    requireProjectAccess(context.queryClient, context.project, 'project', 'edit'),
  // Garnish: how this session signed in only decides whether the two-step
  // switch is offered, and the server refuses what it must either way.
  loader: ({ context }) => context.queryClient.prefetchQuery(meQueryOptions),
  component: SettingsPage,
});

const crumbs: Crumb[] = [{ label: m.shell_nav_settings() }];

/** Everything the page's one Save sends. Environments and the danger zone act
 * at once, each behind its own dialog, so they are not part of it. */
interface Draft {
  name: string;
  slug: string;
  description: string;
  color: ProjectColor;
  defaultEnvironments: string[];
  secretOverwrite: SecretOverwrite;
  enforceMfa?: boolean;
}

const draftOf = (project: Project): Draft => ({
  name: project.name,
  slug: project.slug,
  description: project.description,
  color: project.color,
  defaultEnvironments: project.defaultEnvironments,
  secretOverwrite: project.secretOverwrite,
  enforceMfa: project.enforceMfa,
});

const sameSet = (a: string[], b: string[]) =>
  a.length === b.length && a.every((slug) => b.includes(slug));

/** The fields the draft changes, which is the whole PATCH body; empty when there is nothing to save. */
function changesOf(project: Project, draft: Draft): UpdateProjectRequest {
  const input: UpdateProjectRequest = {};
  if (draft.name.trim() !== project.name) input.name = draft.name.trim();
  if (draft.slug.trim() !== project.slug) input.slug = draft.slug.trim();
  if (draft.description !== project.description) input.description = draft.description;
  if (draft.color !== project.color) input.color = draft.color;
  if (!sameSet(draft.defaultEnvironments, project.defaultEnvironments)) {
    input.defaultEnvironments = draft.defaultEnvironments;
  }
  if (draft.secretOverwrite !== project.secretOverwrite) {
    input.secretOverwrite = draft.secretOverwrite;
  }
  if (draft.enforceMfa !== undefined && draft.enforceMfa !== project.enforceMfa) {
    input.enforceMfa = draft.enforceMfa;
  }
  return input;
}

function SettingsPage() {
  const { project: ref } = Route.useRouteContext();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref));
  const { data: permissionsData } = useSuspenseQuery(permissionsQueryOptions(ref));
  const me = useQuery(meQueryOptions).data;
  const permissions = permissionsData.permissions;

  const [draft, setDraft] = useState(() => draftOf(project));
  const [saved, setSaved] = useState(false);
  const changes = useMemo(() => changesOf(project, draft), [project, draft]);
  const isDirty = Object.keys(changes).length > 0;
  // Set while a save that renamed the project follows it to its new address,
  // which is not leaving the page.
  const following = useRef(false);

  useEffect(() => {
    following.current = false;
  }, [project.slug]);

  useEffect(() => {
    if (!saved) return;
    const timer = setTimeout(() => setSaved(false), 4_000);
    return () => clearTimeout(timer);
  }, [saved]);

  const save = useMutation({
    mutationFn: (input: UpdateProjectRequest) => updateProject(project.slug, input),
    onSuccess: async (updated) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: projectKey(project.slug) }),
        queryClient.invalidateQueries({ queryKey: ['projects'] }),
      ]);
      setDraft(draftOf(updated));
      setSaved(true);
      if (updated.slug !== project.slug) {
        following.current = true;
        void navigate({
          to: '/project-settings',
          search: { project: updated.slug },
          replace: true,
        });
      }
    },
  });

  const edit = (patch: Partial<Draft>) => {
    setSaved(false);
    setDraft((current) => ({ ...current, ...patch }));
  };

  const { reset } = save;
  const discard = useCallback(() => {
    reset();
    setDraft(draftOf(project));
  }, [reset, project]);

  const blocker = useBlocker({
    shouldBlockFn: () => isDirty && !following.current,
    enableBeforeUnload: () => isDirty && !following.current,
    withResolver: true,
  });

  const canSave = isDirty && draft.name.trim() !== '';
  const actions = useMemo(
    () => (
      <>
        <Button variant="ghost" isDisabled={!isDirty || save.isPending} onClick={discard}>
          {m.project_settings_discard()}
        </Button>
        <Button
          variant="primary"
          isDisabled={!canSave}
          isPending={save.isPending}
          onClick={() => save.mutate(changes)}
        >
          {m.project_settings_save()}
        </Button>
      </>
    ),
    [isDirty, canSave, save, changes, discard],
  );
  useHeader(crumbs, actions);

  return (
    <section className="max-w-3xl space-y-6">
      <PageHeader title={m.shell_nav_settings()} />
      <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
      <FieldNotice>{saved ? m.project_settings_saved() : null}</FieldNotice>
      <GeneralCard draft={draft} onChange={edit} />
      <EnvironmentsCard
        project={project}
        canCreate={can(permissions, 'environments', 'create')}
        canEdit={can(permissions, 'environments', 'edit')}
        canDelete={can(permissions, 'environments', 'delete')}
      />
      <SecretsCard project={project} draft={draft} onChange={edit} />
      {draft.enforceMfa !== undefined ? (
        <SecurityCard
          project={project}
          enforceMfa={draft.enforceMfa}
          onChange={(enforceMfa) => edit({ enforceMfa })}
          mayTurnOn={me ? tookSecondStep(me) : true}
        />
      ) : null}
      <DangerZoneCard project={project} canDelete={can(permissions, 'project', 'delete')} />
      <ConfirmDialog
        isOpen={blocker.status === 'blocked'}
        onOpenChange={(open) => !open && blocker.reset?.()}
        title={m.project_settings_unsaved_title()}
        description={m.project_settings_unsaved_description()}
        confirmLabel={m.project_settings_unsaved_leave()}
        onConfirm={() => blocker.proceed?.()}
      />
    </section>
  );
}

function Card({ title, children }: { title?: ReactNode; children: ReactNode }) {
  return (
    <div className="space-y-4 rounded-lg border border-border bg-container p-4">
      {title ? <h2 className="text-[15px] font-semibold">{title}</h2> : null}
      {children}
    </div>
  );
}

type DraftProps = { draft: Draft; onChange: (patch: Partial<Draft>) => void };

function GeneralCard({ draft, onChange }: DraftProps) {
  return (
    <Card title={m.project_settings_general_title()}>
      <FieldGroup>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field>
            <FieldLabel htmlFor="settings-name">{m.project_settings_field_name()}</FieldLabel>
            <Input
              id="settings-name"
              value={draft.name}
              onChange={(e) => onChange({ name: e.target.value })}
              required
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="settings-slug">{m.project_settings_field_slug()}</FieldLabel>
            <Input
              id="settings-slug"
              isMono
              dir="ltr"
              value={draft.slug}
              onChange={(e) => onChange({ slug: e.target.value })}
              spellCheck={false}
            />
          </Field>
        </div>
        <Field>
          <FieldLabel htmlFor="settings-description">
            {m.project_settings_field_description()}
          </FieldLabel>
          <TextArea
            id="settings-description"
            value={draft.description}
            onChange={(e) => onChange({ description: e.target.value })}
            rows={2}
          />
        </Field>
        <Field>
          <ProjectColorPicker
            label={
              <FieldLabel id="settings-color-label">{m.project_settings_field_color()}</FieldLabel>
            }
            aria-labelledby="settings-color-label"
            value={draft.color}
            onValueChange={(color) => onChange({ color })}
          />
        </Field>
      </FieldGroup>
    </Card>
  );
}

function EnvironmentsCard({
  project,
  canCreate,
  canEdit,
  canDelete,
}: {
  project: Project;
  canCreate: boolean;
  canEdit: boolean;
  canDelete: boolean;
}) {
  const queryClient = useQueryClient();
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Environment | null>(null);
  const [deleting, setDeleting] = useState<Environment | null>(null);
  const [dragIndex, setDragIndex] = useState<number | null>(null);

  const invalidate = () => queryClient.invalidateQueries({ queryKey: projectKey(project.slug) });

  const reorder = useMutation({
    mutationFn: ({ env, position }: { env: Environment; position: number }) =>
      updateEnvironment(project.slug, env.slug, { position }),
    onSuccess: invalidate,
  });

  function moveTo(index: number, targetIndex: number) {
    if (targetIndex < 0 || targetIndex >= project.environments.length || targetIndex === index) {
      return;
    }
    reorder.mutate({
      env: project.environments[index],
      position: project.environments[targetIndex].position,
    });
  }

  const remove = useMutation({
    mutationFn: (env: Environment) => deleteEnvironment(project.slug, env.slug, env.slug),
    onSuccess: async () => {
      setDeleting(null);
      await invalidate();
    },
  });

  return (
    <Card>
      <div className="flex items-center justify-between">
        <h2 className="text-[15px] font-semibold">{m.project_settings_environments_title()}</h2>
        {canCreate ? (
          <Button variant="outline" size="sm" onClick={() => setAdding(true)}>
            <PlusIcon />
            {m.project_settings_environments_add()}
          </Button>
        ) : null}
      </div>
      <Table containerClassName="border-0">
        <TableBody>
          {project.environments.length === 0 ? (
            <TableEmpty colSpan={4}>{m.project_settings_environments_empty()}</TableEmpty>
          ) : (
            project.environments.map((env, index) => (
              <TableRow
                key={env.id}
                draggable={canEdit}
                onDragStart={() => setDragIndex(index)}
                onDragOver={(e) => canEdit && e.preventDefault()}
                onDrop={() => {
                  if (dragIndex !== null) moveTo(dragIndex, index);
                  setDragIndex(null);
                }}
              >
                <TableCell className="w-6">
                  {canEdit ? <GripVerticalIcon className="size-4 cursor-grab text-accent" /> : null}
                </TableCell>
                <TableCell className="font-medium">{env.name}</TableCell>
                <TableCell dir="ltr" className="font-mono text-[13px] text-accent">
                  {env.slug}
                </TableCell>
                <TableCell variant="action">
                  <span className="inline-flex gap-1">
                    {canEdit ? (
                      <>
                        <IconButton
                          variant="ghost-muted"
                          size="sm"
                          aria-label={m.project_settings_environments_move_up()}
                          isDisabled={index === 0}
                          onClick={() => moveTo(index, index - 1)}
                        >
                          <ArrowUpIcon />
                        </IconButton>
                        <IconButton
                          variant="ghost-muted"
                          size="sm"
                          aria-label={m.project_settings_environments_move_down()}
                          isDisabled={index === project.environments.length - 1}
                          onClick={() => moveTo(index, index + 1)}
                        >
                          <ArrowDownIcon />
                        </IconButton>
                        <Button variant="ghost" size="sm" onClick={() => setEditing(env)}>
                          {m.project_settings_environments_edit()}
                        </Button>
                      </>
                    ) : null}
                    {canDelete ? (
                      <Button
                        variant="ghost"
                        size="sm"
                        className="text-danger hover:bg-danger/10"
                        onClick={() => setDeleting(env)}
                      >
                        {m.common_delete()}
                      </Button>
                    ) : null}
                  </span>
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>

      <AddEnvironmentDialog
        project={project}
        isOpen={adding}
        onOpenChange={setAdding}
        onCreated={invalidate}
      />
      <EditEnvironmentDialog
        project={project}
        environment={editing}
        onOpenChange={(open) => !open && setEditing(null)}
        onSaved={invalidate}
      />
      <ConfirmDialog
        isOpen={deleting !== null}
        onOpenChange={(open) => !open && setDeleting(null)}
        title={
          deleting ? (
            <Rich
              text={m.project_settings_environment_delete_title({ name: deleting.name })}
              tags={{ name: (s) => s }}
            />
          ) : (
            ''
          )
        }
        description={m.project_settings_environment_delete_description()}
        confirmLabel={m.common_delete()}
        confirmationValue={deleting?.slug}
        isPending={remove.isPending}
        error={remove.error}
        onConfirm={() => deleting && remove.mutate(deleting)}
      />
    </Card>
  );
}

function AddEnvironmentDialog({
  project,
  isOpen,
  onOpenChange,
  onCreated,
}: {
  project: Project;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: () => void;
}) {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');

  const create = useMutation({
    mutationFn: () => createEnvironment(project.slug, { name: name.trim(), slug: slug.trim() }),
    onSuccess: () => {
      setName('');
      setSlug('');
      onCreated();
      onOpenChange(false);
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (name.trim() && slug.trim()) create.mutate();
  }

  // Shared by the backdrop, Escape, and the Cancel button (a plain button,
  // not Base UI's own close trigger, so it needs its own path to this).
  function handleOpenChange(open: boolean) {
    if (!open && create.isPending) return;
    if (!open) {
      setName('');
      setSlug('');
      create.reset();
    }
    onOpenChange(open);
  }

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>{m.project_settings_environment_dialog_add_title()}</DialogTitle>
          </DialogHeader>
          <DialogBody className="space-y-4">
            <Field>
              <FieldLabel htmlFor="env-add-name">
                {m.project_settings_environment_field_name()}
              </FieldLabel>
              <Input
                id="env-add-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
                required
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="env-add-slug">
                {m.project_settings_environment_field_slug()}
              </FieldLabel>
              <Input
                id="env-add-slug"
                isMono
                dir="ltr"
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
                spellCheck={false}
                required
              />
            </Field>
            <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" variant="primary" isPending={create.isPending}>
              {m.project_settings_environments_add()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Wraps the form so it remounts, fields reset, whenever a different row is
 * opened: a `key` on the child does that for free, with no effect needed to
 * copy the new row's values into state after the fact.
 */
function EditEnvironmentDialog({
  project,
  environment,
  onOpenChange,
  onSaved,
}: {
  project: Project;
  environment: Environment | null;
  onOpenChange: (open: boolean) => void;
  onSaved: () => void;
}) {
  return (
    <Dialog open={environment !== null} onOpenChange={onOpenChange}>
      {environment ? (
        <EditEnvironmentForm
          key={environment.id}
          project={project}
          environment={environment}
          onOpenChange={onOpenChange}
          onSaved={onSaved}
        />
      ) : null}
    </Dialog>
  );
}

function EditEnvironmentForm({
  project,
  environment,
  onOpenChange,
  onSaved,
}: {
  project: Project;
  environment: Environment;
  onOpenChange: (open: boolean) => void;
  onSaved: () => void;
}) {
  const [name, setName] = useState(environment.name);
  const [slug, setSlug] = useState(environment.slug);
  const [rewritePrompt, setRewritePrompt] = useState<{ roles: number; privileges: number } | null>(
    null,
  );
  const [rewrite, setRewrite] = useState(true);

  const save = useMutation({
    mutationFn: (rewriteRules?: boolean) => {
      const input: UpdateEnvironmentRequest = {};
      if (name.trim() !== environment.name) input.name = name.trim();
      if (slug.trim() !== environment.slug) input.slug = slug.trim();
      if (rewriteRules !== undefined) input.rewriteRules = rewriteRules;
      return Object.keys(input).length
        ? updateEnvironment(project.slug, environment.slug, input)
        : Promise.resolve(null);
    },
    onSuccess: (updated) => {
      if (!updated) {
        onOpenChange(false);
        return;
      }
      setRewritePrompt(null);
      onSaved();
      onOpenChange(false);
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 'environment_slug_in_use') {
        setRewritePrompt({
          roles: Number(error.params.roles ?? 0),
          privileges: Number(error.params.privileges ?? 0),
        });
      }
    },
  });

  function submit(e: FormEvent) {
    e.preventDefault();
    if (name.trim() && slug.trim()) save.mutate(undefined);
  }

  return (
    <>
      <DialogContent>
        <form onSubmit={submit} className="flex flex-col gap-5">
          <DialogHeader>
            <DialogTitle>
              <Rich
                text={m.project_settings_environment_dialog_edit_title({
                  name: environment.name,
                })}
                tags={{ name: (s) => s }}
              />
            </DialogTitle>
          </DialogHeader>
          <DialogBody className="space-y-4">
            <Field>
              <FieldLabel htmlFor="env-edit-name">
                {m.project_settings_environment_field_name()}
              </FieldLabel>
              <Input
                id="env-edit-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
                required
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="env-edit-slug">
                {m.project_settings_environment_field_slug()}
              </FieldLabel>
              <Input
                id="env-edit-slug"
                isMono
                dir="ltr"
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
                spellCheck={false}
                required
              />
              <FieldDescription>
                {m.project_settings_environment_field_slug_hint()}
              </FieldDescription>
            </Field>
            <FieldError>
              {save.isError && !rewritePrompt ? describeError(save.error) : null}
            </FieldError>
          </DialogBody>
          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              {m.common_cancel()}
            </Button>
            <Button type="submit" variant="primary" isPending={save.isPending}>
              {m.common_save()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>

      <AlertDialog
        open={rewritePrompt !== null}
        onOpenChange={(open) => !open && setRewritePrompt(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{m.project_settings_environment_rewrite_title()}</AlertDialogTitle>
            <AlertDialogDescription>
              {rewritePrompt
                ? m.project_settings_environment_rewrite_description({
                    roles: rewritePrompt.roles,
                    privileges: rewritePrompt.privileges,
                  })
                : ''}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <label className="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              checked={rewrite}
              onChange={(e) => setRewrite(e.target.checked)}
              className="size-4 rounded border-border accent-primary"
            />
            {m.project_settings_environment_rewrite_checkbox()}
          </label>
          <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
          <AlertDialogFooter>
            <AlertDialogCancel isDisabled={save.isPending}>{m.common_cancel()}</AlertDialogCancel>
            <AlertDialogAction
              variant="primary"
              isPending={save.isPending}
              onClick={(e) => {
                e.preventDefault();
                save.mutate(rewrite);
              }}
            >
              {m.project_settings_environment_rewrite_confirm()}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}

/**
 * Two settings about adding a secret, each saved as soon as it changes: the
 * environments Add secret starts in, and what an add does to a key that is
 * already there, which the server enforces.
 */
function SecretsCard({ project, draft, onChange }: DraftProps & { project: Project }) {
  const options: { value: SecretOverwrite; title: string; description: string }[] = [
    {
      value: 'error',
      title: m.project_settings_overwrite_error_title(),
      description: m.project_settings_overwrite_error_description(),
    },
    {
      value: 'warn',
      title: m.project_settings_overwrite_warn_title(),
      description: m.project_settings_overwrite_warn_description(),
    },
    {
      value: 'overwrite',
      title: m.project_settings_overwrite_overwrite_title(),
      description: m.project_settings_overwrite_overwrite_description(),
    },
  ];

  return (
    <Card title={m.project_settings_secrets_title()}>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="default-environments">
            {m.project_settings_default_envs_label()}
          </FieldLabel>
          <EnvironmentPicker
            id="default-environments"
            environments={project.environments}
            value={draft.defaultEnvironments}
            onChange={(defaultEnvironments) => onChange({ defaultEnvironments })}
          />
          <FieldDescription>{m.project_settings_default_envs_description()}</FieldDescription>
        </Field>
        <Field>
          <RadioGroup<SecretOverwrite>
            aria-labelledby="secret-overwrite-label"
            value={draft.secretOverwrite}
            onValueChange={(secretOverwrite) => onChange({ secretOverwrite })}
            className="gap-1.5"
          >
            <FieldLabel id="secret-overwrite-label">
              {m.project_settings_overwrite_label()}
            </FieldLabel>
            <div className="flex flex-col gap-3">
              {options.map((option) => (
                <label key={option.value} className="flex items-start gap-3 text-sm">
                  <RadioGroupItem value={option.value} />
                  <span>
                    <span className="font-medium text-foreground">{option.title}</span>
                    <span className="block text-accent">{option.description}</span>
                  </span>
                </label>
              ))}
            </div>
          </RadioGroup>
        </Field>
      </FieldGroup>
    </Card>
  );
}

function SecurityCard({
  project,
  enforceMfa,
  onChange,
  mayTurnOn,
}: {
  project: Project;
  enforceMfa: boolean;
  onChange: (enforceMfa: boolean) => void;
  mayTurnOn: boolean;
}) {
  // Turning this on from a session that took no second step would lock that
  // session out of the project, so the server refuses it; the switch says so
  // before anyone tries. (Turning it off needs no such session: one without
  // a second step could not have opened the page.)
  const locked = !mayTurnOn && !project.enforceMfa;

  return (
    <Card title={m.project_settings_security_title()}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <p className="font-medium">{m.project_settings_enforce_mfa_label()}</p>
          <p className="text-sm text-accent">{m.project_settings_enforce_mfa_description()}</p>
          {locked ? (
            <p id="enforce-mfa-locked" className="mt-2 text-sm text-accent">
              <Rich
                text={m.project_settings_enforce_mfa_locked()}
                tags={{
                  link: (s) => (
                    <Link className="text-primary underline" to="/account" hash="security">
                      {s}
                    </Link>
                  ),
                }}
              />
            </p>
          ) : null}
        </div>
        <Switch
          checked={enforceMfa}
          disabled={locked}
          onCheckedChange={onChange}
          aria-label={m.project_settings_enforce_mfa_label()}
          aria-describedby={locked ? 'enforce-mfa-locked' : undefined}
        />
      </div>
    </Card>
  );
}

function DangerZoneCard({ project, canDelete }: { project: Project; canDelete: boolean }) {
  return (
    <div className="space-y-4 rounded-lg border border-danger/30 bg-danger/5 p-4">
      <h2 className="text-[15px] font-semibold text-danger">{m.project_settings_danger_title()}</h2>
      <LeaveRow project={project} />
      {canDelete ? (
        <>
          <div className="border-t border-danger/20" />
          <DeleteRow project={project} />
        </>
      ) : null}
    </div>
  );
}

function LeaveRow({ project }: { project: Project }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [confirmOpen, setConfirmOpen] = useState(false);
  // A person whose access is only through a group leaves it there instead
  // instead; the last admin cannot leave at all, which the server also refuses.
  const group = project.viaGroups[0];

  const leave = useMutation({
    mutationFn: () => leaveProject(project.slug),
    onSuccess: async () => {
      setConfirmOpen(false);
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
      void navigate({ to: '/projects' });
    },
  });

  return (
    <div className="flex items-start justify-between gap-4">
      <div>
        <p className="font-medium">{m.project_settings_leave_title()}</p>
        <p className="text-sm text-accent">
          {group ? (
            <Rich
              text={m.project_settings_leave_group_note({ group })}
              tags={{ group: (s) => <bdi dir="ltr">{s}</bdi> }}
            />
          ) : (
            m.project_settings_leave_description()
          )}
        </p>
      </div>
      <Button isDisabled={group !== undefined} onClick={() => setConfirmOpen(true)}>
        {m.project_settings_leave_button()}
      </Button>
      <ConfirmDialog
        isOpen={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={
          <Rich
            text={m.project_settings_leave_confirm_title({ name: project.name })}
            tags={{ name: (s) => s }}
          />
        }
        description={m.project_settings_leave_confirm_description()}
        confirmLabel={m.project_settings_leave_button()}
        variant="primary"
        isPending={leave.isPending}
        error={leave.error}
        onConfirm={() => leave.mutate()}
      />
    </div>
  );
}

function DeleteRow({ project }: { project: Project }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [confirmOpen, setConfirmOpen] = useState(false);

  const remove = useMutation({
    mutationFn: () => deleteProject(project.slug, project.slug),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['projects'] });
      void navigate({ to: '/projects', replace: true });
    },
  });

  return (
    <div className="flex items-start justify-between gap-4">
      <div>
        <p className="font-medium">{m.project_settings_delete_title()}</p>
        <p className="text-sm text-accent">{m.project_settings_delete_description()}</p>
      </div>
      <Button variant="danger" onClick={() => setConfirmOpen(true)}>
        {m.project_settings_delete_button()}
      </Button>
      <ConfirmDialog
        isOpen={confirmOpen}
        onOpenChange={setConfirmOpen}
        title={
          <Rich
            text={m.project_settings_delete_confirm_title({ name: project.name })}
            tags={{ name: (s) => s }}
          />
        }
        description={m.project_settings_delete_confirm_description()}
        confirmLabel={m.common_delete()}
        confirmationValue={project.slug}
        isPending={remove.isPending}
        error={remove.error}
        onConfirm={() => remove.mutate()}
      />
    </div>
  );
}
