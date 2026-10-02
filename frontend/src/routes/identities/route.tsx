import { createFileRoute } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { IdentityAdmin, PageHeader } from '@/components/platform';
import { identityPageQueryOptions, meQueryOptions } from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { ensurePage, pagedSearch, storedPageSize } from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/identities')({
  // The table's page and search text are the address.
  validateSearch: (search: Record<string, unknown>): PagedSearch => pagedSearch(search),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({ search: search.search, cursor: search.cursor }),
  // The page the address names, at the size this browser last chose, so it paints at once.
  // Beside it, garnish: whether this caller may create one at all.
  // A failed read of it leaves the button out; it never fails the page.
  loader: async ({ context, deps, location }) => {
    const [page] = await Promise.all([
      ensurePage(
        context.queryClient.ensureQueryData(
          identityPageQueryOptions({
            search: deps.search ?? '',
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
      context.queryClient.prefetchQuery(meQueryOptions),
    ]);
    return page;
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: IdentitiesPage,
});

const crumbs: Crumb[] = [{ label: m.identities_title() }];

/** The identities the caller manages: the shared identities table, at instance scope. */
function IdentitiesPage() {
  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  // Creating one needs `identity: create`, which the server resolves; until
  // it has said so the button is left out rather than offered and refused.
  const canCreate = useQuery(meQueryOptions).data?.canCreateIdentities ?? false;
  useHeader(crumbs);

  return (
    <section className="space-y-4">
      <PageHeader title={m.identities_title()} description={m.identities_intro()} />
      <IdentityAdmin
        address={{
          search: address.search,
          cursor: address.cursor,
          onSearch: (text) =>
            void navigate({
              search: (prev) => ({ ...prev, search: text, cursor: undefined }),
              replace: true,
            }),
          onCursor: (cursor, replace) =>
            void navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
        }}
        mayCreate={canCreate}
      />
    </section>
  );
}
