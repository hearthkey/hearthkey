import { useCallback, useMemo, useState } from 'react';
import { useNavigate, useRouterState } from '@tanstack/react-router';
import { CheckIcon, FolderOpenIcon, PlusIcon } from 'lucide-react';
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  Input,
} from '@/components/primitive';
import { cn } from '@/lib/cn';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import type { Project } from '@/lib/api';
import { m } from '@/paraglide/messages';

/**
 * A project's colour square, so a switch is recognisable before the name is
 * read. The colour is derived from the slug, which means it never changes and
 * nothing has to store it.
 */
const chipColours = ['bg-primary', 'bg-success', 'bg-info', 'bg-warning'] as const;

export function ProjectChip({ slug, className }: { slug: string; className?: string }) {
  const hash = [...slug].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7);
  return (
    <span
      data-slot="project-chip"
      aria-hidden="true"
      className={cn(
        'inline-block size-3 shrink-0 rounded-sm',
        chipColours[hash % chipColours.length],
        className,
      )}
    />
  );
}

/** What choosing something in the menu means. */
export type ProjectChoice = Project | 'all-projects' | 'new-project';

/** Keys the menu itself handles while the search field has focus. */
const menuKeys = new Set(['ArrowDown', 'ArrowUp', 'Home', 'End', 'Enter', 'Escape', 'Tab']);

/**
 * The menu behind the project crumb: every project the caller is in, with
 * their role there, and the two ways out of a project. The shell renders this
 * as the content of the dropdown whose trigger is the crumb itself.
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
          matches.map((p) => (
            <DropdownMenuItem
              key={p.id}
              role="menuitemradio"
              aria-checked={p.id === current.id}
              onClick={() => onChoose(p)}
            >
              <ProjectChip slug={p.slug} />
              <bdi className="truncate">{p.name}</bdi>
              <span className="ms-auto flex items-center gap-2 ps-2 text-xs text-accent">
                {p.roles.map(roleName).join(', ')}
                {p.id === current.id ? <CheckIcon /> : null}
              </span>
            </DropdownMenuItem>
          ))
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

/** The pages a project has, by the segment of the path that names them. */
const pageRoutes = {
  access: '/projects/$project/access',
  settings: '/projects/$project/settings',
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
      const page = pathname.split('/')[3];
      if (page && page in pageRoutes) {
        void navigate({ to: pageRoutes[page as Page], params: { project: choice.slug } });
        return;
      }
      void navigate(projectHome(choice));
    },
    [navigate, pathname],
  );
}
