import * as React from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { Icon } from '../Icon';
import { IconButton } from '../IconButton';

type PaginationProps = Omit<React.ComponentProps<'nav'>, 'children'> & {
  /** One-based. */
  page: number;
  pageCount: number;
  total: number;
  /** One-based positions of the first and last row on this page. */
  first: number;
  last: number;
  onPageChange: (page: number) => void;
};

/**
 * The row under a paged table: which rows are showing, and the previous and
 * next buttons. Absent when everything fits on one page, so a short list
 * carries no control it cannot use.
 */
function Pagination({
  page,
  pageCount,
  total,
  first,
  last,
  onPageChange,
  className,
  ...props
}: PaginationProps) {
  if (pageCount <= 1) return null;
  return (
    <nav
      data-slot="pagination"
      aria-label={m.pagination_label()}
      className={cn('flex items-center gap-3 text-sm text-accent', className)}
      {...props}
    >
      <span aria-live="polite" className="tabular-nums">
        {m.pagination_range({ first, last, total })}
      </span>
      <span className="ms-auto tabular-nums">{m.pagination_page({ page, pageCount })}</span>
      <div className="flex items-center gap-1">
        <IconButton
          variant="ghost-muted"
          size="sm"
          aria-label={m.pagination_previous()}
          isDisabled={page <= 1}
          onClick={() => onPageChange(page - 1)}
        >
          <Icon icon={ChevronLeftIcon} mirrors />
        </IconButton>
        <IconButton
          variant="ghost-muted"
          size="sm"
          aria-label={m.pagination_next()}
          isDisabled={page >= pageCount}
          onClick={() => onPageChange(page + 1)}
        >
          <Icon icon={ChevronRightIcon} mirrors />
        </IconButton>
      </div>
    </nav>
  );
}

export { Pagination };
export type { PaginationProps };
