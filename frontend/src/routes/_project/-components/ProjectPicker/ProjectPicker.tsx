import { useMemo, useState } from 'react';
import { Link, useLocation, useNavigate } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { ChevronRightIcon, FolderOpenIcon, LockIcon } from 'lucide-react';
import { Button, Input } from '@/components/primitive';
import { ProjectChip } from '@/components/platform';
import { projectsQueryOptions } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { chooseProject } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';

/**
 * Why a page under a project is not shown: the address names no project, or
 * one the caller cannot open (`project`). Thrown by the project layout's guard
 * so that no page's own guard or loader runs for it.
 */
export class ProjectUnavailable extends Error {
  constructor(readonly project?: string) {
    super('project unavailable');
    this.name = 'ProjectUnavailable';
  }
}

/**
 * The whole screen, in place of a page that belongs to a project when the
 * address does not name one the caller can open. Choosing one comes back to the
 * page that was asked for, at the same address with that project named, and
 * replaces the entry, so Back never returns to the picker. A project this
 * session may not open for want of a second step is listed but disabled, and
 * a line under the list says what opens it.
 */
export function ProjectPicker({ missing }: { missing?: string }) {
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const canCreate = useSession()?.user.canCreateProjects ?? false;
  const location = useLocation();
  const navigate = useNavigate();
  const [filter, setFilter] = useState('');

  // The project last opened comes first: most people pick it again.
  const ordered = useMemo(() => {
    const last = chooseProject(projects);
    return last ? [last, ...projects.filter((p) => p.id !== last.id)] : projects;
  }, [projects]);
  const matches = useMemo(() => {
    const needle = filter.trim().toLowerCase();
    if (!needle) return ordered;
    return ordered.filter(
      (p) => p.name.toLowerCase().includes(needle) || p.slug.toLowerCase().includes(needle),
    );
  }, [filter, ordered]);

  const anyLocked = matches.some((p) => p.mfaRequired);

  const choose = (slug: string) => {
    void navigate({
      to: location.pathname,
      search: { ...location.search, project: slug },
      replace: true,
    });
  };

  return (
    <div
      data-slot="project-picker"
      className="fixed inset-0 z-40 overflow-y-auto bg-page px-4 py-6 text-foreground"
    >
      <section
        aria-labelledby="project-picker-title"
        className="mx-auto w-full max-w-lg space-y-6 pt-[8vh]"
      >
        <div className="space-y-2">
          <h1 id="project-picker-title" className="text-2xl font-semibold tracking-tight">
            {m.project_picker_title()}
          </h1>
          <p className="text-[15px] leading-relaxed text-accent">
            {missing ? (
              <Rich
                text={m.project_picker_missing({ project: missing })}
                tags={{ name: (s) => <span dir="ltr">{s}</span> }}
              />
            ) : (
              m.project_picker_intro()
            )}
          </p>
        </div>
        {projects.length === 0 ? (
          <div className="space-y-1 rounded-lg border border-border bg-container p-4 text-sm">
            <p className="font-medium">{m.projects_empty_title()}</p>
            <p className="text-accent">
              {canCreate ? m.projects_empty_can_create() : m.projects_empty_cannot_create()}
            </p>
          </div>
        ) : (
          <div className="space-y-2">
            <Input
              type="search"
              autoFocus
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={m.shell_project_find()}
              aria-label={m.shell_project_find()}
              spellCheck={false}
            />
            {matches.length === 0 ? (
              <p className="px-1 py-2 text-sm text-accent">{m.shell_project_none()}</p>
            ) : (
              <ul
                aria-label={m.project_picker_list()}
                className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-container"
              >
                {matches.map((p) => (
                  <li key={p.id}>
                    <button
                      type="button"
                      disabled={p.mfaRequired}
                      onClick={() => choose(p.slug)}
                      className="flex w-full items-center gap-3 px-4 py-3 text-start transition-colors enabled:hover:bg-container-hover focus-visible:bg-container-hover focus-visible:outline-none disabled:cursor-not-allowed disabled:opacity-60"
                    >
                      <ProjectChip color={p.color} />
                      <span className="min-w-0 flex-1">
                        <bdi className="block truncate font-medium">{p.name}</bdi>
                        <span
                          dir="ltr"
                          className="block truncate font-mono text-[13px] text-accent"
                        >
                          {p.slug}
                        </span>
                      </span>
                      {p.mfaRequired ? (
                        <span className="flex shrink-0 items-center gap-1.5 text-xs text-accent">
                          <LockIcon className="size-3.5" />
                          {m.project_mfa_locked()}
                        </span>
                      ) : (
                        <>
                          <span className="shrink-0 text-xs text-accent">
                            {p.roles.map(roleName).join(', ')}
                          </span>
                          <ChevronRightIcon className="size-4 shrink-0 text-accent rtl:rotate-180" />
                        </>
                      )}
                    </button>
                  </li>
                ))}
              </ul>
            )}
            {anyLocked ? (
              <p className="px-1 text-sm text-accent">
                <Rich
                  text={m.project_picker_mfa_hint()}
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
        )}
        <Button variant="ghost" render={<Link to="/projects" />}>
          <FolderOpenIcon />
          {m.shell_project_all()}
        </Button>
      </section>
    </div>
  );
}
