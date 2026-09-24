import { Fragment, useMemo, useState } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { CheckIcon, ChevronRightIcon, EyeOffIcon, FolderIcon, PlusIcon } from 'lucide-react';
import {
  Button,
  Icon,
  IconButton,
  Label,
  Spinner,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { KeyName, PageHeader } from '@/components/platform';
import { overviewQueryOptions, permissionsQueryOptions } from '@/lib/api';
import type { Overview, OverviewFolder, OverviewKey } from '@/lib/api';
import { can } from '@/lib/can';
import type { Rule } from '@/lib/can';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { m } from '@/paraglide/messages';

/** A folder path from the address; omitted (so a plain link here needs no search) below the root. */
const folderPath = (raw: unknown): string | undefined =>
  typeof raw === 'string' && raw.startsWith('/') && raw !== '/' ? raw : undefined;

export const Route = createFileRoute('/projects/$project/overview')({
  // The folder being compared. A query parameter, as the API itself takes it
  // (`secrets:overview?path=`), rather than a route segment: this page is not
  // owned by one environment the way the secrets browser's splat is. Optional,
  // so every existing link to this page (the nav, `projectHome`) needs no
  // change: the root folder is what they mean.
  validateSearch: (search: Record<string, unknown>): { path?: string } => ({
    path: folderPath(search.path),
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({ path: search.path ?? '/' }),
  loader: ({ context, params, deps }) =>
    context.queryClient.ensureQueryData(overviewQueryOptions(params.project, deps.path)),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: OverviewPage,
});

const differs = (values: Array<boolean | number | null>) => new Set(values).size > 1;

const crumbs: Crumb[] = [{ label: m.shell_nav_overview() }];

function OverviewPage() {
  const { project } = Route.useParams();
  const path = Route.useSearch({ select: (s) => s.path ?? '/' });
  const { data } = useSuspenseQuery(overviewQueryOptions(project, path));
  // The caller's own rules, loaded by the project layout: they decide whether
  // a missing key's control is offered here. The server decides what is
  // actually allowed, on the page this leads to.
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(project));
  const [onlyDifferences, setOnlyDifferences] = useState(true);

  const segments = useMemo(() => (path === '/' ? [] : path.slice(1).split('/')), [path]);
  const folders = useMemo(
    () =>
      onlyDifferences ? data.folders.filter((f) => differs(Object.values(f.counts))) : data.folders,
    [data.folders, onlyDifferences],
  );
  const keys = useMemo(
    () =>
      onlyDifferences ? data.keys.filter((k) => differs(Object.values(k.present))) : data.keys,
    [data.keys, onlyDifferences],
  );

  useHeader(crumbs);

  return (
    <section className="space-y-4">
      <PageHeader title={m.overview_title()} description={m.overview_intro()}>
        <Switch
          id="overview-only-differences"
          checked={onlyDifferences}
          onCheckedChange={setOnlyDifferences}
        />
        <Label htmlFor="overview-only-differences" className="font-normal text-accent">
          {m.overview_only_differences()}
        </Label>
      </PageHeader>

      <FolderPath path={path} segments={segments} />

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.overview_column_key()}</TableHead>
            {data.environments.map((e) => (
              <TableHead key={e.slug} className="text-center">
                <span className="inline-flex items-center gap-1.5">
                  <bdi className="truncate">{e.name}</bdi>
                  {e.access ? null : (
                    <>
                      <Icon
                        icon={EyeOffIcon}
                        aria-hidden
                        className="size-3.5 shrink-0 text-muted"
                      />
                      <span className="sr-only">
                        {m.overview_env_no_access({ environment: e.name })}
                      </span>
                    </>
                  )}
                </span>
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {folders.length === 0 && keys.length === 0 ? (
            <TableEmpty colSpan={data.environments.length + 1}>
              {data.folders.length === 0 && data.keys.length === 0
                ? m.overview_empty()
                : m.overview_empty_filtered()}
            </TableEmpty>
          ) : (
            <>
              {folders.map((folder) => (
                <FolderRow
                  key={folder.name}
                  folder={folder}
                  environments={data.environments}
                  path={path}
                />
              ))}
              {keys.map((keyRow) => (
                <KeyRow
                  key={keyRow.key}
                  keyRow={keyRow}
                  environments={data.environments}
                  project={project}
                  path={path}
                  permissions={permissions.permissions}
                />
              ))}
            </>
          )}
        </TableBody>
      </Table>
    </section>
  );
}

/**
 * Where the grid is looking, as a run of folder names: the API's own
 * `?path=`, not a route segment (see the route comment above). Every segment
 * but the last leads back up; the last is where the caller already is.
 */
function FolderPath({ path, segments }: { path: string; segments: string[] }) {
  const navigate = useNavigate({ from: Route.fullPath });
  const go = (next: string) => navigate({ search: { path: next === '/' ? undefined : next } });
  const linkClassName =
    'cursor-pointer rounded px-1 py-0.5 outline-0 transition-colors hover:bg-foreground/5 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50';
  const currentClassName = 'truncate rounded px-1 py-0.5 font-medium text-foreground';
  return (
    <nav
      aria-label={m.overview_path_label()}
      className="flex flex-wrap items-center text-sm text-accent"
    >
      {path === '/' ? (
        <bdi dir="ltr" aria-current="page" className={currentClassName}>
          {'/'}
        </bdi>
      ) : (
        <button type="button" onClick={() => go('/')} className={linkClassName}>
          <bdi dir="ltr">{'/'}</bdi>
        </button>
      )}
      {segments.map((segment, i) => {
        const isLast = i === segments.length - 1;
        const target = '/' + segments.slice(0, i + 1).join('/');
        return (
          <Fragment key={target}>
            <Icon
              icon={ChevronRightIcon}
              mirrors
              aria-hidden
              className="mx-0.5 size-3 text-border"
            />
            {isLast ? (
              <bdi dir="ltr" aria-current="page" className={currentClassName}>
                {segment}
              </bdi>
            ) : (
              <button type="button" onClick={() => go(target)} className={linkClassName}>
                <bdi dir="ltr">{segment}</bdi>
              </button>
            )}
          </Fragment>
        );
      })}
    </nav>
  );
}

function FolderRow({
  folder,
  environments,
  path,
}: {
  folder: OverviewFolder;
  environments: Overview['environments'];
  path: string;
}) {
  const navigate = useNavigate({ from: Route.fullPath });
  const target = path === '/' ? `/${folder.name}` : `${path}/${folder.name}`;
  return (
    <TableRow onClick={() => navigate({ search: { path: target } })}>
      <TableCell>
        <button
          type="button"
          onClick={() => navigate({ search: { path: target } })}
          className="inline-flex cursor-pointer items-center gap-2 rounded py-0.5 text-start font-medium outline-0 focus-visible:ring-2 focus-visible:ring-ring/50"
        >
          <Icon icon={FolderIcon} aria-hidden className="size-4 shrink-0 text-primary" />
          <bdi className="truncate">{folder.name}</bdi>
        </button>
      </TableCell>
      {environments.map((e) => (
        <TableCell key={e.slug} className="text-center text-label tabular-nums">
          {folder.counts[e.slug] === null ? (
            <span className="text-sm text-accent">{m.overview_no_access()}</span>
          ) : (
            folder.counts[e.slug]
          )}
        </TableCell>
      ))}
    </TableRow>
  );
}

function KeyRow({
  keyRow,
  environments,
  project,
  path,
  permissions,
}: {
  keyRow: OverviewKey;
  environments: Overview['environments'];
  project: string;
  path: string;
  permissions: Rule[];
}) {
  return (
    <TableRow>
      <TableCell>
        <KeyName name={keyRow.key} />
      </TableCell>
      {environments.map((e) => (
        <TableCell key={e.slug} className="text-center">
          <PresenceControl
            present={keyRow.present[e.slug]}
            project={project}
            env={e}
            path={path}
            secretKey={keyRow.key}
            mayCreate={can(permissions, 'secrets', 'create', {
              environment: e.slug,
              secretPath: path,
            })}
          />
        </TableCell>
      ))}
    </TableRow>
  );
}

/**
 * One cell of a key row: present opens it, missing offers to add it (unless
 * the caller has no `create` rule here, when it is just a word), and no
 * access is text alone, on purpose, so it is never mistaken for missing.
 */
function PresenceControl({
  present,
  project,
  env,
  path,
  secretKey,
  mayCreate,
}: {
  present: boolean | null;
  project: string;
  env: Overview['environments'][number];
  path: string;
  secretKey: string;
  mayCreate: boolean;
}) {
  if (present === null) {
    return <span className="text-sm text-accent">{m.overview_no_access()}</span>;
  }
  const splat = path === '/' ? '' : path.slice(1);
  const to = '/projects/$project/secrets/$env/$' as const;
  const params = { project, env: env.slug, _splat: splat };
  const search = { key: secretKey };
  if (present) {
    return (
      <IconButton
        variant="ghost"
        size="sm"
        aria-label={m.overview_open_key({ key: secretKey, environment: env.name })}
        render={<Link to={to} params={params} search={search} />}
      >
        <Icon icon={CheckIcon} className="text-success" />
      </IconButton>
    );
  }
  if (!mayCreate) {
    return <span className="text-sm text-accent">{m.overview_missing()}</span>;
  }
  return (
    <Button
      variant="ghost"
      size="sm"
      aria-label={m.overview_add_key({ key: secretKey, environment: env.name })}
      render={<Link to={to} params={params} search={search} />}
    >
      <PlusIcon />
      {m.overview_missing()}
    </Button>
  );
}
