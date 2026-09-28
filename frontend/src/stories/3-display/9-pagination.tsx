import { useState } from 'react';
import { Pagination } from '@/components/primitive';
import { pageOf, pageSizes } from '@/lib/pagination';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Pagination',
  description:
    'The row under a paged table: rows per page, the rows showing, and previous and next buttons, which mirror in RTL. Always drawn, one page and no rows included. usePagination (src/lib/pagination.ts) gives it its props; here the size is local to the story rather than the stored choice.',
};

const rows = Array.from({ length: 132 }, (_, i) => i);

export default function PaginationStory() {
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(25);
  return (
    <>
      <Example label="132 rows">
        <Pagination
          {...pageOf(rows, page, size)}
          onPageChange={setPage}
          pageSize={size}
          pageSizes={pageSizes}
          onPageSizeChange={(n) => {
            setSize(n);
            setPage(1);
          }}
          className="max-w-2xl"
        />
      </Example>
      <Example label="One page, and no rows">
        <div className="max-w-2xl space-y-4">
          <Pagination
            {...pageOf(rows.slice(0, 8), 1, 50)}
            onPageChange={() => {}}
            pageSize={50}
            pageSizes={pageSizes}
            onPageSizeChange={() => {}}
          />
          <Pagination
            {...pageOf([], 1, 50)}
            onPageChange={() => {}}
            pageSize={50}
            pageSizes={pageSizes}
            onPageSizeChange={() => {}}
          />
        </div>
      </Example>
    </>
  );
}
