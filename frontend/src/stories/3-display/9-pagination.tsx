import { useState } from 'react';
import { Pagination } from '@/components/primitive';
import { pageControl, pageSizes } from '@/lib/pagination';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Pagination',
  description:
    'The row under a paged table: rows per page, the rows showing, and previous and next buttons, which mirror in RTL. Always drawn, one page and no rows included. usePagination (src/lib/pagination.ts) gives it its props from the server’s page (its offset, totalCount, nextCursor and prevCursor), and a table’s page is its address; here a list of 132 rows stands in for the server, and the size and the page are local to the story rather than the stored choice and the address.',
};

const total = 132;

/** What a server would answer for the page starting at `offset`: its rows, and cursors either side. */
function servedPage(offset: number, size: number) {
  const rows = Math.max(0, Math.min(size, total - offset));
  return {
    rows,
    info: {
      offset,
      totalCount: total,
      nextCursor: offset + rows < total ? `after-${offset + rows}` : null,
      prevCursor: offset > 0 ? `before-${offset}` : null,
    },
  };
}

const empty = { offset: 0, nextCursor: null, prevCursor: null };

export default function PaginationStory() {
  const [size, setSize] = useState(25);
  const [offset, setOffset] = useState(0);
  const served = servedPage(offset, size);
  return (
    <>
      <Example label="132 rows">
        <Pagination
          {...pageControl(size, served.info, served.rows)}
          pageSizes={pageSizes}
          onNext={() => setOffset(offset + size)}
          onPrevious={() => setOffset(Math.max(0, offset - size))}
          onPageSizeChange={(n) => {
            setSize(n);
            setOffset(0);
          }}
          className="max-w-2xl"
        />
      </Example>
      <Example label="One page, and no rows">
        <div className="max-w-2xl space-y-4">
          <Pagination
            {...pageControl(50, { ...empty, totalCount: 8 }, 8)}
            pageSizes={pageSizes}
            onNext={() => {}}
            onPrevious={() => {}}
            onPageSizeChange={() => {}}
          />
          <Pagination
            {...pageControl(50, { ...empty, totalCount: 0 }, 0)}
            pageSizes={pageSizes}
            onNext={() => {}}
            onPrevious={() => {}}
            onPageSizeChange={() => {}}
          />
        </div>
      </Example>
    </>
  );
}
