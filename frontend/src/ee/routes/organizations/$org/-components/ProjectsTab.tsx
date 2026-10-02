import { useState } from 'react';
import type { FormEvent } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { PlusIcon } from 'lucide-react';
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
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Pagination,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
  TextArea,
} from '@/components/primitive';
import { ConfirmDialog, ProjectChip } from '@/components/platform';
import {
  describeError,
  isSlugInvalid,
  projectsQueryOptions,
  slugify,
  organizationKey,
} from '@/lib/api';
import type { OrganizationRef, Project } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { usePagination, useSearchBox } from '@/lib/pagination';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';
import {
  createOrganizationProject,
  moveProject,
  organizationProjectPageQueryOptions,
  organizationsKey,
} from '@/ee/api';
import type { Organization } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import type { OrgTabAddress } from './address';

/** A project as the caller's own list carries it, with the organization that owns it. */
type PlacedProject = Project & { organization?: OrganizationRef | null };

/**
 * The projects an organization owns, with the caller's own roles in each. New
 * project makes one here; Move here brings in one of the caller's projects
 * that belongs to no organization; Remove takes one out to the instance, its
 * memberships as they were. A project moves between two organizations by
 * way of the instance.
 */
export function ProjectsTab({
  organization,
  mayCreate,
  mayRemove,
  address,
}: {
  organization: Organization;
  /** The organization's `project: create`. */
  mayCreate: boolean;
  /** The organization's `organization: edit`, which taking a project out needs. */
  mayRemove: boolean;
  address: OrgTabAddress;
}) {
  const growth = useLicensedGrowth();
  const [search, setSearch] = useSearchBox(address.search, address.onSearch);
  const typed = address.search ?? '';
  const [panel, setPanel] = useState<null | 'new' | 'move'>(null);
  const [removing, setRemoving] = useState<Project | null>(null);
  const { data: page, pagination } = usePagination(
    { filters: { search: typed }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => organizationProjectPageQueryOptions(organization.slug, params),
    (d) => d.items.length,
  );

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <Input
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={m.org_projects_search()}
          aria-label={m.org_projects_search()}
          className="max-w-56"
        />
        {mayCreate ? (
          <div className="ms-auto flex flex-wrap items-center gap-2">
            {!growth ? <NeedsLicense /> : null}
            <Button isDisabled={!growth} onClick={() => setPanel('move')}>
              {m.org_projects_move_here()}
            </Button>
            <Button variant="primary" isDisabled={!growth} onClick={() => setPanel('new')}>
              <PlusIcon />
              {m.org_projects_new()}
            </Button>
          </div>
        ) : null}
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.org_projects_column_project()}</TableHead>
            <TableHead>{m.org_projects_column_your_roles()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={3}>
              {typed === '' ? m.org_projects_empty() : m.org_projects_empty_filtered()}
            </TableEmpty>
          ) : (
            page.items.map((project) => (
              <TableRow key={project.id}>
                <TableCell className="font-medium">
                  <span className="inline-flex items-center gap-2">
                    <ProjectChip color={project.color} />
                    {project.isMember ? (
                      <Link {...projectHome(project)} className="hover:underline">
                        <bdi>{project.name}</bdi>
                      </Link>
                    ) : (
                      <bdi>{project.name}</bdi>
                    )}
                    <span dir="ltr" className="font-mono text-[13px] font-normal text-accent">
                      {project.slug}
                    </span>
                  </span>
                </TableCell>
                <TableCell>
                  {project.roles.length > 0 ? (
                    <span className="inline-flex flex-wrap gap-1">
                      {project.roles.map((role) => (
                        <Badge key={role} variant="outline">
                          {roleName(role)}
                        </Badge>
                      ))}
                    </span>
                  ) : (
                    <span className="text-muted">{m.org_projects_no_access()}</span>
                  )}
                </TableCell>
                <TableCell variant="action">
                  {mayRemove ? (
                    <Button variant="ghost" size="sm" onClick={() => setRemoving(project)}>
                      {m.org_projects_remove()}
                    </Button>
                  ) : null}
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      {panel === 'new' ? (
        <NewProjectDialog organization={organization} onClose={() => setPanel(null)} />
      ) : null}
      {panel === 'move' ? (
        <MoveHereDialog organization={organization} onClose={() => setPanel(null)} />
      ) : null}
      {removing ? (
        <RemoveProjectDialog
          organization={organization}
          project={removing}
          onClose={() => setRemoving(null)}
        />
      ) : null}
    </>
  );
}

/** After a project comes or goes: the organization's list and counts, and the caller's projects. */
function useProjectsMoved(organization: Organization) {
  const queryClient = useQueryClient();
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: organizationKey(organization.slug) }),
      queryClient.invalidateQueries({ queryKey: organizationsKey }),
      queryClient.invalidateQueries({ queryKey: projectsQueryOptions.queryKey }),
    ]);
}

