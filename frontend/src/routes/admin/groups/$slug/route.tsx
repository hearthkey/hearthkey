import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { GroupDetail } from '@/components/platform';
import {
  groupBySlug,
  groupMemberPageQueryOptions,
  groupQueryOptions,
  groupsQueryOptions,
} from '@/lib/api';
import { ensurePage, pagedSearch, storedPageSize } from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';

export const Route = createFileRoute('/admin/groups/$slug')({
  // The members table's page and search text are the address.
  validateSearch: (search: Record<string, unknown>): PagedSearch => pagedSearch(search),
  loaderDeps: ({ search }) => ({ search: search.search, cursor: search.cursor }),
  loader: async ({ context, params, deps, location }) => {
    const groups = await context.queryClient.ensureQueryData(groupsQueryOptions);
    const ref = groupBySlug(groups, params.slug);
    // Nothing here resolves the slug through the server: `GET /groups` already
    // named every one the caller may manage, so a slug missing from it never
    // exists (or existed and was deleted since), and the list is where to look.
    if (!ref) throw redirect({ to: '/admin/groups' });
    await Promise.all([
      context.queryClient.ensureQueryData(groupQueryOptions(ref.id)),
      ensurePage(
        context.queryClient.ensureQueryData(
          groupMemberPageQueryOptions(ref.id, {
            search: deps.search ?? '',
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: GroupDetailRoute,
});

function GroupDetailRoute() {
  const { slug } = Route.useParams();
  const { data: groups } = useSuspenseQuery(groupsQueryOptions);
  const address = Route.useSearch();
  const moveTo = Route.useNavigate();
  const navigate = useNavigate();
  const ref = groupBySlug(groups, slug);
  // The loader already sent an unknown slug back to the list; this only
  // covers the render between a delete succeeding and that navigation landing.
  if (!ref) return null;
  return (
    <GroupDetail
      id={ref.id}
      address={{
        search: address.search,
        cursor: address.cursor,
        onSearch: (text) =>
          void moveTo({
            search: (prev) => ({ ...prev, search: text, cursor: undefined }),
            replace: true,
          }),
        onCursor: (cursor, replace) =>
          void moveTo({ search: (prev) => ({ ...prev, cursor }), replace }),
      }}
      onRenamed={(next) =>
        void navigate({ to: '/admin/groups/$slug', params: { slug: next }, replace: true })
      }
      onDeleted={() => void navigate({ to: '/admin/groups' })}
    />
  );
}
