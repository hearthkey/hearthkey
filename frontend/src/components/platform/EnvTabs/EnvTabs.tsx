import * as React from 'react';
import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva } from 'class-variance-authority';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/**
 * One environment of a project. A tab is a place, not a control: each one is a
 * link to that environment's own address, so a tab can be opened in a new
 * window, bookmarked and returned to with Back. It renders an `<a>` and takes
 * a router `Link` through `render`, which marks itself `data-status="active"`.
 */
export const envTabVariants = cva(
  cn(
    'relative flex shrink-0 cursor-pointer items-center rounded-t-md border-b-2 border-transparent px-3 py-1.5',
    'text-sm text-label transition-colors outline-0 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50',
    'data-[status=active]:border-primary data-[status=active]:font-medium data-[status=active]:text-foreground',
  ),
  {
    variants: {
      isActive: { true: 'border-primary font-medium text-foreground' },
    },
  },
);

type EnvTabProps = useRender.ComponentProps<'a'> & {
  /** For a tab outside a router, where nothing marks itself active. */
  isActive?: boolean;
};

function EnvTab({ className, isActive, render, ref, ...props }: EnvTabProps) {
  return useRender({
    defaultTagName: 'a',
    render,
    ref,
    props: {
      'data-slot': 'env-tab',
      ...mergeProps<'a'>(props, { className: cn(envTabVariants({ isActive }), className) }),
    },
  });
}

/**
 * The strip of environments, in the order the project gives them. It scrolls
 * rather than wraps, so the row it shares with the page's controls keeps its
 * height however many environments a project has.
 */
function EnvTabs({ className, ...props }: React.ComponentProps<'nav'>) {
  return (
    <nav
      data-slot="env-tabs"
      aria-label={m.env_tabs_label()}
      className={cn(
        'flex min-w-0 items-center gap-1 overflow-x-auto border-b border-border',
        className,
      )}
      {...props}
    />
  );
}

export { EnvTab, EnvTabs };
export type { EnvTabProps };
