import { useState } from 'react';
import { Pagination } from '@/components/primitive';
import { pageOf } from '@/lib/pagination';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Pagination',
  description:
    'The row under a paged table: the rows showing and previous and next buttons, which mirror in RTL. Renders nothing when everything fits on one page. usePagination (src/lib/pagination.ts) gives it its props.',
};

const rows = Array.from({ length: 132 }, (_, i) => i);

export default function PaginationStory() {
  const [page, setPage] = useState(1);
  return (
    <>
      <Example label="132 rows, 25 a page">
        <Pagination {...pageOf(rows, page)} onPageChange={setPage} className="max-w-xl" />
      </Example>
      <Example label="One page: nothing is drawn">
        <Pagination {...pageOf(rows.slice(0, 8), 1)} onPageChange={() => {}} />
      </Example>
    </>
  );
}
