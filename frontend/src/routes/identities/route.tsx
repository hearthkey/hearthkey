import { createFileRoute } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { IdentityAdmin, PageHeader } from '@/components/platform';
import { accountQueryOptions, identityPageQueryOptions, meQueryOptions } from '@/lib/api';
import type { Account, Me, OrganizationRef } from '@/lib/api';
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
      context.queryClient.prefetchQuery(accountQueryOptions),
    ]);
    return page;
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: IdentitiesPage,
});

const crumbs: Crumb[] = [{ label: m.identities_title() }];

/**
 * Where the caller may make an identity, or undefined to leave it to the
 * server's default. `/auth/me`'s `canCreateIdentities` counts the instance and
 * every organization alike, so an instance-level person whose only grant is
 * an organization's would be offered a create the instance refuses: the
 * instance is offered only on `/account`'s own answer (or to an instance
 * admin), and each organization on its standing. A person an organization
 * owns makes theirs there, the server's default.
 */
function identityOwners(me: Me | undefined, account: Account | undefined) {
  if (!me) return [];
  if (me.organization) return me.canCreateIdentities ? undefined : [];
  const organizations: OrganizationRef[] = me.organizations
    .filter((o) => o.canCreateIdentities)
    .map(({ id, slug, name }) => ({ id, slug, name }));
  // Without the account, the instance is assumed only when no organization
  // explains the grant.
  const atInstance =
    me.instanceRole === 'admin' ||
    (account
      ? account.user.canCreateIdentities
      : me.canCreateIdentities && organizations.length === 0);
  return [...(atInstance ? [null] : []), ...organizations];
}

/** The identities the caller manages: the shared identities table, at instance scope. */
function IdentitiesPage() {
  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  // Creating one needs `identity: create`, which the server resolves; until
  // it has said so the button is left out rather than offered and refused.
  const owners = identityOwners(useQuery(meQueryOptions).data, useQuery(accountQueryOptions).data);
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
        mayCreate={owners === undefined || owners.length > 0}
        owners={owners}
      />
    </section>
  );
}
