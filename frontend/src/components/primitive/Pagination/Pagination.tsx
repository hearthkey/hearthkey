import * as React from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';
import { Icon } from '../Icon';
import { IconButton } from '../IconButton';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../Select';

type PaginationProps = Omit<React.ComponentProps<'nav'>, 'children'> & {
  /** One-based. */
  page: number;
  pageCount: number;
  total: number;
  /** One-based positions of the first and last row on this page. */
  first: number;
  last: number;
  onPageChange: (page: number) => void;
  /** Rows per page, and the choices offered for it. */
  pageSize: number;
  pageSizes: readonly number[];
  onPageSizeChange: (size: number) => void;
};

/**
 * The row under a paged table, at its end: how many rows a page holds, which
 * rows are showing, and the previous and next buttons. Always drawn, a single
 * page included, so the rows-per-page choice is reachable from any table.
 * Its own top margin sets it off from the table above, which collapses into a
 * `space-y-4` parent's gap; a control drawn inside the table's card passes
 * `mt-0`.
 */
function Pagination({
  page,
  pageCount,
  total,
  first,
  last,
  onPageChange,
  pageSize,
  pageSizes,
  onPageSizeChange,
  className,
  ...props
}: PaginationProps) {
  const sizeLabel = m.pagination_page_size();
  return (
    <nav
      data-slot="pagination"
      aria-label={m.pagination_label()}
      className={cn(
        'mt-4 flex flex-wrap items-center justify-end gap-x-4 gap-y-2 text-sm text-accent',
        className,
      )}
      {...props}
    >
      <div className="flex items-center gap-2">
        <span aria-hidden="true">{sizeLabel}</span>
        <Select
          value={String(pageSize)}
          onValueChange={(v: string | null) => v && onPageSizeChange(Number(v))}
          items={pageSizes.map((n) => ({ value: String(n), label: String(n) }))}
        >
          <SelectTrigger size="sm" aria-label={sizeLabel} className="w-20 tabular-nums">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {pageSizes.map((n) => (
              <SelectItem key={n} value={String(n)} className="tabular-nums">
                {n}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <span aria-live="polite" className="tabular-nums">
        {total === 0 ? m.pagination_range_empty() : m.pagination_range({ first, last, total })}
      </span>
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
