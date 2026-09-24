import { Fragment, useState } from 'react';
import type { ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import {
  ChevronsUpDownIcon,
  FolderIcon,
  GaugeIcon,
  IdCardIcon,
  KeyRoundIcon,
  LayoutGridIcon,
  MenuIcon,
  ServerCogIcon,
  SettingsIcon,
  ShieldIcon,
  UserRoundIcon,
  UsersRoundIcon,
} from 'lucide-react';
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
  DropdownMenu,
  DropdownMenuTrigger,
  IconButton,
} from '@/components/primitive';
import { Ember } from '../Ember';
import { NavItem, NavSection, navItemVariants } from '../Nav';
import { cn } from '@/lib/cn';
import { permissionsQueryOptions, statusQueryOptions } from '@/lib/api';
import type { Project } from '@/lib/api';
import { can } from '@/lib/can';
import { useHeaderState } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { useProjectContext } from '@/lib/project';
import type { Session } from '@/lib/session';
import { m } from '@/paraglide/messages';
import { AccountMenu } from '../AccountMenu';
import { DevtoolsButtons, DevtoolsDrawer, StoriesLink } from '../Devtools';

/**
 * The application frame: a top bar with the path and the account, a left
 * navigation rail, and a content area that scrolls by itself.
 */
export function Shell({ session, children }: { session: Session; children: ReactNode }) {
  const [navOpen, setNavOpen] = useState(false);
  return (
    <div className="flex h-screen flex-col overflow-hidden bg-page">
      <TopBar session={session} onToggleNav={() => setNavOpen((o) => !o)} />
      <div className="flex min-h-0 flex-1">
        <Sidebar session={session} open={navOpen} onClose={() => setNavOpen(false)} />
        <main className="min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
          <div className="mx-auto w-full max-w-8xl px-4 py-5 sm:px-6 lg:px-8">{children}</div>
        </main>
      </div>
      <DevtoolsDrawer />
    </div>
  );
}

function TopBar({ session, onToggleNav }: { session: Session; onToggleNav: () => void }) {
  const { crumbs, actions } = useHeaderState();
  return (
    <header className="flex h-12 shrink-0 items-center gap-3 border-b border-border bg-container px-3">
      <IconButton
        variant="ghost-muted"
        size="sm"
        aria-label={m.shell_toggle_navigation()}
        onClick={onToggleNav}
        className="md:hidden"
      >
        <MenuIcon />
      </IconButton>
      <Link
        to="/"
        className="flex items-center gap-2 pe-2 font-semibold tracking-tight"
        aria-label={m.shell_home()}
      >
        <Ember />
        <span className="hidden sm:inline">Hearthkey</span>
      </Link>
      <Breadcrumb className="min-w-0">
        <BreadcrumbList>
          {crumbs.map((c, i) => (
            <Fragment key={i}>
              <BreadcrumbSeparator />
              <BreadcrumbItem>
                <CrumbContent crumb={c} isLast={i === crumbs.length - 1} />
              </BreadcrumbItem>
            </Fragment>
          ))}
        </BreadcrumbList>
      </Breadcrumb>
      <div className="ms-auto flex items-center gap-2">
        {actions}
        <AccountMenu session={session} />
      </div>
    </header>
  );
}

/**
 * A crumb with a menu is that menu's trigger; the rest are what they have
 * always been, a link back or plain text.
 */
function CrumbContent({ crumb, isLast }: { crumb: Crumb; isLast: boolean }) {
  if (crumb.menu) {
    return (
      <DropdownMenu>
        <DropdownMenuTrigger className="flex min-w-0 cursor-pointer items-center gap-1.5 rounded px-1 py-0.5 text-foreground outline-0 transition-colors hover:bg-foreground/5 focus-visible:ring-2 focus-visible:ring-ring/50">
          {crumb.label}
          <ChevronsUpDownIcon className="size-3.5 shrink-0 text-accent" />
        </DropdownMenuTrigger>
        {crumb.menu}
      </DropdownMenu>
    );
  }
  if (crumb.onSelect)
    return <BreadcrumbLink onClick={crumb.onSelect}>{crumb.label}</BreadcrumbLink>;
  if (isLast) return <BreadcrumbPage>{crumb.label}</BreadcrumbPage>;
  return <span className="truncate px-1">{crumb.label}</span>;
}

