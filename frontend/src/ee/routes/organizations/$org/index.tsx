import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Badge, Button, Spinner, Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { ConfirmDialog, PageHeader } from '@/components/platform';
import { meQueryOptions, statusQueryOptions, organizationKey } from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { cursorParam, textParam } from '@/lib/pagination';
import { useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';
import {
  joinOrganization,
  licenseBannerQueryOptions,
  organizationPermissionsQueryOptions,
  organizationQueryOptions,
  organizationsKey,
} from '@/ee/api';
import type { Organization } from '@/ee/api';
import { LicenseNotice } from '@/ee/components/LicenseNotice';
import { organizationAbility, orgRoleName } from '@/ee/lib/organization';
import { ProjectsTab } from './-components/ProjectsTab';
import { SettingsTab } from './-components/SettingsTab';
import type { OrgPageAddress, OrgTab } from './-components/address';
import { orgTabs } from './-components/address';

/**
 * One organization, a tab per thing it holds, each shown to whoever may read
 * it. The open tab and its table are the address (`?tab=`, then the tab's
 * own `search`, `cursor` and filters), so a reload, a link and the role
 * editor's way back land where they were. An instance admin manages its
 * people, identities and groups, and sees its projects, without joining it;
 * its access, roles and policy need a membership, which Join gives them.
 */
export const Route = createFileRoute('/admin/(ee)/organizations/$org/')({
  validateSearch: (search: Record<string, unknown>): OrgPageAddress => ({
    tab: orgTabs.find((t) => t === search.tab),
    search: textParam(search.search),
    cursor: cursorParam(search.cursor),
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: async ({ context, params }) => {
    await Promise.all([
      context.queryClient.ensureQueryData(organizationQueryOptions(params.org)),
      context.queryClient.ensureQueryData(organizationPermissionsQueryOptions(params.org)),
      context.queryClient.ensureQueryData(statusQueryOptions),
      context.queryClient.ensureQueryData(meQueryOptions),
      // Garnish: the banner, read from the list. A failure leaves no banner.
      context.queryClient.prefetchQuery(licenseBannerQueryOptions),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: OrganizationPage,
});

interface TabSpec {
  tab: OrgTab;
  label: () => string;
  /** Whether the caller sees it at all. */
  shown: boolean;
  /** Shown, but its contents need a membership the caller does not hold. */
  needsJoin?: boolean;
  render: () => ReactNode;
}

function OrganizationPage() {
  const { org: ref } = Route.useParams();
  const address = Route.useSearch();
  const navigate = Route.useNavigate();
  const { data: organization } = useSuspenseQuery(organizationQueryOptions(ref));
  const { data: permissions } = useSuspenseQuery(organizationPermissionsQueryOptions(ref));
  const me = useQuery(meQueryOptions).data;
  const banner = useQuery(licenseBannerQueryOptions).data;
  const isInstanceAdmin = useSession()?.user.instanceRole === 'admin';
  const { may, holds } = organizationAbility(permissions.permissions, isInstanceAdmin);
  const standing = me?.organizations.find((o) => o.id === organization.id);

  const tabAddress = (tab: OrgTab) =>
    tab === openTab
      ? {
          search: address.search,
          cursor: address.cursor,
          onSearch: (text: string | undefined) =>
            void navigate({
              search: (prev) => ({ ...prev, search: text, cursor: undefined }),
              replace: true,
            }),
          onCursor: (cursor: string | undefined, replace: boolean) =>
            void navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
        }
      : { onSearch: () => {}, onCursor: () => {} };

  const tabs: TabSpec[] = [
    {
      tab: 'projects',
      label: () => m.org_tab_projects(),
      shown: may('organization', 'read'),
      render: () => (
        <ProjectsTab
          organization={organization}
          mayCreate={holds('project', 'create') || !!standing?.canCreateProjects}
          mayRemove={may('organization', 'edit')}
          address={tabAddress('projects')}
        />
      ),
    },
    {
      tab: 'settings',
      label: () => m.org_tab_settings(),
      shown: may('organization', 'edit'),
      render: () => (
        <SettingsTab
          organization={organization}
          mayDelete={may('organization', 'delete')}
          mayLeave={organization.isMember && !standing?.owner}
        />
      ),
    },
  ];
  const shown = tabs.filter((t) => t.shown);
  const openTab: OrgTab | undefined =
    address.tab && shown.some((t) => t.tab === address.tab) ? address.tab : shown[0]?.tab;
  const setTab = (next: OrgTab) =>
    void navigate({ search: { tab: next === shown[0]?.tab ? undefined : next } });

  const crumbs: Crumb[] = useMemo(
    () => [
      {
        label: m.orgs_title(),
        onSelect: () => void navigate({ to: '/admin/organizations' }),
      },
      { label: <bdi>{organization.name}</bdi> },
    ],
    [navigate, organization.name],
  );
  useHeader(crumbs);

  return (
    <section className="space-y-4">
      <PageHeader
        title={<bdi>{organization.name}</bdi>}
        description={organization.description || undefined}
      >
        <span dir="ltr" className="font-mono text-[13px] text-accent">
          {organization.slug}
        </span>
        {organization.roles.map((role) => (
          <Badge key={role} variant={role === 'admin' ? 'default' : 'outline'}>
            {orgRoleName(role)}
          </Badge>
        ))}
        {isInstanceAdmin && !organization.isMember ? (
          <JoinButton organization={organization} />
        ) : null}
      </PageHeader>
      {banner ? (
        <LicenseNotice
          license={banner}
          action={
            isInstanceAdmin ? (
              <Link to="/admin/license" className="font-medium underline">
                {m.license_notice_open()}
              </Link>
            ) : null
          }
        />
      ) : null}

      {shown.length === 0 ? (
        <p className="text-sm text-accent">{m.org_nothing_shown()}</p>
      ) : (
        <Tabs value={openTab} onValueChange={(value) => setTab(value as OrgTab)}>
          <TabsList>
            {shown.map((t) => (
              <TabsTab key={t.tab} value={t.tab}>
                {t.label()}
              </TabsTab>
            ))}
          </TabsList>
          {shown.map((t) => (
            <TabsPanel key={t.tab} value={t.tab}>
              {t.tab === openTab ? t.render() : null}
            </TabsPanel>
          ))}
        </Tabs>
      )}
    </section>
  );
}

/**
 * An instance admin takes the organization's admin role, which is recorded,
 * to manage its access, roles and policy. No project roles come with it, so
 * it opens none of its projects.
 */
function JoinButton({ organization }: { organization: Organization }) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [isOpen, setIsOpen] = useState(false);
  const join = useMutation({
    mutationFn: () => joinOrganization(organization.slug),
    onSuccess: async () => {
      setIsOpen(false);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: organizationKey(organization.slug) }),
        queryClient.invalidateQueries({ queryKey: organizationsKey }),
        queryClient.invalidateQueries({ queryKey: meQueryOptions.queryKey }),
      ]);
      void navigate({ to: '.', replace: true });
    },
  });
  return (
    <>
      <Button size="sm" onClick={() => setIsOpen(true)}>
        {m.orgs_join()}
      </Button>
      <ConfirmDialog
        isOpen={isOpen}
        onOpenChange={setIsOpen}
        onConfirm={() => join.mutate()}
        title={
          <Rich
            text={m.orgs_join_title({ name: organization.name })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.orgs_join_description()}
        confirmLabel={m.orgs_join()}
        variant="primary"
        isPending={join.isPending}
        error={join.error}
      />
    </>
  );
}
