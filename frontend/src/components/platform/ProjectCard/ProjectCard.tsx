import * as React from 'react';
import { Link } from '@tanstack/react-router';
import { LockIcon } from 'lucide-react';
import { Badge } from '@/components/primitive';
import type { Project } from '@/lib/api';
import { cn } from '@/lib/cn';
import { Rich } from '@/lib/i18n';
import { isToday, shortDate } from '@/lib/format';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';
import { ProjectChip } from '../ProjectColor';

type ProjectCardProps = Omit<React.ComponentProps<'a'>, 'href'> & { project: Project };

/** One project as a card that opens it: its colour, name, slug, the caller's roles, its
 * environments and, when the access is through a group, which one. A project this
 * session may not open for want of a second step is the same card, dimmed and
 * opening nothing, with a line saying what would open it. */
function ProjectCard({ project, className, ...props }: ProjectCardProps) {
  const card = 'flex flex-col gap-3 rounded-lg border border-border bg-container p-4';
  if (project.mfaRequired) {
    return (
      <div data-slot="project-card" aria-disabled="true" className={cn(card, className)}>
        <div className="flex flex-col gap-3 opacity-60">
          <ProjectCardBody project={project} />
        </div>
        <p className="flex items-start gap-1.5 text-xs text-accent">
          <LockIcon className="mt-px size-3.5 shrink-0" />
          <span>
            <Rich
              text={m.project_card_mfa_locked()}
              tags={{
                link: (s) => (
                  <Link className="text-primary underline" to="/account" hash="security">
                    {s}
                  </Link>
                ),
              }}
            />
          </span>
        </p>
      </div>
    );
  }
  return (
    <Link
      data-slot="project-card"
      {...projectHome(project)}
      className={cn(
        card,
        'transition-colors hover:border-foreground/20 hover:bg-container-hover',
        className,
      )}
      {...props}
    >
      <ProjectCardBody project={project} />
    </Link>
  );
}

function ProjectCardBody({ project }: { project: Project }) {
  return (
    <>
      <div className="flex items-start gap-2">
        <ProjectChip color={project.color} className="mt-1.5" />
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
    </>
  );
}

export { ProjectCard };
export type { ProjectCardProps };
