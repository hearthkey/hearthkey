import { useMemo, useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useSuspenseQuery } from '@tanstack/react-query';
import { ArrowDownIcon, ArrowUpIcon, PlusIcon, XIcon } from 'lucide-react';
import {
  Badge,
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
  IconButton,
  Input,
  inputVariants,
  TextArea,
} from '@/components/primitive';
import { PageHeader } from '@/components/platform';
import {
  ApiError,
  createProject,
  describeError,
  projectsQueryOptions,
  slugPattern,
  slugify,
} from '@/lib/api';
import type { NewEnvironmentInput, Project } from '@/lib/api';
import { cn } from '@/lib/cn';
import { isToday, shortDate } from '@/lib/format';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';

/** The three environments a project starts with when nothing else is asked
 * for: the same set the server defaults to, shown here only as a preview.
 * Never sent when the segment stays on "Default" (the request omits
 * `environments` and the server's own default applies). */
const defaultEnvironments = (): NewEnvironmentInput[] => [
  { name: 'Development', slug: 'dev' },
  { name: 'Staging', slug: 'staging' },
  { name: 'Production', slug: 'prod' },
];

export const Route = createFileRoute('/projects/')({
  validateSearch: (search: Record<string, unknown>): { new?: true } => ({
    new: search.new === true || search.new === 'true' ? true : undefined,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(projectsQueryOptions),
  component: ProjectsPage,
});

function ProjectsPage() {
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const search = Route.useSearch();
  const navigate = useNavigate();
  const canCreate = useSession()?.user.canCreateProjects ?? false;
  const [query, setQuery] = useState('');
  const [dialogOpen, setDialogOpen] = useState(search.new === true);

  const crumbs: Crumb[] = useMemo(() => [{ label: m.shell_nav_projects() }], []);
  useHeader(crumbs);

  const matches = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return projects;
    return projects.filter(
      (p) => p.name.toLowerCase().includes(needle) || p.slug.toLowerCase().includes(needle),
    );
  }, [query, projects]);

  function closeDialog() {
    setDialogOpen(false);
    // Drop ?new=true so a reload or a share link does not reopen it.
    if (search.new) void navigate({ to: '/projects', search: {}, replace: true });
  }

  return (
    <section className="space-y-4">
      <PageHeader title={m.projects_title()} description={m.projects_intro()} />
      {projects.length > 0 ? (
        <div className="flex flex-wrap items-center gap-3">
          <Input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={m.projects_search_placeholder()}
            aria-label={m.projects_search_placeholder()}
            className="max-w-xs"
          />
          {canCreate ? (
            <Button variant="primary" className="ms-auto" onClick={() => setDialogOpen(true)}>
              <PlusIcon />
              {m.shell_project_new()}
            </Button>
          ) : null}
        </div>
      ) : null}

      {projects.length === 0 ? (
        <EmptyState canCreate={canCreate} onNew={() => setDialogOpen(true)} />
      ) : matches.length === 0 ? (
        <p className="py-8 text-center text-[15px] text-accent">{m.projects_no_matches()}</p>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {matches.map((project) => (
            <ProjectCard key={project.id} project={project} />
          ))}
        </div>
      )}

      <NewProjectDialog
        isOpen={dialogOpen}
        onOpenChange={(open) => (open ? setDialogOpen(true) : closeDialog())}
        projects={projects}
        onCreated={(project) => {
          closeDialog();
          void navigate(projectHome(project));
        }}
      />
    </section>
  );
}

function EmptyState({ canCreate, onNew }: { canCreate: boolean; onNew: () => void }) {
  return (
    <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed border-border py-16 text-center">
      <p className="text-[15px] font-medium">{m.projects_empty_title()}</p>
      <p className="max-w-sm text-sm text-accent">
        {canCreate ? m.projects_empty_can_create() : m.projects_empty_cannot_create()}
      </p>
      {canCreate ? (
        <Button variant="primary" onClick={onNew}>
          <PlusIcon />
          {m.shell_project_new()}
        </Button>
      ) : null}
    </div>
  );
}

function ProjectCard({ project }: { project: Project }) {
  const home = projectHome(project);
  return (
    <Link
      to={home.to}
      params={home.params}
      className="flex flex-col gap-3 rounded-lg border border-border bg-container p-4 transition-colors hover:border-foreground/20 hover:bg-container-hover"
    >
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <bdi className="block truncate font-semibold">{project.name}</bdi>
          <div dir="ltr" className="truncate font-mono text-[13px] text-accent">
            {project.slug}
          </div>
        </div>
        <div className="flex shrink-0 flex-wrap justify-end gap-1">
          {project.roles.map((role) => (
            <Badge key={role} variant="default">
              {roleName(role)}
            </Badge>
          ))}
        </div>
      </div>
      {project.description ? (
        <p className="line-clamp-2 text-sm text-accent">{project.description}</p>
      ) : null}
      <div className="flex flex-wrap items-center gap-1 text-xs text-accent">
        {project.environments.map((env) => (
          <Badge key={env.id} variant="shaded" dir="ltr">
            {env.slug}
          </Badge>
        ))}
        <span className="ms-auto whitespace-nowrap">
          {isToday(project.createdAt)
            ? m.projects_created_today()
            : m.projects_created({ date: shortDate(project.createdAt) })}
        </span>
      </div>
      {project.viaGroups.length > 0 ? (
        <div className="text-xs text-accent">
          {m.projects_via_group()}{' '}
          {project.viaGroups.map((group) => (
            <Badge key={group} variant="code" dir="ltr" className="ms-1">
              {group}
            </Badge>
          ))}
        </div>
      ) : null}
    </Link>
  );
}

