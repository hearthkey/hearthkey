import { useState } from 'react';
import { Pagination } from '@/components/primitive';
import { firstPage, nextPage, pageControl, pageSizes, previousPage } from '@/lib/pagination';
import type { PagingState } from '@/lib/pagination';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Pagination',
  description:
    'The row under a paged table: rows per page, the rows showing, and previous and next buttons, which mirror in RTL. Always drawn, one page and no rows included. usePagination (src/lib/pagination.ts) gives it its props from the server’s page (its nextCursor and totalCount) and the cursors visited; here a list of 132 rows stands in for the server, and the size is local to the story rather than the stored choice.',
};

const total = 132;

/** What a server would answer for the page `state` names: its rows, and a cursor when more follow. */
function servedPage(state: PagingState, size: number) {
  const start = state.index * size;
  const rows = Math.max(0, Math.min(size, total - start));
  return { rows, nextCursor: start + rows < total ? `after-${start + rows}` : null };
}

export default function PaginationStory() {
  const [size, setSize] = useState(25);
  const [state, setState] = useState(() => firstPage(''));
  const served = servedPage(state, size);
  return (
    <>
      <Example label="132 rows">
        <Pagination
          {...pageControl(
            state,
            size,
            { nextCursor: served.nextCursor, totalCount: total },
            served.rows,
          )}
          pageSizes={pageSizes}
          onPageChange={(page) =>
            setState(
              page > state.index + 1 && served.nextCursor
                ? nextPage(state, served.nextCursor)
                : previousPage(state),
            )
          }
          onPageSizeChange={(n) => {
            setSize(n);
            setState(firstPage(''));
          }}
          className="max-w-2xl"
        />
      </Example>
      <Example label="One page, and no rows">
        <div className="max-w-2xl space-y-4">
          <Pagination
            {...pageControl(firstPage(''), 50, { nextCursor: null, totalCount: 8 }, 8)}
            pageSizes={pageSizes}
            onPageChange={() => {}}
            onPageSizeChange={() => {}}
          />
          <Pagination
            {...pageControl(firstPage(''), 50, { nextCursor: null, totalCount: 0 }, 0)}
            pageSizes={pageSizes}
            onPageChange={() => {}}
            onPageSizeChange={() => {}}
          />
        </div>
      </Example>
    </>
  );
}
