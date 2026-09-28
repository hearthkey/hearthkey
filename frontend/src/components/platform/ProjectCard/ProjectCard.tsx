import * as React from 'react';
import { Link } from '@tanstack/react-router';
import { Badge } from '@/components/primitive';
import type { Project } from '@/lib/api';
import { cn } from '@/lib/cn';
import { isToday, shortDate } from '@/lib/format';
import { projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';

type ProjectCardProps = Omit<React.ComponentProps<'a'>, 'href'> & { project: Project };

/** One project as a card that opens it: name, slug, the caller's roles, its
 * environments and, when the access is through a group, which one. */
function ProjectCard({ project, className, ...props }: ProjectCardProps) {
  const home = projectHome(project);
  return (
    <Link
      data-slot="project-card"
      to={home.to}
      params={home.params}
      className={cn(
        'flex flex-col gap-3 rounded-lg border border-border bg-container p-4 transition-colors hover:border-foreground/20 hover:bg-container-hover',
        className,
      )}
      {...props}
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

export { ProjectCard };
export type { ProjectCardProps };
