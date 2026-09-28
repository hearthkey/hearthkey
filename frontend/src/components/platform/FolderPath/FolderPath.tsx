import * as React from 'react';
import { ChevronRightIcon } from 'lucide-react';
import {
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
  Icon,
} from '@/components/primitive';
import { cn } from '@/lib/cn';
import { pathSegments, rootPath } from '@/lib/api';
import { m } from '@/paraglide/messages';

type FolderPathProps = Omit<React.ComponentProps<'nav'>, 'children'> & {
  /** The folder being looked at, `/` for the project's root. */
  path: string;
  /**
   * The element a step of the path is rendered as, given its absolute path.
   * A router `Link` in the application; an `<a>` in the gallery.
   */
  linkTo: (path: string) => React.ReactElement;
  /** What the folder holds, shown at the end of the line. */
  summary?: React.ReactNode;
};

/**
 * Where in the project's folder tree the page is, a step at a time. Paths read
 * left to right whichever way the page around them runs, so every step is
 * isolated and directed.
 */
function FolderPath({ path, linkTo, summary, className, ...props }: FolderPathProps) {
  const segments = pathSegments(path);
  const atRoot = segments.length === 0;
  return (
    <nav
      data-slot="folder-path"
      aria-label={m.folder_path_label()}
      className={cn('flex min-w-0 flex-wrap items-center gap-2', className)}
      {...props}
    >
      <BreadcrumbList className="gap-0.5 font-mono">
        <BreadcrumbItem>
          {atRoot ? (
            <BreadcrumbPage aria-label={m.folder_path_root()} dir="ltr">
              /
            </BreadcrumbPage>
          ) : (
            <BreadcrumbLink render={linkTo(rootPath)} aria-label={m.folder_path_root()} dir="ltr">
              /
            </BreadcrumbLink>
          )}
        </BreadcrumbItem>
        {segments.map((name, i) => {
          const here = '/' + segments.slice(0, i + 1).join('/');
          const last = i === segments.length - 1;
          return (
            <React.Fragment key={here}>
              <BreadcrumbSeparator>
                <Icon icon={ChevronRightIcon} mirrors className="size-3" />
              </BreadcrumbSeparator>
              <BreadcrumbItem>
                {last ? (
                  <BreadcrumbPage dir="ltr">{name}</BreadcrumbPage>
                ) : (
                  <BreadcrumbLink render={linkTo(here)} dir="ltr">
                    {name}
                  </BreadcrumbLink>
                )}
              </BreadcrumbItem>
            </React.Fragment>
          );
        })}
      </BreadcrumbList>
      {summary ? <span className="ms-auto text-sm text-accent">{summary}</span> : null}
    </nav>
  );
}

export { FolderPath };
export type { FolderPathProps };