type EnvMode = 'default' | 'custom' | 'copy';

function Segmented<T extends string>({
  value,
  onChange,
  options,
}: {
  value: T;
  onChange: (value: T) => void;
  options: { value: T; label: string }[];
}) {
  return (
    <div
      role="radiogroup"
      aria-label={m.projects_field_environments()}
      className="inline-flex w-fit rounded-md border border-border p-0.5"
    >
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          role="radio"
          aria-checked={value === option.value}
          onClick={() => onChange(option.value)}
          className={cn(
            'rounded px-2.5 py-1 text-sm transition-colors outline-0 focus-visible:ring-2 focus-visible:ring-ring/50',
            value === option.value
              ? 'bg-foreground/10 font-medium text-foreground'
              : 'text-accent hover:text-foreground',
          )}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

/**
 * `permission_denied` from the create call has one cause here, unlike
 * everywhere else the code is used: the caller is not an instance admin and
 * holds no live instance privilege letting them create a project (D03, P2
 * §1). Worded from that, rather than the generic sentence.
 */
function describeCreateError(error: unknown): string {
  if (error instanceof ApiError && error.code === 'permission_denied') {
    return m.projects_create_permission_denied();
  }
  return describeError(error);
}

function NewProjectDialog({
  isOpen,
  onOpenChange,
  projects,
  onCreated,
}: {
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  projects: Project[];
  onCreated: (project: Project) => void;
}) {
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugEdited, setSlugEdited] = useState(false);
  const [description, setDescription] = useState('');
  const [mode, setMode] = useState<EnvMode>('default');
  const [envs, setEnvs] = useState<NewEnvironmentInput[]>(defaultEnvironments());
  const [copyFrom, setCopyFrom] = useState('');

  const create = useMutation({
    mutationFn: () =>
      createProject({
        name: name.trim(),
        slug: slug.trim() || undefined,
        description: description.trim() || undefined,
        ...(mode === 'copy'
          ? { environmentsFrom: copyFrom }
          : mode === 'custom'
            ? { environments: envs }
            : {}),
      }),
    onSuccess: (project) => {
      reset();
      onCreated(project);
    },
  });

  function reset() {
    setName('');
    setSlug('');
    setSlugEdited(false);
    setDescription('');
    setMode('default');
    setEnvs(defaultEnvironments());
    setCopyFrom('');
    create.reset();
  }

  function selectMode(next: EnvMode) {
    if (next === 'default') setEnvs(defaultEnvironments());
    setMode(next);
  }

  function updateName(value: string) {
    setName(value);
    if (!slugEdited) setSlug(slugify(value));
  }

  function removeEnv(index: number) {
    setEnvs((prev) => prev.filter((_, i) => i !== index));
    setMode('custom');
  }

  function addEnv() {
    setEnvs((prev) => [...prev, { name: '', slug: '' }]);
    setMode('custom');
  }

  function updateEnv(index: number, patch: Partial<NewEnvironmentInput>) {
    setEnvs((prev) => prev.map((env, i) => (i === index ? { ...env, ...patch } : env)));
  }

  function moveEnv(index: number, by: -1 | 1) {
    setEnvs((prev) => {
      const target = index + by;
      if (target < 0 || target >= prev.length) return prev;
      const next = [...prev];
      [next[index], next[target]] = [next[target], next[index]];
      return next;
    });
  }

  const invalid =
    !name.trim() ||
    (mode === 'copy' && !copyFrom) ||
    (mode === 'custom' &&
      (envs.length === 0 || envs.some((env) => !env.name.trim() || !env.slug.trim())));

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!invalid) create.mutate();
  }

  // Shared by the backdrop, Escape, and the Cancel button (a plain button,
  // not Base UI's own close trigger, so it would otherwise skip this and
  // leave stale text in the fields for whoever opens the dialog next).
  function handleOpenChange(open: boolean) {
    if (!open && create.isPending) return;
    if (!open) reset();
    onOpenChange(open);
  }

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent className="max-w-lg">
        <form onSubmit={submit} className="flex min-h-0 flex-col gap-5">
          <DialogHeader>
            <DialogTitle>{m.shell_project_new()}</DialogTitle>
          </DialogHeader>
          <DialogBody className="space-y-5 overflow-y-auto">
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="new-project-name">{m.projects_field_name()}</FieldLabel>
                <Input
                  id="new-project-name"
                  value={name}
                  onChange={(e) => updateName(e.target.value)}
                  required
                  autoFocus
                  autoComplete="off"
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="new-project-slug">{m.projects_field_slug()}</FieldLabel>
                <Input
                  id="new-project-slug"
                  isMono
                  dir="ltr"
                  value={slug}
                  onChange={(e) => {
                    setSlug(e.target.value);
                    setSlugEdited(true);
                  }}
                  pattern={slugPattern.source}
                  autoComplete="off"
                  spellCheck={false}
                />
                <FieldDescription>{m.projects_field_slug_hint()}</FieldDescription>
                <FieldError>{create.isError ? describeCreateError(create.error) : null}</FieldError>
              </Field>
              <Field>
                <FieldLabel
                  htmlFor="new-project-description"
                  hint={m.projects_field_description_optional()}
                >
                  {m.projects_field_description()}
                </FieldLabel>
                <TextArea
                  id="new-project-description"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  rows={2}
                />
              </Field>
              <Field>
                <FieldLabel>{m.projects_field_environments()}</FieldLabel>
                <Segmented
                  value={mode}
                  onChange={selectMode}
                  options={[
                    { value: 'default', label: m.projects_env_default() },
                    { value: 'custom', label: m.projects_env_custom() },
                    { value: 'copy', label: m.projects_env_copy() },
                  ]}
                />
                {mode === 'copy' ? (
                  <>
                    <FieldLabel htmlFor="new-project-copy-from" className="sr-only">
                      {m.projects_copy_from_label()}
                    </FieldLabel>
                    <select
                      id="new-project-copy-from"
                      className={cn(inputVariants(), 'appearance-none')}
                      value={copyFrom}
                      onChange={(e) => setCopyFrom(e.target.value)}
                    >
                      <option value="">{m.projects_copy_from_placeholder()}</option>
                      {projects.map((p) => (
                        <option key={p.id} value={p.slug}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                  </>
                ) : (
                  <>
                    <ul className="divide-y divide-border rounded-md border border-border">
                      {envs.map((env, index) => (
                        <li key={index} className="flex items-center gap-2 px-2.5 py-1.5">
                          {mode === 'custom' ? (
                            <>
                              <Input
                                value={env.name}
                                onChange={(e) => updateEnv(index, { name: e.target.value })}
                                aria-label={m.projects_env_name_label()}
                                size="sm"
                                className="flex-1"
                                required
                              />
                              <Input
                                value={env.slug}
                                onChange={(e) => updateEnv(index, { slug: e.target.value })}
                                aria-label={m.projects_env_slug_label()}
                                size="sm"
                                isMono
                                dir="ltr"
                                className="w-28"
                                required
                              />
                            </>
                          ) : (
                            <>
                              <span className="flex-1 text-sm">{env.name}</span>
                              <span dir="ltr" className="font-mono text-[13px] text-accent">
                                {env.slug}
                              </span>
                            </>
                          )}
                          <IconButton
                            variant="ghost-muted"
                            size="xs"
                            type="button"
                            aria-label={m.projects_env_move_up()}
                            isDisabled={index === 0}
                            onClick={() => moveEnv(index, -1)}
                          >
                            <ArrowUpIcon />
                          </IconButton>
                          <IconButton
                            variant="ghost-muted"
                            size="xs"
                            type="button"
                            aria-label={m.projects_env_move_down()}
                            isDisabled={index === envs.length - 1}
                            onClick={() => moveEnv(index, 1)}
                          >
                            <ArrowDownIcon />
                          </IconButton>
                          <IconButton
                            variant="ghost-muted"
                            size="xs"
                            type="button"
                            aria-label={m.projects_env_remove({ name: env.name || env.slug })}
                            onClick={() => removeEnv(index)}
                          >
                            <XIcon />
                          </IconButton>
                        </li>
                      ))}
                    </ul>
                    <Button type="button" variant="ghost" size="sm" onClick={addEnv}>
                      <PlusIcon />
                      {m.projects_env_add()}
                    </Button>
                  </>
                )}
              </Field>
            </FieldGroup>
          </DialogBody>
          <DialogFooter className="items-center">
            <span className="me-auto text-sm text-accent">{m.projects_admin_note()}</span>
            <Button
              type="button"
              variant="ghost"
              onClick={() => handleOpenChange(false)}
              isDisabled={create.isPending}
            >
              {m.common_cancel()}
            </Button>
            <Button
              type="submit"
              variant="primary"
              isDisabled={invalid}
              isPending={create.isPending}
            >
              {m.projects_create()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
