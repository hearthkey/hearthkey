import * as React from 'react';
import { cn } from '@/lib/cn';

type PageHeaderProps = Omit<React.ComponentProps<'header'>, 'title'> & {
  title: React.ReactNode;
  description?: React.ReactNode;
};

/** The row a page opens with: what it is, in a sentence or two. Children sit at the right. */
function PageHeader({ title, description, className, children, ...props }: PageHeaderProps) {
  return (
    <header
      data-slot="page-header"
      className={cn('flex flex-wrap items-start gap-4', className)}
      {...props}
    >
      <div className="min-w-0 space-y-1">
        <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
        {description ? (
          <p className="max-w-3xl text-[15px] leading-relaxed text-accent">{description}</p>
        ) : null}
      </div>
      {children ? <div className="ms-auto flex items-center gap-2">{children}</div> : null}
    </header>
  );
}

export { PageHeader };
export type { PageHeaderProps };
