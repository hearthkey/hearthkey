import { Suspense, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Badge, Button, Spinner, Tabs, TabsList, TabsPanel, TabsTab } from '@/components/primitive';
import { ConfirmDialog, PageHeader } from '@/components/platform';
import {
  adminMembershipsQueryOptions,
  groupBySlug,
  groupListQueryOptions,
  groupMemberPageQueryOptions,
  groupQueryOptions,
  identityPageQueryOptions,
  meQueryOptions,
  membershipPageQueryOptions,
  organizationKey,
  permissionsQueryOptions,
  rolePageQueryOptions,
  rolesQueryOptions,
  statusQueryOptions,
  userCountQueryOptions,
  userPageQueryOptions,
} from '@/lib/api';
import type { UserStatus } from '@/lib/api';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { cursorParam, ensurePage, storedPageSize, textParam } from '@/lib/pagination';
import { can } from '@/lib/can';
import { getSession, useSession } from '@/lib/session';
import { m } from '@/paraglide/messages';
import {
  joinOrganization,
  guardrailPageQueryOptions,
  licenseBannerQueryOptions,
  organizationPermissionsQueryOptions,
  organizationPolicyQueryOptions,
  organizationProjectPageQueryOptions,
  organizationQueryOptions,
  organizationsKey,
} from '@/ee/api';
import type { Organization } from '@/ee/api';
import { LicenseNotice } from '@/ee/components/LicenseNotice';
import { organizationAbility, orgRoleName } from '@/ee/lib/organization';
import { openTabOf, shownTabs } from './-components/tabs';
import { AccessTab, accessKinds } from './-components/AccessTab';
import { GroupsTab } from './-components/GroupsTab';
import { IdentitiesTab } from './-components/IdentitiesTab';
import { PeopleTab } from './-components/PeopleTab';
import { PolicyTab } from './-components/PolicyTab';
import { ProjectsTab } from './-components/ProjectsTab';
import { RolesTab } from './-components/RolesTab';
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
    status: userStatuses.find((s) => s === search.status),
    group: textParam(search.group),
    kind: accessKinds.find((k) => k === search.kind),
    role: textParam(search.role),
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({
    tab: search.tab,
    search: search.search,
    cursor: search.cursor,
    status: search.status,
    group: search.group,
    kind: search.kind,
    role: search.role,
  }),
  loader: async ({ context, params, deps, location }) => {
    const [organization, permissions, , me] = await Promise.all([
      context.queryClient.ensureQueryData(organizationQueryOptions(params.org)),
      context.queryClient.ensureQueryData(organizationPermissionsQueryOptions(params.org)),
      context.queryClient.ensureQueryData(statusQueryOptions),
      context.queryClient.ensureQueryData(meQueryOptions),
      // Garnish: the banner, read from the list. A failure leaves no banner.
      context.queryClient.prefetchQuery(licenseBannerQueryOptions),
    ]);
    // The open tab's table, as the address names it, so it paints at once.
    const shown = shownTabs(
      permissions.permissions,
      getSession()?.user.instanceRole === 'admin',
      organization.isMember,
      me.organizations.find((o) => o.id === organization.id),
    );
    const open = shown.find((t) => t.tab === openTabOf(shown, deps.tab));
    if (!open || open.needsJoin) return;
    const scope = { organization: organization.slug };
    const at = { search: deps.search ?? '', limit: storedPageSize(), cursor: deps.cursor ?? null };
    const page = (data: Promise<unknown>) => ensurePage(data, location, deps.cursor);
    switch (open.tab) {
      case 'projects':
        await page(
          context.queryClient.ensureQueryData(
            organizationProjectPageQueryOptions(organization.slug, at),
          ),
        );
        break;
      case 'people':
        await Promise.all([
          page(
            context.queryClient.ensureQueryData(
              userPageQueryOptions({ ...at, status: deps.status ?? '' }, scope),
            ),
          ),
          ...(['active', 'invited', 'disabled'] as const).map((status) =>
            context.queryClient.ensureQueryData(userCountQueryOptions(status, scope)),
          ),
        ]);
        break;
      case 'groups': {
        const groups = await context.queryClient.ensureQueryData(groupListQueryOptions(scope));
        const group = deps.group ? groupBySlug(groups, deps.group) : undefined;
        if (group) {
          await Promise.all([
            context.queryClient.ensureQueryData(groupQueryOptions(group.id, scope)),
            page(
              context.queryClient.ensureQueryData(groupMemberPageQueryOptions(group.id, at, scope)),
            ),
          ]);
        }
        break;
      }
      case 'access': {
        const [rules, roles] = await Promise.all([
          context.queryClient.ensureQueryData(permissionsQueryOptions(scope)),
          context.queryClient.ensureQueryData(rolesQueryOptions(scope)),
        ]);
        const kinds = (
          [
            ['users', 'user', 'member'],
            ['identities', 'identity', 'identity'],
            ['groups', 'group', 'groups'],
          ] as const
        ).filter(([, , subject]) => can(rules.permissions, subject, 'read'));
        const open = kinds.find(([tab]) => tab === deps.kind) ?? kinds[0];
        const role = roles.some((r) => r.slug === deps.role) ? (deps.role ?? '') : '';
        await Promise.all([
          open
            ? page(
                context.queryClient.ensureQueryData(
                  membershipPageQueryOptions(scope, open[1], { ...at, role }),
                ),
              )
            : null,
          ...kinds
            .filter(([, kind]) => kind !== 'identity')
            .map(([, kind]) =>
              context.queryClient.ensureQueryData(adminMembershipsQueryOptions(scope, kind)),
            ),
        ]);
        break;
      }
      case 'policy':
        await Promise.all([
          context.queryClient.ensureQueryData(organizationPolicyQueryOptions(organization.slug)),
          page(
            context.queryClient.ensureQueryData(
              guardrailPageQueryOptions(organization.slug, { ...at, search: '' }),
            ),
          ),
        ]);
        break;
      case 'roles':
        await Promise.all([
          context.queryClient.ensureQueryData(permissionsQueryOptions(scope)),
          page(context.queryClient.ensureQueryData(rolePageQueryOptions(scope, at))),
        ]);
        break;
      case 'identities':
        await page(context.queryClient.ensureQueryData(identityPageQueryOptions(at, scope)));
        break;
    }
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: OrganizationPage,
});

