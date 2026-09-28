import { useMemo } from 'react';
import type { ReactElement, ReactNode } from 'react';
import { createFileRoute, Link } from '@tanstack/react-router';
import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import {
  BellIcon,
  FolderIcon,
  IdCardIcon,
  KeyRoundIcon,
  LayoutGridIcon,
  PlusIcon,
  ServerCogIcon,
  ShieldCheckIcon,
  TerminalIcon,
  UserRoundIcon,
  UserRoundPlusIcon,
  UsersRoundIcon,
  ZapIcon,
} from 'lucide-react';
import { Button } from '@/components/primitive';
import { CopyBox, PageHeader, ProjectCard, StatTile } from '@/components/platform';
import {
  accountQueryOptions,
  identityPageQueryOptions,
  instanceSettingsQueryOptions,
  projectsQueryOptions,
  statusQueryOptions,
  userCountQueryOptions,
} from '@/lib/api';
import type { Account } from '@/lib/api';
import { durationLeft } from '@/lib/format';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { chooseProject, projectHome } from '@/lib/project';
import { roleName } from '@/lib/roles';
import { getSession, useSession, userLabel } from '@/lib/session';
import type { SessionUser } from '@/lib/session';
import { m } from '@/paraglide/messages';

/** How many project cards the home page shows before "View all". */
const cardLimit = 6;

// The signed-in home: what this person can reach, the few things that want
// their attention, and the ways into the work they most often start. The
// project list is the page; every other read is garnish, prefetched with its
// failure swallowed and read with `useQuery`, so a read that fails leaves a
// dash rather than taking the page down. Counts are read from a list's
// `totalCount` with one row asked for, never by fetching a whole list.

/** How many identities the caller can see: one row asked for, the total read. */
const identityCountQueryOptions = identityPageQueryOptions({ search: '', limit: 1, cursor: null });

export const Route = createFileRoute('/')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => {
    const admin = getSession()?.user.instanceRole === 'admin';
    const garnish = (p: Promise<unknown>) => p.catch(() => null);
    return Promise.all([
      context.queryClient.ensureQueryData(projectsQueryOptions),
      garnish(context.queryClient.ensureQueryData(accountQueryOptions)),
      garnish(context.queryClient.ensureQueryData(identityCountQueryOptions)),
      ...(admin
        ? [
            ...(['active', 'invited', 'disabled'] as const).map((status) =>
              garnish(context.queryClient.ensureQueryData(userCountQueryOptions(status))),
            ),
            garnish(context.queryClient.ensureQueryData(instanceSettingsQueryOptions)),
          ]
        : []),
    ]);
  },
  component: HomePage,
});

const crumbs: Crumb[] = [{ label: m.home_crumb() }];

