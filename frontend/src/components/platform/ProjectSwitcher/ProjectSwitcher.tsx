import { useCallback, useId, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { CheckIcon, FolderOpenIcon, LockIcon, PlusIcon } from 'lucide-react';
import {
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  Input,
} from '@/components/primitive';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import type { OrganizationRef, Project } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { ProjectChip } from '../ProjectColor';

/** What choosing something in the menu means. */
export type ProjectChoice = Project | 'all-projects' | 'new-project';

/** Keys the menu itself handles while the search field has focus. */
const menuKeys = new Set(['ArrowDown', 'ArrowUp', 'Home', 'End', 'Enter', 'Escape', 'Tab']);

/** The projects of one organization, or the instance-level ones (`organization` null). */
interface ProjectGroup {
  organization: OrganizationRef | null;
  projects: Project[];
}

/**
 * The projects by organization, organizations by name and the instance-level
 * ones last, each keeping the order it was given; null when the projects
 * belong to fewer than two organizations, since a heading would then say
 * nothing a reader needs.
 */
export function groupByOrganization(projects: Project[]): ProjectGroup[] | null {
  const groups = new Map<string, ProjectGroup>();
  for (const project of projects) {
    const key = project.organization?.id ?? '';
    const group = groups.get(key) ?? { organization: project.organization, projects: [] };
    group.projects.push(project);
    groups.set(key, group);
  }
  const owned = [...groups.values()].filter((g) => g.organization !== null);
  if (owned.length < 2) return null;
  owned.sort((a, b) => a.organization!.name.localeCompare(b.organization!.name));
  const instance = groups.get('');
  return instance ? [...owned, instance] : owned;
}

/**
 * The menu behind the project crumb: every project the caller is in, with
 * their role there, and the two ways out of a project. Projects are headed by
 * their organization when they span more than one. One this session may not
 * open for want of a second step is listed but cannot be chosen, and says why
 * in place of the role. The shell renders this as the content of the dropdown
 * whose trigger is the crumb itself.
 */
export function ProjectMenu({
  current,
  projects,
  canCreate,
  onChoose,
}: {
  current: Project;
  projects: Project[];
  /** Whether to offer "New project": the server's answer, never worked out here. */
  canCreate: boolean;
  onChoose: (choice: ProjectChoice) => void;
}) {
  const [filter, setFilter] = useState('');

  const matches = useMemo(() => {
    const needle = filter.trim().toLowerCase();
    if (!needle) return projects;
    return projects.filter(
      (p) => p.name.toLowerCase().includes(needle) || p.slug.toLowerCase().includes(needle),
    );
  }, [filter, projects]);

  return (
    <DropdownMenuContent align="start" className="min-w-64 p-0">
      <div className="p-1">
        <Input
          type="search"
          autoFocus
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          // The menu reads printable keys as its own type-ahead. Here they
          // belong to the field, so only the keys that move between items and
          // close the menu are left to it.
          onKeyDown={(e) => {
            if (!menuKeys.has(e.key)) e.stopPropagation();
          }}
          placeholder={m.shell_project_find()}
          aria-label={m.shell_project_find()}
          spellCheck={false}
          className="h-8"
        />
      </div>
      <div className="max-h-64 overflow-y-auto p-1">
        {matches.length === 0 ? (
          <p className="px-2.5 py-1.5 text-sm text-accent">{m.shell_project_none()}</p>
        ) : (
          <ProjectItems projects={matches} current={current} onChoose={onChoose} />
        )}
      </div>
      <DropdownMenuSeparator className="mx-0" />
      <div className="p-1">
        <DropdownMenuItem onClick={() => onChoose('all-projects')}>
          <FolderOpenIcon />
          {m.shell_project_all()}
        </DropdownMenuItem>
        {canCreate ? (
          <DropdownMenuItem onClick={() => onChoose('new-project')}>
            <PlusIcon />
            {m.shell_project_new()}
          </DropdownMenuItem>
        ) : null}
      </div>
    </DropdownMenuContent>
  );
}

function ProjectItems({
  projects,
  current,
  onChoose,
}: {
  projects: Project[];
  current: Project;
  onChoose: (choice: ProjectChoice) => void;
}) {
  const groups = groupByOrganization(projects);
  if (!groups) {
    return projects.map((p) => (
      <ProjectItem key={p.id} project={p} current={current} onChoose={onChoose} />
    ));
  }
  return groups.map((group) => (
    <OrganizationGroup key={group.organization?.id ?? ''} organization={group.organization}>
      {group.projects.map((p) => (
        <ProjectItem key={p.id} project={p} current={current} onChoose={onChoose} />
      ))}
    </OrganizationGroup>
  ));
}

function OrganizationGroup({
  organization,
  children,
}: {
  organization: OrganizationRef | null;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <DropdownMenuGroup aria-labelledby={id}>
      <DropdownMenuLabel id={id} className="font-medium">
        {organization ? <bdi>{organization.name}</bdi> : m.shell_project_group_instance()}
      </DropdownMenuLabel>
      {children}
    </DropdownMenuGroup>
  );
}

function ProjectItem({
  project: p,
  current,
  onChoose,
}: {
  project: Project;
  current: Project;
  onChoose: (choice: ProjectChoice) => void;
}) {
  return (
    <DropdownMenuItem
      role="menuitemradio"
      aria-checked={p.id === current.id}
      isDisabled={p.mfaRequired}
      onClick={() => onChoose(p)}
    >
      <ProjectChip color={p.color} />
      <bdi className="truncate">{p.name}</bdi>
      <span className="ms-auto flex items-center gap-2 ps-2 text-xs text-accent">
        {p.mfaRequired ? (
          <>
            <LockIcon />
            {m.project_mfa_locked()}
          </>
        ) : (
          p.roles.map(roleName).join(', ')
        )}
        {p.id === current.id ? <CheckIcon /> : null}
      </span>
    </DropdownMenuItem>
  );
}

/** The pages a project has, by the first segment of the path that names them. */
const pageRoutes = {
  access: '/access',
  'project-settings': '/project-settings',
} as const;

type Page = keyof typeof pageRoutes;

/**
 * What the menu's choices do. Switching project keeps the page: Access
 * Control to Access Control, including from a role's editor, which is part of it. The folder and the environment filter are not
 * carried over, since they belong to the project being left, so a secrets page
 * lands on the other project's root folder with every environment shown. A
 * page the caller cannot see there sends itself back to that project's secrets
 * page when it loads.
 */
export function useProjectChoice() {
  const navigate = useNavigate();
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  return useCallback(
    (choice: ProjectChoice) => {
      if (choice === 'all-projects') {
        void navigate({ to: '/projects' });
        return;
      }
      if (choice === 'new-project') {
        // The list page owns the dialog; ?new opens it as soon as it lands.
        void navigate({ to: '/projects', search: { new: true } });
        return;
      }
      const page = pathname.split('/')[1];
      if (page && page in pageRoutes) {
        void navigate({ to: pageRoutes[page as Page], search: { project: choice.slug } });
        return;
      }
      void navigate(projectHome(choice));
    },
    [navigate, pathname],
  );
}
