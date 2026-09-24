import * as React from 'react';
import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva } from 'class-variance-authority';
import { cn } from '@/lib/cn';

/**
 * One row of the left navigation. It renders an `<a>` by default; the shell
 * gives it a router `Link` through `render`, and the link marks itself
 * `data-status="active"` when the route it points at is the one on screen.
 */
export const navItemVariants = cva(
  'flex w-full items-center gap-2.5 rounded-md px-2.5 py-1.5 text-[14px] text-label transition-colors outline-0 hover:bg-foreground/5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 [&>svg]:size-4 [&>svg]:shrink-0 [&>svg]:text-accent data-[status=active]:bg-foreground/5 data-[status=active]:font-medium data-[status=active]:text-foreground data-[status=active]:[&>svg]:text-foreground',
  {
    variants: {
      isActive: { true: 'bg-foreground/5 font-medium text-foreground [&>svg]:text-foreground' },
    },
  },
);

function NavItem({ className, render, ref, ...props }: useRender.ComponentProps<'a'>) {
  return useRender({
    defaultTagName: 'a',
    render,
    ref,
    props: {
      'data-slot': 'nav-item',
      ...mergeProps<'a'>(props, { className: cn(navItemVariants(), className) }),
    },
  });
}

/**
 * A group of navigation rows under a heading. The heading is plain text on
 * purpose: the first section is headed by a project's name and switching
 * project happens in the breadcrumb, not here.
 */
function NavSection({
  heading,
  className,
  children,
  ...props
}: React.ComponentProps<'div'> & { heading: React.ReactNode }) {
  return (
    <div data-slot="nav-section" className={cn('space-y-0.5', className)} {...props}>
      {/* The heading is shown as written: a project's name is data. */}
      <div className="truncate px-2.5 pt-1 pb-1 text-[11px] font-medium tracking-wide text-accent">
        {heading}
      </div>
      {children}
    </div>
  );
}

export { NavItem, NavSection };