function HomePage() {
  const session = useSession();
  useHeader(crumbs);
  if (!session) return null;
  const user = session.user;
  return (
    <section className="space-y-6">
      <PageHeader
        title={
          <Rich
            text={m.home_title({ name: userLabel(user) })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.home_intro()}
      />
      <Stats user={user} />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="min-w-0 space-y-6 lg:col-span-2">
          <Attention user={user} />
          <Projects user={user} />
        </div>
        <aside className="min-w-0 space-y-6">
          <QuickLinks user={user} />
          <CliCard />
        </aside>
      </div>
    </section>
  );
}

function hasSecondStep(account: Account) {
  return account.user.mfa.totp || account.user.mfa.passkeys > 0;
}

function Stats({ user }: { user: SessionUser }) {
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const account = useQuery(accountQueryOptions).data;
  const identities = useQuery(identityCountQueryOptions).data?.totalCount;
  const isAdmin = user.instanceRole === 'admin';
  const active = useQuery({ ...userCountQueryOptions('active'), enabled: isAdmin }).data;
  const invited = useQuery({ ...userCountQueryOptions('invited'), enabled: isAdmin }).data;
  const disabled = useQuery({ ...userCountQueryOptions('disabled'), enabled: isAdmin }).data;

  const environments = projects.reduce((n, p) => n + p.environments.length, 0);
  const secured = account ? hasSecondStep(account) : undefined;
  const dash = m.common_dash();

  return (
    <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
      <StatTile
        render={<Link to="/projects" />}
        icon={<FolderIcon />}
        label={m.home_stat_projects()}
        value={projects.length}
        detail={m.home_stat_projects_detail({ count: environments })}
      />
      <StatTile
        render={<Link to="/identities" />}
        icon={<IdCardIcon />}
        label={m.home_stat_identities()}
        value={identities ?? dash}
      />
      <StatTile
        render={<Link to="/account" hash="security" />}
        icon={<ShieldCheckIcon />}
        label={m.home_stat_mfa()}
        tone={secured === false ? 'warning' : 'default'}
        value={
          secured === undefined ? dash : secured ? m.home_stat_mfa_on() : m.home_stat_mfa_off()
        }
        detail={account ? mfaDetail(account) : undefined}
      />
      {isAdmin ? (
        <StatTile
          render={<Link to="/admin/users" />}
          icon={<UserRoundIcon />}
          label={m.home_stat_people()}
          value={active ?? dash}
          detail={
            invited !== undefined && disabled !== undefined
              ? m.home_stat_people_detail({ invited, disabled })
              : undefined
          }
        />
      ) : (
        <StatTile
          render={<Link to="/account" hash="access" />}
          icon={<UsersRoundIcon />}
          label={m.home_stat_groups()}
          value={account ? account.groups.length : dash}
          detail={
            account
              ? m.home_stat_groups_detail({
                  count: projects.filter((p) => p.viaGroups.length > 0).length,
                })
              : undefined
          }
        />
      )}
    </div>
  );
}

function mfaDetail(account: Account) {
  const { totp, passkeys } = account.user.mfa;
  if (totp && passkeys > 0) return m.home_stat_mfa_both({ count: passkeys });
  if (totp) return m.home_stat_mfa_totp();
  if (passkeys > 0) return m.home_stat_mfa_passkeys({ count: passkeys });
  return m.home_stat_mfa_none();
}

/** Whether a temporary grant has time left: a function of its own, since a
 * component's body may not call `Date.now`. */
function stillRunning(iso: string) {
  return new Date(iso).getTime() > Date.now();
}

interface Notice {
  key: string;
  text: ReactNode;
  link: ReactNode;
}

/** The few things worth doing something about, or nothing at all. */
function Attention({ user }: { user: SessionUser }) {
  const account = useQuery(accountQueryOptions).data;
  const isAdmin = user.instanceRole === 'admin';
  const settings = useQuery({ ...instanceSettingsQueryOptions, enabled: isAdmin }).data;
  const invited = useQuery({ ...userCountQueryOptions('invited'), enabled: isAdmin }).data ?? 0;

  const notices: Notice[] = [];
  if (account && !hasSecondStep(account)) {
    notices.push({
      key: 'mfa',
      text: m.home_attention_mfa(),
      link: (
        <Link to="/account" hash="security">
          {m.home_attention_mfa_action()}
        </Link>
      ),
    });
  }
  for (const project of account?.projects ?? []) {
    for (const role of project.roles) {
      if (!role.temporaryAccessEndTime || !stillRunning(role.temporaryAccessEndTime)) continue;
      notices.push({
        key: `temp-${project.id}-${role.role}`,
        text: (
          <Rich
            text={m.home_attention_temporary({
              role: roleName(role.role),
              project: project.name,
              left: durationLeft(role.temporaryAccessEndTime),
            })}
            tags={{ project: (s) => <bdi>{s}</bdi> }}
          />
        ),
        link: <Link {...projectHome(project)}>{m.home_attention_temporary_action()}</Link>,
      });
    }
  }
  if (isAdmin && settings && settings.usersWithoutMfa > 0) {
    notices.push({
      key: 'users-mfa',
      text: m.home_attention_users_mfa({ count: settings.usersWithoutMfa }),
      link: <Link to="/admin/users">{m.home_attention_review_users()}</Link>,
    });
  }
  if (isAdmin && invited > 0) {
    notices.push({
      key: 'invited',
      text: m.home_attention_invited({ count: invited }),
      link: <Link to="/admin/users">{m.home_attention_review_users()}</Link>,
    });
  }

  if (notices.length === 0) return null;
  return (
    <Panel title={m.home_attention_title()} icon={<BellIcon />}>
      <ul className="divide-y divide-border">
        {notices.map((n) => (
          <li key={n.key} className="flex flex-wrap items-center gap-x-4 gap-y-1 px-4 py-3 text-sm">
            <span className="min-w-0 flex-1">{n.text}</span>
            <span className="font-medium text-foreground underline-offset-4 [&>a]:hover:underline">
              {n.link}
            </span>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

function Projects({ user }: { user: SessionUser }) {
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  // The project last opened comes first: it is most likely the next one.
  const ordered = useMemo(() => {
    const last = chooseProject(projects);
    return last ? [last, ...projects.filter((p) => p !== last)] : projects;
  }, [projects]);
  const shown = ordered.slice(0, cardLimit);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="text-base font-semibold tracking-tight">{m.home_projects_title()}</h2>
        {projects.length > cardLimit ? (
          <Link to="/projects" className="text-sm text-accent hover:text-foreground">
            {m.home_projects_all({ count: projects.length })}
          </Link>
        ) : null}
        {user.canCreateProjects ? (
          <Button
            variant="primary"
            size="sm"
            className="ms-auto"
            render={<Link to="/projects" search={{ new: true }} />}
          >
            <PlusIcon />
            {m.shell_project_new()}
          </Button>
        ) : null}
      </div>
      {projects.length === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-lg border border-dashed border-border py-12 text-center">
          <p className="text-[15px] font-medium">{m.projects_empty_title()}</p>
          <p className="max-w-sm text-sm text-accent">
            {user.canCreateProjects
              ? m.projects_empty_can_create()
              : m.projects_empty_cannot_create()}
          </p>
        </div>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2">
          {shown.map((project) => (
            <ProjectCard key={project.id} project={project} />
          ))}
        </div>
      )}
    </div>
  );
}

function QuickLinks({ user }: { user: SessionUser }) {
  const { data: projects } = useSuspenseQuery(projectsQueryOptions);
  const last = chooseProject(projects);
  const isAdmin = user.instanceRole === 'admin';
  return (
    <Panel title={m.home_links_title()} icon={<ZapIcon />}>
      <ul className="p-2">
        {last ? (
          <QuickLink
            icon={<KeyRoundIcon />}
            render={<Link {...projectHome(last)} />}
            label={
              <Rich
                text={m.home_links_open_project({ name: last.name })}
                tags={{ name: (s) => <bdi>{s}</bdi> }}
              />
            }
          />
        ) : null}
        {user.canCreateProjects ? (
          <QuickLink
            icon={<PlusIcon />}
            render={<Link to="/projects" search={{ new: true }} />}
            label={m.shell_project_new()}
          />
        ) : null}
        <QuickLink
          icon={<IdCardIcon />}
          render={<Link to="/identities" />}
          label={m.home_links_identities()}
        />
        <QuickLink
          icon={<ShieldCheckIcon />}
          render={<Link to="/account" hash="security" />}
          label={m.home_links_security()}
        />
        {isAdmin ? (
          <>
            <QuickLink
              icon={<UserRoundPlusIcon />}
              render={<Link to="/admin/users" />}
              label={m.home_links_invite()}
            />
            <QuickLink
              icon={<UsersRoundIcon />}
              render={<Link to="/admin/groups" />}
              label={m.shell_nav_groups()}
            />
            <QuickLink
              icon={<LayoutGridIcon />}
              render={<Link to="/admin/projects" />}
              label={m.shell_nav_all_projects()}
            />
            <QuickLink
              icon={<ServerCogIcon />}
              render={<Link to="/admin/settings" />}
              label={m.shell_nav_instance_settings()}
            />
          </>
        ) : null}
      </ul>
    </Panel>
  );
}

function QuickLink({
  icon,
  label,
  render,
}: {
  icon: ReactNode;
  label: ReactNode;
  render: ReactElement;
}) {
  return (
    <li>
      <Button variant="ghost" className="w-full justify-start" render={render}>
        {icon}
        <span className="truncate">{label}</span>
      </Button>
    </li>
  );
}

/** Signing the CLI in from a terminal, the other half of `/cli-login`. */
function CliCard() {
  const status = useQuery(statusQueryOptions).data;
  const command = status?.publicUrl ? `hk login --server ${status.publicUrl}` : 'hk login';
  return (
    <Panel title={m.home_cli_title()} icon={<TerminalIcon />}>
      <div className="space-y-3 p-4">
        <p className="text-sm text-accent">{m.home_cli_intro()}</p>
        <CopyBox label={m.home_cli_command()} value={command} />
      </div>
    </Panel>
  );
}

function Panel({
  title,
  icon,
  children,
}: {
  title: ReactNode;
  icon: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="rounded-lg border border-border bg-container">
      <h2 className="flex items-center gap-2 border-b border-border px-4 py-3 text-base font-semibold tracking-tight [&_svg]:size-4 [&_svg]:text-accent">
        {icon}
        {title}
      </h2>
      {children}
    </section>
  );
}