const userStatuses: UserStatus[] = ['active', 'invited', 'disabled'];

/** What a tab is called, and what it draws when it is open. */
interface TabSpec {
  label: () => string;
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
  const shown = shownTabs(
    permissions.permissions,
    isInstanceAdmin,
    organization.isMember,
    standing,
  );
  const openTab = openTabOf(shown, address.tab);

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

  const tabs: Partial<Record<OrgTab, TabSpec>> = {
    projects: {
      label: () => m.org_tab_projects(),
      render: () => (
        <ProjectsTab
          organization={organization}
          mayCreate={holds('project', 'create') || !!standing?.canCreateProjects}
          mayRemove={may('organization', 'edit')}
          address={tabAddress('projects')}
        />
      ),
    },
    people: {
      label: () => m.org_tab_people(),
      render: () => (
        <PeopleTab
          organization={organization}
          may={may}
          address={{
            ...tabAddress('people'),
            status: openTab === 'people' ? address.status : undefined,
            onStatus: (status) =>
              void navigate({
                search: (prev) => ({ ...prev, status, cursor: undefined }),
                replace: true,
              }),
          }}
        />
      ),
    },
    identities: {
      label: () => m.org_tab_identities(),
      render: () => (
        <IdentitiesTab
          organization={organization}
          standing={standing}
          may={may}
          address={tabAddress('identities')}
        />
      ),
    },
    groups: {
      label: () => m.org_tab_groups(),
      render: () => (
        <GroupsTab
          organization={organization}
          may={may}
          address={{
            ...tabAddress('groups'),
            group: openTab === 'groups' ? address.group : undefined,
            // Another group is a new entry, its members table from the start.
            onGroup: (group, replace = false) =>
              void navigate({ search: { tab: 'groups', group }, replace }),
          }}
        />
      ),
    },
    access: {
      label: () => m.org_tab_access(),
      render: () => (
        <AccessTab
          organization={organization}
          address={{
            ...tabAddress('access'),
            kind: openTab === 'access' ? address.kind : undefined,
            role: openTab === 'access' ? address.role : undefined,
            onRole: (role) =>
              void navigate({
                search: (prev) => ({ ...prev, role: role || undefined, cursor: undefined }),
                replace: true,
              }),
            // Another kind is a new entry, starting with nothing of the last one's.
            onKind: (kind) => void navigate({ search: { tab: 'access', kind } }),
          }}
        />
      ),
    },
    roles: {
      label: () => m.org_tab_roles(),
      render: () => <RolesTab organization={organization} address={tabAddress('roles')} />,
    },
    policy: {
      label: () => m.org_tab_policy(),
      render: () => (
        <PolicyTab
          organization={organization}
          mayEdit={holds('policy', 'edit')}
          isAdmin={organization.roles.includes('admin')}
          address={tabAddress('policy')}
        />
      ),
    },
    // Reserved for the audit log: shown only to someone who holds
    // `audit-logs: read`, which nobody can until the log exists.
    audit: {
      label: () => m.org_tab_audit(),
      render: () => <p className="text-sm text-accent">{m.org_audit_reserved()}</p>,
    },
    settings: {
      label: () => m.org_tab_settings(),
      render: () => (
        <SettingsTab
          organization={organization}
          mayDelete={may('organization', 'delete')}
          mayLeave={organization.isMember && !standing?.owner}
        />
      ),
    },
  };
  const visible = shown.filter((t) => tabs[t.tab]);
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
      {/* The licence is the instance's and its admins' concern, and this
          organization's admins': its members are not asked to act on it. */}
      {banner && (isInstanceAdmin || organization.roles.includes('admin')) ? (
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

      {visible.length === 0 ? (
        <p className="text-sm text-accent">{m.org_nothing_shown()}</p>
      ) : (
        <Tabs value={openTab} onValueChange={(value) => setTab(value as OrgTab)}>
          <TabsList>
            {visible.map((t) => (
              <TabsTab key={t.tab} value={t.tab}>
                {tabs[t.tab]!.label()}
              </TabsTab>
            ))}
          </TabsList>
          {visible.map((t) => (
            <TabsPanel key={t.tab} value={t.tab}>
              {t.tab !== openTab ? null : t.needsJoin ? (
                <JoinPanel organization={organization} />
              ) : (
                <Suspense fallback={<Spinner className="text-accent" />}>
                  {tabs[t.tab]!.render()}
                </Suspense>
              )}
            </TabsPanel>
          ))}
        </Tabs>
      )}
    </section>
  );
}

/** In place of a tab that needs a membership: why, and the way to one. */
function JoinPanel({ organization }: { organization: Organization }) {
  return (
    <div className="flex flex-col items-start gap-3 rounded-lg border border-dashed border-border p-6">
      <p className="max-w-2xl text-sm text-accent">{m.org_join_needed()}</p>
      <JoinButton organization={organization} />
    </div>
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