function NewProjectDialog({
  organization,
  onClose,
}: {
  organization: Organization;
  onClose: () => void;
}) {
  const navigate = useNavigate();
  const moved = useProjectsMoved(organization);
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [description, setDescription] = useState('');
  const invalidSlug = slug !== '' && isSlugInvalid(slug);
  const create = useMutation({
    mutationFn: () =>
      createOrganizationProject(organization.id, {
        name: name.trim(),
        ...(slug ? { slug } : {}),
        ...(description.trim() ? { description: description.trim() } : {}),
      }),
    onSuccess: async (project) => {
      await moved();
      onClose();
      void navigate(projectHome(project));
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    if (name.trim() && !invalidSlug) create.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !create.isPending && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.org_projects_new()}</DialogTitle>
          <DialogDescription>
            <Rich
              text={m.org_projects_new_description({ organization: organization.name })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <form id="org-new-project" onSubmit={submit}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="org-project-name">{m.org_projects_field_name()}</FieldLabel>
                <Input
                  id="org-project-name"
                  autoFocus
                  autoComplete="off"
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!slugTouched) setSlug(slugify(e.target.value));
                  }}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="org-project-slug">{m.org_projects_field_slug()}</FieldLabel>
                <Input
                  id="org-project-slug"
                  dir="ltr"
                  isMono
                  spellCheck={false}
                  autoComplete="off"
                  value={slug}
                  isError={invalidSlug}
                  onChange={(e) => {
                    setSlugTouched(true);
                    setSlug(e.target.value);
                  }}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="org-project-description" hint={m.common_optional()}>
                  {m.org_projects_field_description()}
                </FieldLabel>
                <TextArea
                  id="org-project-description"
                  rows={2}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                />
              </Field>
              <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
            </FieldGroup>
          </form>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} isDisabled={create.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            form="org-new-project"
            variant="primary"
            isPending={create.isPending}
            isDisabled={!name.trim() || invalidSlug}
          >
            {m.org_projects_create()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * One of the caller's projects that belongs to no organization, brought into
 * this one. Its members stay; one from outside the organization while it
 * allows none is refused, and the server says so.
 */
function MoveHereDialog({
  organization,
  onClose,
}: {
  organization: Organization;
  onClose: () => void;
}) {
  const moved = useProjectsMoved(organization);
  const projects = useQuery(projectsQueryOptions);
  const candidates = ((projects.data ?? []) as PlacedProject[]).filter((p) => !p.organization);
  const [chosen, setChosen] = useState('');
  const move = useMutation({
    mutationFn: () => moveProject(chosen, organization.id),
    onSuccess: async () => {
      await moved();
      onClose();
    },
  });
  return (
    <Dialog open onOpenChange={(open) => !open && !move.isPending && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.org_projects_move_here()}</DialogTitle>
          <DialogDescription>
            <Rich
              text={m.org_projects_move_here_description({ organization: organization.name })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="org-move-project">{m.org_projects_move_field()}</FieldLabel>
              <Select
                items={candidates.map((p) => ({ value: p.slug, label: p.name }))}
                value={chosen}
                onValueChange={(value) => setChosen(value as string)}
              >
                <SelectTrigger id="org-move-project">
                  <SelectValue placeholder={m.org_projects_move_placeholder()} />
                </SelectTrigger>
                <SelectContent>
                  {candidates.map((p) => (
                    <SelectItem key={p.slug} value={p.slug}>
                      <bdi>{p.name}</bdi>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {projects.isSuccess && candidates.length === 0 ? (
                <FieldDescription>{m.org_projects_move_none()}</FieldDescription>
              ) : null}
            </Field>
            <FieldError>{move.isError ? describeError(move.error) : null}</FieldError>
          </FieldGroup>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} isDisabled={move.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            variant="primary"
            isPending={move.isPending}
            isDisabled={!chosen}
            onClick={() => move.mutate()}
          >
            {m.org_projects_move_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Taking a project out to the instance, a way out that works whatever the
 * licence says. The organization's own people, identities and groups cannot
 * stay in a project it no longer owns: while any are members the server
 * refuses, naming how many, and they are removed on the project's access page.
 */
function RemoveProjectDialog({
  organization,
  project,
  onClose,
}: {
  organization: Organization;
  project: Project;
  onClose: () => void;
}) {
  const moved = useProjectsMoved(organization);
  const remove = useMutation({
    mutationFn: () => moveProject(project.slug, null),
    onSuccess: async () => {
      await moved();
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
          text={m.org_projects_remove_title({ name: project.name })}
          tags={{ name: (s) => <bdi>{s}</bdi> }}
        />
      }
      description={m.org_projects_remove_description()}
      confirmLabel={m.org_projects_remove()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}
