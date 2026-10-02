import { useState } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { MoreHorizontalIcon, PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  IconButton,
  Input,
  Pagination,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog, PageHeader } from '@/components/platform';
import { meQueryOptions, statusQueryOptions } from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import {
  ensurePage,
  pagedSearch,
  storedPageSize,
  usePagination,
  useSearchBox,
} from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { getSession, useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';
import {
  joinOrganization,
  organizationPageQueryOptions,
  organizationsKey,
  purgeOrganization,
  restoreOrganization,
} from '@/ee/api';
import type { Organization } from '@/ee/api';
import { LicenseNotice, NeedsLicense } from '@/ee/components/LicenseNotice';
import { orgRoleName, useLicensedGrowth } from '@/ee/lib/organization';
import { CreateOrganizationDialog } from './-components/CreateOrganizationDialog';

interface OrganizationsSearch extends PagedSearch {
  /** Opens the New organization dialog on arrival. */
  new?: boolean;
}

/**
 * Administration › Organizations: the ones the caller holds a membership in,
 * or for an instance admin every one on the instance, deleted ones too, with
 * who administers each. The licence banner rides on the same answer.
 */
export const Route = createFileRoute('/admin/(ee)/organizations/')({
  validateSearch: (search: Record<string, unknown>): OrganizationsSearch => ({
    ...pagedSearch(search),
    new: search.new === true || search.new === 'true' ? true : undefined,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({ search: search.search, cursor: search.cursor }),
  loader: ({ context, deps, location }) =>
    Promise.all([
      ensurePage(
        context.queryClient.ensureQueryData(
          organizationPageQueryOptions({
            search: deps.search ?? '',
            all: isInstanceAdmin(),
            limit: storedPageSize(),
            cursor: deps.cursor ?? null,
          }),
        ),
        location,
        deps.cursor,
      ),
      context.queryClient.ensureQueryData(statusQueryOptions),
      context.queryClient.ensureQueryData(meQueryOptions),
    ]),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: OrganizationsPage,
});

/** Read in the loader, after `requireSession` has settled who is signed in. */
const isInstanceAdmin = () => getSession()?.user.instanceRole === 'admin';

const crumbs: Crumb[] = [{ label: m.orgs_title() }];

function OrganizationsPage() {
  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  const queryClient = useQueryClient();
  const all = useSession()?.user.instanceRole === 'admin';
  const growth = useLicensedGrowth();
  const me = useQuery(meQueryOptions).data;
  const typed = address.search ?? '';
  const [search, setSearch] = useSearchBox(address.search, (text) =>
    navigate({ search: (prev) => ({ ...prev, search: text, cursor: undefined }), replace: true }),
  );
  const { data: page, pagination } = usePagination(
    {
      filters: { search: typed, all },
      cursor: address.cursor,
      setCursor: (cursor, replace) =>
        navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
    },
    organizationPageQueryOptions,
    (d) => d.items.length,
  );
  useHeader(crumbs);

  // An instance admin may always create one where the licence allows; anyone
  // else only with the privilege, which the server resolves.
  const mayCreate = all || !!me?.canCreateOrganizations;
  const setCreating = (open: boolean) =>
    void navigate({ search: (prev) => ({ ...prev, new: open ? true : undefined }), replace: true });

  return (
    <section className="space-y-4">
      <PageHeader title={m.orgs_title()} description={m.orgs_intro()} />
      {/* For whoever can act on it: an instance admin, or an organization's admin. */}
      {all || me?.organizations.some((o) => o.roles.includes('admin')) ? (
        <LicenseNotice
          license={page.license}
          action={
            all ? (
              <Link to="/admin/license" className="font-medium underline">
                {m.license_notice_open()}
              </Link>
            ) : null
          }
        />
      ) : null}
      <div className="flex flex-wrap items-center gap-3">
        <Input
          type="search"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder={m.orgs_search()}
          aria-label={m.orgs_search()}
          className="max-w-56"
        />
        {mayCreate ? (
          <div className="ms-auto flex items-center gap-3">
            {!growth ? <NeedsLicense /> : null}
            <Button variant="primary" isDisabled={!growth} onClick={() => setCreating(true)}>
              <PlusIcon />
              {m.orgs_new()}
            </Button>
          </div>
        ) : null}
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.orgs_column_name()}</TableHead>
            <TableHead>{m.orgs_column_your_role()}</TableHead>
            <TableHead>{m.orgs_column_projects()}</TableHead>
            <TableHead>{m.orgs_column_people()}</TableHead>
            <TableHead>{m.orgs_column_identities()}</TableHead>
            <TableHead>{m.orgs_column_groups()}</TableHead>
            {all ? <TableHead>{m.orgs_column_admins()}</TableHead> : null}
            {all ? <TableHead variant="action" /> : null}
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={all ? 8 : 6}>
              {typed !== ''
                ? m.orgs_empty_filtered()
                : all
                  ? m.orgs_empty()
                  : m.orgs_empty_member()}
            </TableEmpty>
          ) : (
            page.items.map((o) => <OrganizationRow key={o.id} organization={o} isAdmin={all} />)
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      {mayCreate && growth ? (
        <CreateOrganizationDialog
          isOpen={!!address.new}
          onOpenChange={setCreating}
          onCreated={async (created) => {
            await queryClient.invalidateQueries({ queryKey: organizationsKey });
            await queryClient.invalidateQueries({ queryKey: meQueryOptions.queryKey });
            void navigate({
              to: '/admin/organizations/$org',
              params: { org: created.slug },
            });
          }}
        />
      ) : null}
    </section>
  );
}

function OrganizationRow({
  organization: o,
  isAdmin,
}: {
  organization: Organization;
  isAdmin: boolean;
}) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [confirm, setConfirm] = useState<null | 'join' | 'restore' | 'purge'>(null);
  const done = async () => {
    setConfirm(null);
    await queryClient.invalidateQueries({ queryKey: organizationsKey });
  };
  const join = useMutation({
    mutationFn: () => joinOrganization(o.slug),
    onSuccess: async () => {
      await done();
      void navigate({ to: '/admin/organizations/$org', params: { org: o.slug } });
    },
  });
  const restore = useMutation({ mutationFn: () => restoreOrganization(o.id), onSuccess: done });
  const purge = useMutation({ mutationFn: () => purgeOrganization(o.id, o.slug), onSuccess: done });
  const deleted = o.deletedAt !== null;

  return (
    <TableRow>
      <TableCell className="font-medium">
        <span className="inline-flex flex-wrap items-center gap-2">
          {deleted ? (
            <bdi className="text-accent line-through">{o.name}</bdi>
          ) : (
            <Link
              to="/admin/organizations/$org"
              params={{ org: o.slug }}
              className="hover:underline"
            >
              <bdi>{o.name}</bdi>
            </Link>
          )}
          <span dir="ltr" className="font-mono text-[13px] font-normal text-accent">
            {o.slug}
          </span>
          {deleted ? <Badge variant="shaded">{m.orgs_deleted()}</Badge> : null}
        </span>
      </TableCell>
      <TableCell>
        {o.roles.length > 0 ? (
          <span className="inline-flex flex-wrap gap-1">
            {o.roles.map((role) => (
              <Badge key={role} variant={role === 'admin' ? 'default' : 'outline'}>
                {orgRoleName(role)}
              </Badge>
            ))}
          </span>
        ) : (
          <span className="text-muted">{m.orgs_not_a_member()}</span>
        )}
      </TableCell>
      <TableCell className="tabular-nums">{o.counts.projects}</TableCell>
      <TableCell className="tabular-nums">{o.counts.users}</TableCell>
      <TableCell className="tabular-nums">{o.counts.identities}</TableCell>
      <TableCell className="tabular-nums">{o.counts.groups}</TableCell>
      {isAdmin ? (
        <TableCell className="text-accent">
          {(o.admins ?? []).length > 0 ? (
            <bdi>{(o.admins ?? []).map((a) => a.name || a.email).join(', ')}</bdi>
          ) : (
            <span className="text-muted">{m.common_dash()}</span>
          )}
        </TableCell>
      ) : null}
      {isAdmin ? (
        <TableCell variant="action">
          {deleted || !o.isMember ? (
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <IconButton
                    variant="ghost-muted"
                    size="sm"
                    aria-label={m.orgs_row_menu({ name: o.name })}
                    tooltip={m.common_actions()}
                  />
                }
              >
                <MoreHorizontalIcon />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {deleted ? (
                  <>
                    <DropdownMenuItem onClick={() => setConfirm('restore')}>
                      {m.orgs_restore()}
                    </DropdownMenuItem>
                    <DropdownMenuItem variant="danger" onClick={() => setConfirm('purge')}>
                      {m.orgs_purge()}
                    </DropdownMenuItem>
                  </>
                ) : (
                  <DropdownMenuItem onClick={() => setConfirm('join')}>
                    {m.orgs_join()}
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : null}
          <ConfirmDialog
            isOpen={confirm === 'join'}
            onOpenChange={(open) => !open && setConfirm(null)}
            onConfirm={() => join.mutate()}
            title={
              <Rich
                text={m.orgs_join_title({ name: o.name })}
                tags={{ name: (s) => <bdi>{s}</bdi> }}
              />
            }
            description={m.orgs_join_description()}
            confirmLabel={m.orgs_join()}
            variant="primary"
            isPending={join.isPending}
            error={join.error}
          />
          <ConfirmDialog
            isOpen={confirm === 'restore'}
            onOpenChange={(open) => !open && setConfirm(null)}
            onConfirm={() => restore.mutate()}
            title={
              <Rich
                text={m.orgs_restore_title({ name: o.name })}
                tags={{ name: (s) => <bdi>{s}</bdi> }}
              />
            }
            description={m.orgs_restore_description()}
            confirmLabel={m.orgs_restore()}
            variant="primary"
            isPending={restore.isPending}
            error={restore.error}
          />
          <ConfirmDialog
            isOpen={confirm === 'purge'}
            onOpenChange={(open) => !open && setConfirm(null)}
            onConfirm={() => purge.mutate()}
            title={
              <Rich
                text={m.orgs_purge_title({ name: o.name })}
                tags={{ name: (s) => <bdi>{s}</bdi> }}
              />
            }
            description={m.orgs_purge_description()}
            confirmLabel={m.orgs_purge()}
            confirmationValue={o.slug}
            isPending={purge.isPending}
            error={purge.error}
          />
        </TableCell>
      ) : null}
    </TableRow>
  );
}