function Sidebar({
  session,
  open,
  onClose,
}: {
  session: Session;
  open: boolean;
  onClose: () => void;
}) {
  const status = useQuery(statusQueryOptions);
  const { project } = useProjectContext();
  return (
    <>
      {open ? (
        <div
          className="fixed inset-0 z-10 bg-black/30 md:hidden"
          onClick={onClose}
          aria-hidden="true"
        />
      ) : null}
      <aside
        className={cn(
          'fixed inset-y-0 start-0 z-20 mt-12 flex w-56 shrink-0 flex-col overflow-y-auto border-e border-border bg-container transition-transform md:static md:mt-0 md:translate-x-0 md:rtl:translate-x-0',
          // The slide is a transform, which has no logical form: the closed
          // position is off the start edge, whichever edge that is.
          open ? 'translate-x-0' : '-translate-x-full rtl:translate-x-full',
        )}
      >
        <nav aria-label={m.shell_sections()} className="flex-1 space-y-4 p-3">
          {project ? <ProjectSection project={project} onNavigate={onClose} /> : null}
          <NavSection heading={m.shell_section_instance()}>
            <NavItem
              render={
                <Link to="/projects" activeOptions={{ exact: true }} onClick={onClose}>
                  <FolderIcon />
                  {m.shell_nav_projects()}
                </Link>
              }
            />
            <NavItem
              render={
                <Link to="/identities" onClick={onClose}>
                  <IdCardIcon />
                  {m.shell_nav_identities()}
                </Link>
              }
            />
          </NavSection>
          {session.user.instanceRole === 'admin' ? (
            <NavSection heading={m.shell_section_administration()}>
              <NavItem
                render={
                  <Link to="/admin/users" onClick={onClose}>
                    <UserRoundIcon />
                    {m.shell_nav_users()}
                  </Link>
                }
              />
              <NavItem
                render={
                  <Link to="/admin/groups" onClick={onClose}>
                    <UsersRoundIcon />
                    {m.shell_nav_groups()}
                  </Link>
                }
              />
              <NavItem
                render={
                  <Link to="/admin/projects" onClick={onClose}>
                    <LayoutGridIcon />
                    {m.shell_nav_all_projects()}
                  </Link>
                }
              />
              <NavItem
                render={
                  <Link to="/admin/settings" onClick={onClose}>
                    <ServerCogIcon />
                    {m.shell_nav_instance_settings()}
                  </Link>
                }
              />
            </NavSection>
          ) : null}
        </nav>
        {import.meta.env.DEV ? (
          <div className="border-t border-border p-3">
            <div className="px-2.5 pb-1 text-[11px] font-medium tracking-wide text-accent">
              {m.shell_development()}
            </div>
            <DevtoolsButtons
              className={navItemVariants()}
              activeClassName={navItemVariants({ isActive: true })}
            />
            <StoriesLink className={navItemVariants()} />
          </div>
        ) : null}
        <div className="border-t border-border px-4 py-3 text-xs text-accent">
          {status.data ? (
            <span className="inline-flex items-center gap-2">
              <span
                className={cn(
                  'inline-block size-1.5 rounded-full',
                  status.data.database === 'ok' ? 'bg-success' : 'bg-danger',
                )}
              />
              {m.shell_server_version({ version: status.data.version })}
            </span>
          ) : (
            <span className="inline-flex items-center gap-2">
              <span className="inline-block size-1.5 rounded-full bg-muted" />
              {m.shell_server_unreachable()}
            </span>
          )}
        </div>
      </aside>
    </>
  );
}

/**
 * The project's own five pages, under its name. On a page outside any project
 * this is the project last opened, so going back is one click. Pages the
 * caller cannot reach are left out once their permissions are known; the
 * server refuses them either way.
 */
function ProjectSection({ project, onNavigate }: { project: Project; onNavigate: () => void }) {
  const permissions = useQuery(permissionsQueryOptions(project.slug)).data?.permissions;
  const allowed = (subject: string, action: string) =>
    !permissions || can(permissions, subject, action);
  const params = { project: project.slug };
  const env = project.environments[0];
  return (
    <NavSection heading={<bdi>{project.name}</bdi>}>
      {env ? (
        <NavItem
          render={
            <Link
              to="/projects/$project/secrets/$env/$"
              params={{ ...params, env: env.slug, _splat: '' }}
              onClick={onNavigate}
            >
              <KeyRoundIcon />
              {m.shell_nav_secrets()}
            </Link>
          }
        />
      ) : null}
      <NavItem
        render={
          <Link to="/projects/$project/overview" params={params} onClick={onNavigate}>
            <GaugeIcon />
            {m.shell_nav_overview()}
          </Link>
        }
      />
      {allowed('member', 'read') ? (
        <NavItem
          render={
            <Link to="/projects/$project/access" params={params} onClick={onNavigate}>
              <UsersRoundIcon />
              {m.shell_nav_access()}
            </Link>
          }
        />
      ) : null}
      {allowed('role', 'read') ? (
        <NavItem
          render={
            <Link to="/projects/$project/roles" params={params} onClick={onNavigate}>
              <ShieldIcon />
              {m.shell_nav_roles()}
            </Link>
          }
        />
      ) : null}
      {allowed('project', 'edit') ? (
        <NavItem
          render={
            <Link to="/projects/$project/settings" params={params} onClick={onNavigate}>
              <SettingsIcon />
              {m.shell_nav_settings()}
            </Link>
          }
        />
      ) : null}
    </NavSection>
  );
}
