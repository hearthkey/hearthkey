import { Fragment, useCallback, useEffect, useMemo, useState } from 'react';
import type { FormEvent, MouseEvent, ReactNode } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import {
  CheckIcon,
  ChevronRightIcon,
  CopyIcon,
  EllipsisIcon,
  EyeIcon,
  EyeOffIcon,
  FolderIcon,
  FolderInputIcon,
  FolderPlusIcon,
  PencilIcon,
  PlusIcon,
  ShieldIcon,
  Trash2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import {
  Badge,
  Button,
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
  CopyButton,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Icon,
  IconButton,
  Input,
  Pagination,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  Spinner,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog, FolderPath, KeyName, PageHeader, SecretField } from '@/components/platform';
import {
  childPath,
  createFolder,
  deleteFolder,
  deleteSecret,
  describeCode,
  describeError,
  flaggedWarnings,
  foldersKey,
  foldersQueryOptions,
  getSecretValue,
  isFolderPath,
  keyWildcard,
  maxKeyLength,
  moveSecrets,
  overviewKey,
  overviewKeyQueryOptions,
  overviewQueryOptions,
  parentPath,
  pathSplat,
  permissionsQueryOptions,
  projectQueryOptions,
  putSecret,
  rootPath,
  secretHistoryQueryOptions,
  secretsKey,
  secretsQueryOptions,
  splatPath,
  updateFolder,
} from '@/lib/api';
import type {
  Environment,
  ErrorBody,
  Folder,
  FoldersIn,
  OverviewEnvironment,
  OverviewFilters,
  OverviewFolder,
  Rule,
  Secret,
  SecretVersion,
  SecretsIn,
} from '@/lib/api';
import { can } from '@/lib/can';
import { cn } from '@/lib/cn';
import { fullTime, timeAgo } from '@/lib/format';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import {
  ensurePage,
  pagedSearch,
  storedPageSize,
  usePagination,
  useSearchBox,
} from '@/lib/pagination';
import type { PagedSearch } from '@/lib/pagination';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/**
 * What the address says about the page beyond the folder: the table's page
 * and search text (`cursor`, `search`, P2 §9), the environments shown and the
 * key whose panel is open.
 */
interface SecretsSearch extends PagedSearch {
  /**
   * The environments shown, by slug; absent means every one. Written only
   * when narrowed, so a plain link here (the nav, `projectHome`) needs none.
   */
  env?: string[];
  /** The key whose panel is open, with `keyEnv` the environment it is open in. */
  key?: string;
  keyEnv?: string;
}

const text = (raw: unknown) => (typeof raw === 'string' && raw !== '' ? raw : undefined);

/**
 * The environment filter as the address carries it. The router writes an
 * array as JSON; a single bare slug (typed by hand) is read as a list of one.
 * Slugs the project does not have are dropped where the page reads it, since
 * only the page knows the project's environments.
 */
function envList(raw: unknown): string[] | undefined {
  const list = Array.isArray(raw) ? raw : typeof raw === 'string' ? [raw] : [];
  const slugs = [...new Set(list.filter((s): s is string => typeof s === 'string' && s !== ''))];
  return slugs.length > 0 ? slugs : undefined;
}

/**
 * The environments the address narrows the columns to, in the project's
 * order, slugs it lacks dropped; empty is every one. The overview is asked
 * for exactly these, so the loader and the page name one query.
 */
const chosenEnvironments = (environments: Environment[], raw: string[] | undefined) =>
  environments.map((e) => e.slug).filter((slug) => (raw ?? []).includes(slug));

/** The page of one folder the address names. */
const overviewPage = (
  project: string,
  path: string,
  env: string[],
  at: { search?: string; cursor?: string },
) =>
  overviewQueryOptions(project, {
    path,
    search: at.search ?? '',
    env,
    limit: storedPageSize(),
    cursor: at.cursor ?? null,
  });

export const Route = createFileRoute('/projects/$project/secrets/$')({
  validateSearch: (search: Record<string, unknown>): SecretsSearch => {
    const key = text(search.key);
    return {
      ...pagedSearch(search),
      env: envList(search.env),
      key,
      keyEnv: key ? text(search.keyEnv) : undefined,
    };
  },
  beforeLoad: ({ location }) => requireSession(location.href),
  // Not the panel: opening or closing one loads nothing new.
  loaderDeps: ({ search }) => ({ env: search.env, search: search.search, cursor: search.cursor }),
  loader: async ({ context, params, deps, location }) => {
    const where = { project: params.project, path: splatPath(params._splat) };
    const project = await context.queryClient.ensureQueryData(projectQueryOptions(where.project));
    const env = chosenEnvironments(project.environments, deps.env);
    // The folder listing only adds how many folders each folder row holds:
    // asked for, never waited on.
    void context.queryClient.prefetchQuery(foldersQueryOptions(where));
    // Arriving on an address that names a key (a reload, a shared link), the
    // key is found wherever it falls. Not a dependency: opening a panel from
    // the table must not wait on this.
    const key = text((location.search as SecretsSearch).key);
    const page = await ensurePage(
      context.queryClient.ensureQueryData(overviewPage(where.project, where.path, env, deps)),
      location,
      deps.cursor,
    );
    if (key && !page.keys.some((row) => row.key === key)) {
      await context.queryClient
        .ensureQueryData(overviewKeyQueryOptions(where.project, where.path, key))
        .catch(() => null);
    }
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: SecretsPage,
});

/** Where the page is: a project and one folder of its tree. */
type Where = Required<FoldersIn>;

/** The side panel: a key being written, or one being looked at, always in one environment. */
type PanelState =
  null | { mode: 'new'; key?: string; env?: string } | { mode: 'edit'; key: string; env: string };

/** The one dialog that can be open over the table. */
type DialogState =
  | null
  | { kind: 'create-folder' }
  | { kind: 'rename-folder'; folder: FolderItem }
  | { kind: 'move-folder'; folder: FolderItem }
  | { kind: 'move-key'; key: string; env: string }
  | { kind: 'delete-key'; key: string; env: string };

/** A click on the row itself, never one that landed on a control inside it. */
const onRow = (open: () => void) => (e: MouseEvent) => {
  if (!(e.target as HTMLElement).closest('a,button')) open();
};

/**
 * A folder's row: the overview's (id, name, description, a count per
 * environment) with its path, and how many folders it holds once the folder
 * listing beside it has arrived (null until then, or if it cannot be read).
 */
interface FolderItem extends OverviewFolder {
  path: string;
  folderCount: number | null;
}

/** The keys directly in a folder row, across the environments the caller may describe. */
const secretCount = (folder: FolderItem) =>
  Object.values(folder.counts).reduce<number>((n, c) => n + (c ?? 0), 0);

function SecretsPage() {
  const params = Route.useParams();
  const search = Route.useSearch();
  const where: Where = useMemo(
    () => ({ project: params.project, path: splatPath(params._splat) }),
    [params.project, params._splat],
  );
  const { data: project } = useSuspenseQuery(projectQueryOptions(where.project));
  // The caller's own rules, loaded by the project layout. They decide which
  // controls are offered here; the server decides what is allowed.
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project));
  const rules = permissions.permissions;
  const chosen = useMemo(
    () => chosenEnvironments(project.environments, search.env),
    [project.environments, search.env],
  );

  // The filter belongs to the folder it was typed in (a folder link carries
  // only `env`). The server narrows the folder by it, so a match on a page not
  // fetched yet is never missed; what is typed reaches the address once it
  // has settled, and clearing it at once, replacing the entry.
  const navigate = Route.useNavigate();
  const [filter, setFilter] = useSearchBox(
    search.search,
    (next) =>
      navigate({
        search: (prev) => ({ ...prev, search: next, cursor: undefined }),
        replace: true,
      }),
    { scope: `${where.project}/${where.path}` },
  );
  const typed = search.search ?? '';

  // Folders then keys, one sequence the server cuts into pages: a folder never
  // sits on a later page than a key. A key is a row when an environment shown
  // holds it, which is the `env` the overview is asked for.
  const filters: OverviewFilters & { project: string } = {
    project: where.project,
    path: where.path,
    search: typed,
    env: chosen,
  };
  const { data: overview, pagination } = usePagination(
    {
      filters,
      cursor: search.cursor,
      setCursor: (cursor, replace) =>
        navigate({ search: (prev) => ({ ...prev, cursor }), replace }),
    },
    (params) =>
      overviewQueryOptions(params.project, {
        path: params.path,
        search: params.search,
        env: params.env,
        limit: params.limit,
        cursor: params.cursor,
      }),
    (d) => d.folders.length + d.keys.length,
  );
  // Garnish: how many folders each folder row holds.
  const folderList = useQuery(foldersQueryOptions(where)).data;

  // Every environment in the project's order, with whether the caller can see
  // into it; the filter picks some of them, and none picked means all.
  const environments = useMemo<OverviewEnvironment[]>(
    () =>
      project.environments.map((e) => ({
        slug: e.slug,
        name: e.name,
        access: overview.environments.find((o) => o.slug === e.slug)?.access ?? false,
      })),
    [project.environments, overview.environments],
  );
  const shown = useMemo(
    () =>
      chosen.length === 0 ? environments : environments.filter((e) => chosen.includes(e.slug)),
    [chosen, environments],
  );

  const mayCreateIn = useCallback(
    (env: string) => can(rules, 'secrets', 'create', { environment: env, secretPath: where.path }),
    [rules, where.path],
  );
  const creatable = environments.filter((e) => mayCreateIn(e.slug));
  const mayCreateFolder = can(rules, 'secret-folders', 'create', { secretPath: where.path });

  const folderRows: FolderItem[] = overview.folders.map((folder) => {
    const path = childPath(where.path, folder.name);
    const listed = folderList?.find((f) => f.id === folder.id || f.path === path);
    return { ...folder, path, folderCount: listed ? listed.folderCount : null };
  });
  const keyRows = overview.keys;

  // The panel is the address. `?key=` and `?keyEnv=` name the key it is
  // showing and where, so a reload, a shared link or the Back button all land
  // on what is on screen, and closing the panel takes them back out rather
  // than leaving a key that reopens itself. Every change goes through the
  // router (`replace`, so the panel and the filter do not fill the history),
  // and the panel keeps the table's page and search text as they are.
  const setOpenKey = useCallback(
    (key?: string, keyEnv?: string) =>
      void navigate({ search: (prev) => ({ ...prev, key, keyEnv }), replace: true }),
    [navigate],
  );
  const setChosen = useCallback(
    (next: string[]) => {
      const order = project.environments.map((e) => e.slug);
      const env = order.filter((slug) => next.includes(slug));
      // Every environment is the address saying nothing.
      const narrowed = env.length > 0 && env.length < order.length ? env : undefined;
      // A filter: the cursor was issued without it, so paging starts again.
      void navigate({
        search: (prev) => ({ ...prev, env: narrowed, cursor: undefined }),
        replace: true,
      });
    },
    [navigate, project.environments],
  );
  const [newPanelOpen, setNewPanelOpen] = useState(false);
  const addressed = project.environments.find((e) => e.slug === search.keyEnv);
  // The key the address names, from the page on screen when it is there, else
  // found on its own (another page, a filter that hides it, a reload): the
  // panel never depends on which page happens to be showing.
  const onPage = search.key ? overview.keys.find((k) => k.key === search.key) : undefined;
  const lookup = useQuery({
    ...overviewKeyQueryOptions(where.project, where.path, search.key ?? ''),
    enabled: !!search.key && !!addressed && !onPage,
  });
  const found = onPage ?? (lookup.isSuccess ? lookup.data : undefined);
  const settledKey = !!onPage || lookup.isSuccess || lookup.isError;
  const present =
    search.key && addressed && settledKey ? (found?.present[addressed.slug] ?? false) : undefined;
  const panel: PanelState =
    search.key && addressed && present !== undefined && present !== null
      ? present
        ? { mode: 'edit', key: search.key, env: addressed.slug }
        : // A key this environment lacks: the new-secret panel, prefilled
          // for that environment, and the address still names it.
          { mode: 'new', key: search.key, env: addressed.slug }
      : newPanelOpen
        ? { mode: 'new' }
        : null;
  const openNewPanel = useCallback(() => {
    setNewPanelOpen(true);
    setOpenKey(undefined, undefined);
  }, [setOpenKey]);
  const closePanel = useCallback(() => {
    setNewPanelOpen(false);
    setOpenKey(undefined, undefined);
  }, [setOpenKey]);
  const [dialog, setDialog] = useState<DialogState>(null);
  const [deleting, setDeleting] = useState<FolderItem | null>(null);
  const closeDialog = useCallback(() => setDialog(null), []);
  // The keys opened into a row per environment, by folder and key, so a key
  // of the same name in another folder does not open with it. Kept only here:
  // a revealed value goes when its row closes, and nothing brings it back.
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set());
  const expandedId = (key: string) => `${where.path}\n${key}`;
  const toggleExpanded = (key: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (!next.delete(expandedId(key))) next.add(expandedId(key));
      return next;
    });

  // The project's own crumb comes from the layout route; this page adds where
  // in the project it is.
  // A key's row, drawn here rather than as a component of its own because
  // every cell reads this page's rules, panel and environments.
  const keyRow = (row: (typeof keyRows)[number]) => {
    const isExpanded = expanded.has(expandedId(row.key));
    const detailsId = `key-details-${encodeURIComponent(row.key)}`;
    return (
      <Fragment key={row.key}>
        <TableRow onClick={onRow(() => toggleExpanded(row.key))}>
          <TableCell>
            <span className="flex items-center gap-1">
              <IconButton
                variant="ghost-muted"
                size="xs"
                aria-label={m.secrets_expand_key({ key: row.key })}
                tooltip={isExpanded ? m.common_collapse() : m.common_expand()}
                aria-expanded={isExpanded}
                aria-controls={isExpanded ? detailsId : undefined}
                onClick={() => toggleExpanded(row.key)}
              >
                <Icon
                  icon={ChevronRightIcon}
                  mirrors
                  className={cn('transition-transform', isExpanded && 'rotate-90')}
                />
              </IconButton>
              <CopyButton
                value={row.key}
                aria-label={m.secrets_copy_key({ key: row.key })}
                tooltip={m.secrets_copy_key_tooltip()}
              />
              <KeyName name={row.key} />
            </span>
          </TableCell>
          {shown.map((e) => (
            <TableCell key={e.slug} className="text-center">
              <span className="inline-flex items-center gap-0.5">
                <PresenceCell
                  present={row.present[e.slug] ?? null}
                  secretKey={row.key}
                  env={e}
                  mayCreate={mayCreateIn(e.slug)}
                  onOpen={() => setOpenKey(row.key, e.slug)}
                />
                {row.present[e.slug] &&
                can(rules, 'secrets', 'readValue', {
                  environment: e.slug,
                  secretPath: where.path,
                  secretName: row.key,
                }) ? (
                  <CopyValueButton
                    where={{ project: where.project, env: e.slug, path: where.path }}
                    secretKey={row.key}
                    env={e}
                  />
                ) : null}
              </span>
            </TableCell>
          ))}
          <TableCell variant="action" />
        </TableRow>
        {/* A table of its own in one cell spanning the row, with its own
            columns, so opening a key never shifts the columns above it. */}
        {isExpanded ? (
          <TableRow className="hover:bg-transparent">
            <TableCell
              colSpan={shown.length + 2}
              className="border-s border-s-primary bg-page py-1.5 ps-12"
            >
              <Table
                id={detailsId}
                aria-label={m.secrets_expand_key({ key: row.key })}
                containerClassName="rounded-none border-0 bg-transparent"
                className="[&_td]:py-2 [&_th]:h-8"
              >
                <TableHeader>
                  <TableRow>
                    <TableHead className="w-[30%]">{m.secrets_column_environment()}</TableHead>
                    <TableHead className="w-[70%]">{m.secrets_column_value()}</TableHead>
                    <TableHead variant="action">
                      <span className="sr-only">{m.secrets_column_actions()}</span>
                    </TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {shown.map((e) => (
                    <EnvironmentRow
                      key={e.slug}
                      where={{ project: where.project, env: e.slug, path: where.path }}
                      secretKey={row.key}
                      env={e}
                      present={row.present[e.slug] ?? null}
                      rules={rules}
                      mayCreate={mayCreateIn(e.slug)}
                      onOpen={() => setOpenKey(row.key, e.slug)}
                      onMove={() => setDialog({ kind: 'move-key', key: row.key, env: e.slug })}
                      onDelete={() => setDialog({ kind: 'delete-key', key: row.key, env: e.slug })}
                    />
                  ))}
                </TableBody>
              </Table>
            </TableCell>
          </TableRow>
        ) : null}
      </Fragment>
    );
  };

  const crumbs = useMemo(() => {
    const crumbs: Crumb[] = [{ label: m.secrets_title() }];
    if (where.path !== rootPath) {
      crumbs.push({ label: <bdi dir="ltr">{where.path}</bdi> });
    }
    return crumbs;
  }, [where]);
  useHeader(crumbs);

  // Across every page, not the one on screen.
  const summary = [
    overview.folderCount > 0 ? m.secrets_count_folders({ count: overview.folderCount }) : null,
    m.secrets_count({ count: overview.keyCount }),
  ]
    .filter(Boolean)
    .join(' · ');

  const envName = (slug: string) => environments.find((e) => e.slug === slug)?.name ?? slug;
  const defaultEnv = (shown.find((e) => mayCreateIn(e.slug)) ?? creatable[0])?.slug;

  return (
    <section className="space-y-4">
      <PageHeader title={m.secrets_title()} description={m.secrets_intro()} />

      <div className="flex flex-wrap items-center gap-3">
        <EnvironmentFilter environments={environments} value={chosen} onChange={setChosen} />
        <Input
          type="search"
          isMono
          dir="ltr"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder={m.secrets_filter_placeholder()}
          spellCheck={false}
          className="w-full sm:w-52"
        />
        <span className="flex flex-wrap items-center gap-3 sm:ms-auto">
          {mayCreateFolder ? (
            <Button onClick={() => setDialog({ kind: 'create-folder' })}>
              <FolderPlusIcon />
              {m.secrets_new_folder()}
            </Button>
          ) : null}
          {creatable.length > 0 ? (
            <Button variant="primary" onClick={openNewPanel}>
              <PlusIcon />
              {m.secrets_new()}
            </Button>
          ) : null}
        </span>
      </div>

      <FolderPath
        path={where.path}
        summary={summary}
        linkTo={(to) => (
          <Link
            to="/projects/$project/secrets/$"
            params={{ project: where.project, _splat: pathSplat(to) }}
            search={{ env: search.env }}
          />
        )}
      />

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.secrets_column_name()}</TableHead>
            {shown.map((e) => (
              <TableHead key={e.slug} size="min" className="text-center">
                <EnvironmentHeading env={e} />
              </TableHead>
            ))}
            <TableHead variant="action">
              <span className="sr-only">{m.secrets_column_actions()}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {folderRows.length === 0 && keyRows.length === 0 ? (
            <TableEmpty colSpan={shown.length + 2}>
              {typed === '' ? m.secrets_empty() : m.secrets_empty_filtered()}
            </TableEmpty>
          ) : null}
          {folderRows.map((folder) => (
            <FolderRow
              key={folder.id}
              project={where.project}
              folder={folder}
              shown={shown}
              envFilter={search.env}
              rules={rules}
              onRename={() => setDialog({ kind: 'rename-folder', folder })}
              onMove={() => setDialog({ kind: 'move-folder', folder })}
              onDelete={() => setDeleting(folder)}
            />
          ))}
          {keyRows.map(keyRow)}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      <Sheet open={panel !== null} onOpenChange={(o) => !o && closePanel()}>
        <SheetContent initialFocus="panel">
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'edit' ? <KeyName name={panel.key} /> : m.secrets_new()}
            </SheetTitle>
            {panel?.mode === 'edit' ? (
              <SheetDescription>
                <Rich
                  text={m.secrets_panel_environment({ environment: envName(panel.env) })}
                  tags={{ env: (s) => <bdi className="font-medium text-foreground">{s}</bdi> }}
                />
              </SheetDescription>
            ) : null}
          </SheetHeader>
          <SheetBody>
            {panel?.mode === 'new' ? (
              <SecretForm
                // A different key or environment is a different form, not an edit of this one.
                key={`${panel.key ?? ''}/${panel.env ?? ''}`}
                where={{ ...where, env: panel.env ?? defaultEnv ?? '' }}
                environments={creatable}
                initialKey={panel.key}
                onDone={closePanel}
              />
            ) : panel?.mode === 'edit' ? (
              <EditPanel
                key={`${panel.key}/${panel.env}`}
                where={{ ...where, env: panel.env }}
                secretKey={panel.key}
                envName={envName(panel.env)}
                onDone={closePanel}
              />
            ) : null}
          </SheetBody>
        </SheetContent>
      </Sheet>

      {dialog?.kind === 'create-folder' ? (
        <FolderDialog where={where} onDone={closeDialog} />
      ) : null}
      {dialog?.kind === 'rename-folder' ? (
        <FolderDialog where={where} folder={dialog.folder} onDone={closeDialog} />
      ) : null}
      {dialog?.kind === 'move-folder' ? (
        <MoveDialog where={where} folder={dialog.folder} onDone={closeDialog} />
      ) : null}
      {dialog?.kind === 'move-key' ? (
        <MoveDialog
          where={{ ...where, env: dialog.env }}
          secretKey={dialog.key}
          envName={envName(dialog.env)}
          onDone={closeDialog}
        />
      ) : null}
      {dialog?.kind === 'delete-key' ? (
        <DeleteSecretDialog
          where={{ ...where, env: dialog.env }}
          secretKey={dialog.key}
          isOpen
          onOpenChange={(open) => !open && closeDialog()}
          onDeleted={closeDialog}
        />
      ) : null}
      {deleting ? (
        <DeleteFolderDialog where={where} folder={deleting} onDone={() => setDeleting(null)} />
      ) : null}
    </section>
  );
}

/**
 * Which environments the table shows, in the project's order. Nothing chosen
 * in the address is every environment, drawn with every one ticked; the last
 * one ticked stays ticked, since a table of no environments shows nothing.
 */
function EnvironmentFilter({
  environments,
  value,
  onChange,
}: {
  environments: OverviewEnvironment[];
  value: string[];
  onChange: (value: string[]) => void;
}) {
  const all = environments.map((e) => e.slug);
  const picked = value.length > 0 ? value : all;
  const label = (slugs: string[]) =>
    slugs.length >= all.length
      ? m.secrets_env_filter_all()
      : slugs.length === 1
        ? (environments.find((e) => e.slug === slugs[0])?.name ?? slugs[0])
        : m.secrets_env_filter_count({ count: slugs.length });
  return (
    <Select
      multiple
      value={picked}
      onValueChange={(v: string[]) => {
        if (v.length > 0) onChange(v);
      }}
    >
      <SelectTrigger aria-label={m.secrets_env_filter_label()} className="w-full sm:w-64">
        <SelectValue>
          {(slugs: string[]) => <bdi className="truncate">{label(slugs)}</bdi>}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {environments.map((e) => (
          <SelectItem key={e.slug} value={e.slug}>
            <bdi>{e.name}</bdi>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/** A column's heading: the environment's name, marked when the caller cannot see into it. */
function EnvironmentHeading({ env }: { env: OverviewEnvironment }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <bdi className="truncate">{env.name}</bdi>
      {env.access ? null : (
        <>
          <Icon icon={EyeOffIcon} aria-hidden className="size-3.5 shrink-0 text-muted" />
          <span className="sr-only">{m.secrets_env_no_access({ environment: env.name })}</span>
        </>
      )}
    </span>
  );
}

/**
 * One key in one environment. Present opens it there; missing offers to add
 * it (unless the caller has no `create` rule there, when it is a word); no
 * access is words too, so it is never mistaken for missing. Each state reads
 * differently in text or icon and name, never in colour alone.
 */
function PresenceCell({
  present,
  secretKey,
  env,
  mayCreate,
  onOpen,
}: {
  present: boolean | null;
  secretKey: string;
  env: OverviewEnvironment;
  mayCreate: boolean;
  onOpen: () => void;
}) {
  if (present === null) {
    return <span className="text-sm text-accent">{m.secrets_no_access()}</span>;
  }
  if (present) {
    return (
      <IconButton
        variant="ghost"
        size="sm"
        aria-label={m.secrets_open_key({ key: secretKey, environment: env.name })}
        tooltip={m.secrets_open()}
        onClick={onOpen}
      >
        <Icon icon={CheckIcon} className="text-success" />
      </IconButton>
    );
  }
  if (!mayCreate) {
    return <span className="text-sm text-muted">{m.secrets_missing()}</span>;
  }
  return (
    <Button
      variant="ghost"
      size="sm"
      aria-label={m.secrets_add_key({ key: secretKey, environment: env.name })}
      onClick={onOpen}
    >
      <PlusIcon />
      {m.secrets_add()}
    </Button>
  );
}

/**
 * Copies one environment's current value of a key. The value is fetched on
 * the click and handed straight to the clipboard: it is never a query, so it
 * is in no cache, and it is not kept here once written. Where the browser has
 * `ClipboardItem`, the write starts inside the click with the value still on
 * its way, because a write that only begins after a request has come back can
 * be refused for having lost the gesture that allowed it.
 */
function CopyValueButton({
  where,
  secretKey,
  env,
}: {
  where: SecretsIn;
  secretKey: string;
  env: OverviewEnvironment;
}) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  useEffect(() => {
    if (state === 'idle') return;
    const t = setTimeout(() => setState('idle'), 1800);
    return () => clearTimeout(t);
  }, [state]);

  async function copy() {
    // A value the caller may describe but not read comes back without one.
    const value = getSecretValue(where, secretKey).then((v) => {
      if (v.value === undefined || v.value === null) throw new Error('value hidden');
      return v.value;
    });
    try {
      if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
        await navigator.clipboard.write([
          new ClipboardItem({
            'text/plain': value.then((text) => new Blob([text], { type: 'text/plain' })),
          }),
        ]);
      } else {
        await navigator.clipboard.writeText(await value);
      }
      setState('copied');
    } catch {
      setState('failed');
    }
  }

  const label = { key: secretKey, environment: env.name };
  return (
    <IconButton
      variant="ghost-muted"
      size="xs"
      aria-label={
        state === 'copied'
          ? m.common_copied()
          : state === 'failed'
            ? m.secrets_copy_value_failed(label)
            : m.secrets_copy_value(label)
      }
      tooltip={
        state === 'copied'
          ? m.common_copied()
          : state === 'failed'
            ? m.secrets_copy_value_failed_tooltip()
            : m.secrets_copy_value_tooltip()
      }
      onClick={() => void copy()}
    >
      {state === 'copied' ? (
        <CheckIcon className="text-success" />
      ) : state === 'failed' ? (
        <TriangleAlertIcon className="text-danger" />
      ) : (
        <CopyIcon />
      )}
    </IconButton>
  );
}

/** What stands in for a value not revealed; the words are for screen readers. */
const mask = '••••••••';

/**
 * One environment's copy of an expanded key: its value, masked until Reveal,
 * with Copy and a menu of what can be done to that copy. The value is fetched
 * on Reveal and held only while shown, never in a query, so Hide or closing
 * the key forgets it. A copy the caller may not read shows the hidden badge
 * and offers neither; a missing one offers Add where the caller may create.
 */
function EnvironmentRow({
  where,
  secretKey,
  env,
  present,
  rules,
  mayCreate,
  onOpen,
  onMove,
  onDelete,
}: {
  where: SecretsIn & { path: string };
  secretKey: string;
  env: OverviewEnvironment;
  present: boolean | null;
  rules: Rule[];
  mayCreate: boolean;
  onOpen: () => void;
  onMove: () => void;
  onDelete: () => void;
}) {
  const at = { environment: env.slug, secretPath: where.path, secretName: secretKey };
  const mayRead = can(rules, 'secrets', 'readValue', at);
  const mayEdit = can(rules, 'secrets', 'edit', at);
  // Moving is a delete here and a create there (D08), as in the panel.
  const mayDelete = can(rules, 'secrets', 'delete', at);
  const [value, setValue] = useState<string | null>(null);
  // The rules said yes but the server kept the value back.
  const [withheld, setWithheld] = useState(false);
  const reveal = useMutation({
    mutationFn: () => getSecretValue(where, secretKey),
    onSuccess: (v) => {
      if (v.value === undefined || v.value === null) setWithheld(true);
      else setValue(v.value);
    },
  });
  const readable = present === true && mayRead && !withheld;
  const label = { key: secretKey, environment: env.name };

  return (
    <TableRow>
      <TableCell className="whitespace-nowrap">
        <bdi>{env.name}</bdi>
      </TableCell>
      <TableCell className="max-w-0">
        {present === null ? (
          <span className="text-sm text-accent">{m.secrets_no_access()}</span>
        ) : !present ? (
          <span className="text-sm text-muted">{m.secrets_missing()}</span>
        ) : !readable ? (
          <HiddenValue />
        ) : value !== null ? (
          <div
            dir="auto"
            className="max-h-40 overflow-auto font-mono text-[13px] break-all whitespace-pre-wrap"
          >
            {value === '' ? <span className="text-muted">{m.secrets_value_empty()}</span> : value}
          </div>
        ) : (
          <>
            <span aria-hidden className="font-mono tracking-widest text-muted">
              {mask}
            </span>
            <span className="sr-only">{m.secrets_value_not_revealed()}</span>
          </>
        )}
        <FieldError>{reveal.isError ? describeError(reveal.error) : null}</FieldError>
      </TableCell>
      <TableCell variant="action">
        <span className="inline-flex items-center gap-0.5">
          {readable ? (
            <>
              <IconButton
                variant="ghost-muted"
                size="xs"
                aria-label={
                  value === null ? m.secrets_reveal_value(label) : m.secrets_hide_value(label)
                }
                tooltip={value === null ? m.common_reveal() : m.common_hide()}
                aria-pressed={value !== null}
                isPending={reveal.isPending}
                onClick={() => (value === null ? reveal.mutate() : setValue(null))}
              >
                {value === null ? <EyeIcon /> : <EyeOffIcon />}
              </IconButton>
              <CopyValueButton where={where} secretKey={secretKey} env={env} />
            </>
          ) : null}
          {present === true ? (
            <RowMenu label={m.secrets_env_menu(label)}>
              <DropdownMenuItem onClick={onOpen}>
                <PencilIcon />
                {mayEdit && readable ? m.secrets_edit() : m.secrets_open()}
              </DropdownMenuItem>
              {mayDelete ? (
                <>
                  <DropdownMenuItem onClick={onMove}>
                    <FolderInputIcon />
                    {m.secrets_move()}
                  </DropdownMenuItem>
                  <DropdownMenuItem variant="danger" onClick={onDelete}>
                    <Trash2Icon />
                    {m.common_delete()}
                  </DropdownMenuItem>
                </>
              ) : null}
            </RowMenu>
          ) : present === false && mayCreate ? (
            <RowMenu label={m.secrets_env_menu(label)}>
              <DropdownMenuItem onClick={onOpen}>
                <PlusIcon />
                {m.secrets_add()}
              </DropdownMenuItem>
            </RowMenu>
          ) : null}
        </span>
      </TableCell>
    </TableRow>
  );
}

/** Invalidates everything a write to one project can have changed. */
function useInvalidate(project: string) {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    // A folder carries every environment's keys with it, so both listings are
    // stale after one, and so is the overview, which shows the same presence.
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: foldersKey(project) }),
      queryClient.invalidateQueries({ queryKey: secretsKey(project) }),
      queryClient.invalidateQueries({ queryKey: overviewKey(project) }),
    ]);
  }, [queryClient, project]);
}

function RowMenu({ label, children }: { label: string; children: ReactNode }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <IconButton
            variant="ghost-muted"
            size="xs"
            aria-label={label}
            tooltip={m.common_actions()}
          />
        }
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">{children}</DropdownMenuContent>
    </DropdownMenu>
  );
}

function FolderRow({
  project,
  folder,
  shown,
  envFilter,
  rules,
  onRename,
  onMove,
  onDelete,
}: {
  project: string;
  folder: FolderItem;
  shown: OverviewEnvironment[];
  envFilter: string[] | undefined;
  rules: Rule[];
  onRename: () => void;
  onMove: () => void;
  onDelete: () => void;
}) {
  const navigate = useNavigate();
  // Into the folder, keeping the environments chosen; an open panel stays behind.
  const link = {
    to: '/projects/$project/secrets/$',
    params: { project, _splat: pathSplat(folder.path) },
    search: { env: envFilter },
  } as const;
  // A folder is the project's, in no environment, so only its path narrows
  // the rules that offer these. Moving or renaming one changes which rules
  // cover everything under it, so the server checks the subtree as well.
  const at = { secretPath: folder.path };
  const mayEdit = can(rules, 'secret-folders', 'edit', at);
  const mayDelete = can(rules, 'secret-folders', 'delete', at);

  return (
    <TableRow onClick={onRow(() => void navigate(link))}>
      <TableCell>
        <span className="flex items-center gap-2">
          <FolderIcon className="size-4 shrink-0 text-primary" />
          <Link
            {...link}
            className="rounded font-mono text-[14px] font-medium outline-0 hover:underline focus-visible:ring-2 focus-visible:ring-ring/50"
          >
            <bdi dir="ltr">{folder.name}</bdi>
          </Link>
          {folder.folderCount ? (
            <span className="text-sm whitespace-nowrap text-label">
              {m.secrets_count_folders({ count: folder.folderCount })}
            </span>
          ) : null}
        </span>
      </TableCell>
      {shown.map((e) => {
        const count = folder.counts[e.slug] ?? null;
        return (
          <TableCell key={e.slug} className="text-center text-label tabular-nums">
            {count === null ? (
              <span className="text-sm text-accent">{m.secrets_no_access()}</span>
            ) : (
              m.secrets_count({ count })
            )}
          </TableCell>
        );
      })}
      {/* A menu is portalled but still a child in the React tree, so a click
          inside it would reach the row's own handler without this. */}
      <TableCell variant="action" onClick={(e) => e.stopPropagation()}>
        {mayEdit || mayDelete ? (
          <RowMenu label={m.secrets_folder_menu({ name: folder.name })}>
            {mayEdit ? (
              <>
                <DropdownMenuItem onClick={onRename}>
                  <PencilIcon />
                  {m.secrets_rename()}
                </DropdownMenuItem>
                <DropdownMenuItem onClick={onMove}>
                  <FolderInputIcon />
                  {m.secrets_move()}
                </DropdownMenuItem>
              </>
            ) : null}
            {mayDelete ? (
              <DropdownMenuItem variant="danger" onClick={onDelete}>
                <Trash2Icon />
                {m.common_delete()}
              </DropdownMenuItem>
            ) : null}
          </RowMenu>
        ) : null}
      </TableCell>
    </TableRow>
  );
}

/** The badge a key the caller may describe but not read carries, in place of a value. */
function HiddenValue() {
  return (
    <Badge variant="outline">
      <ShieldIcon />
      {m.secrets_value_hidden()}
    </Badge>
  );
}

/** A folder name as the server takes one: one segment, no `/` and no `*`. */
const badFolderName = (name: string) => name.includes('/') || name.includes(keyWildcard);

/** New folder, and rename: the same two fields either way. */
function FolderDialog({
  where,
  folder,
  onDone,
}: {
  where: Where;
  folder?: Pick<Folder, 'id' | 'name' | 'description'>;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const [name, setName] = useState(folder?.name ?? '');
  const [description, setDescription] = useState(folder?.description ?? '');
  const save = useMutation({
    mutationFn: () =>
      folder
        ? updateFolder(where, folder.id, { name: name.trim(), description })
        : createFolder(where, { name: name.trim(), description }),
    onSuccess: async () => {
      await invalidate();
      onDone();
    },
  });
  const problem = name !== '' && badFolderName(name) ? m.secrets_folder_name_invalid() : null;
  const canSave = name.trim() !== '' && !problem;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (canSave) save.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onDone()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {folder ? (
              <Rich
                text={m.secrets_folder_rename_title({ name: folder.name })}
                tags={{ name: (s) => <span dir="ltr">{s}</span> }}
              />
            ) : (
              m.secrets_folder_create_title()
            )}
          </DialogTitle>
          <DialogDescription>
            {folder ? (
              m.secrets_folder_rename_description()
            ) : (
              <Rich
                text={m.secrets_folder_create_description({ path: where.path })}
                tags={{ path: (s) => <span dir="ltr">{s}</span> }}
              />
            )}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-5">
          <DialogBody>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="folder-name" hint="jellyfin">
                  {m.secrets_folder_name()}
                </FieldLabel>
                <Input
                  id="folder-name"
                  isMono
                  dir="ltr"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  autoFocus
                  required
                  spellCheck={false}
                  autoComplete="off"
                  isError={!!problem}
                />
                <FieldError>{problem}</FieldError>
              </Field>
              <Field>
                <FieldLabel htmlFor="folder-description" hint={m.secrets_field_comment_hint()}>
                  {m.secrets_folder_description()}
                </FieldLabel>
                <Input
                  id="folder-description"
                  dir="auto"
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  autoComplete="off"
                />
              </Field>
              <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
            </FieldGroup>
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" onClick={onDone} isDisabled={save.isPending}>
              {m.common_cancel()}
            </Button>
            <Button
              type="submit"
              variant="primary"
              isDisabled={!canSave}
              isPending={save.isPending}
            >
              {folder ? m.common_save() : m.secrets_folder_create_submit()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Where a folder, or one key, goes. A folder moves by being given another
 * parent, with every environment's keys in it; a key moves between folders
 * within its own environment only. Neither creates the destination: a path
 * that is not there is refused by the server.
 */
function MoveDialog({
  where,
  folder,
  secretKey,
  envName,
  onDone,
  onMoved = onDone,
}: {
  where: Where | SecretsIn;
  folder?: Pick<Folder, 'id' | 'name' | 'path'>;
  secretKey?: string;
  /** The environment a key moves in, for the sentence that says only that copy moves. */
  envName?: string;
  onDone: () => void;
  onMoved?: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const from = where.path ?? rootPath;
  const [destination, setDestination] = useState(folder ? parentPath(folder.path) : from);
  const move = useMutation({
    mutationFn: async () => {
      if (folder) await updateFolder(where, folder.id, { parentPath: destination });
      else await moveSecrets(where as SecretsIn, { from, to: destination, keys: [secretKey!] });
    },
    onSuccess: async () => {
      await invalidate();
      onMoved();
    },
  });

  // Its own parent is a destination: that is where the dialog opens. Itself,
  // and anything under it, is not.
  const problem = !isFolderPath(destination)
    ? m.secrets_path_invalid()
    : folder && (destination === folder.path || destination.startsWith(folder.path + '/'))
      ? m.secrets_move_into_itself()
      : null;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (!problem) move.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onDone()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {folder ? (
              <Rich
                text={m.secrets_move_folder_title({ name: folder.name })}
                tags={{ name: (s) => <span dir="ltr">{s}</span> }}
              />
            ) : (
              <Rich
                text={m.secrets_move_key_title({ key: secretKey ?? '' })}
                tags={{ key: (s) => <span dir="ltr">{s}</span> }}
              />
            )}
          </DialogTitle>
          <DialogDescription>
            {folder ? (
              m.secrets_move_folder_description()
            ) : (
              <Rich
                text={m.secrets_move_key_description({ environment: envName ?? '' })}
                tags={{ env: (s) => <bdi>{s}</bdi> }}
              />
            )}
          </DialogDescription>
        </DialogHeader>
        <form onSubmit={submit} className="space-y-5">
          <DialogBody>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="destination" hint="/media">
                  {m.secrets_move_destination()}
                </FieldLabel>
                <Input
                  id="destination"
                  isMono
                  dir="ltr"
                  value={destination}
                  onChange={(e) => setDestination(e.target.value)}
                  autoFocus
                  required
                  spellCheck={false}
                  autoComplete="off"
                  isError={!!problem}
                />
                <FieldError>{problem}</FieldError>
              </Field>
              <FieldError>{move.isError ? describeError(move.error) : null}</FieldError>
            </FieldGroup>
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" onClick={onDone} isDisabled={move.isPending}>
              {m.common_cancel()}
            </Button>
            <Button
              type="submit"
              variant="primary"
              isDisabled={!!problem}
              isPending={move.isPending}
            >
              {m.secrets_move()}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/**
 * Deleting a folder. The folder is the project's, so deleting it deletes it
 * for every environment: an empty one goes on its own; one that holds anything
 * says what it holds, and the same button takes the subtree with it, every
 * environment's secrets included, which is what `recursive` means to the server.
 */
function DeleteFolderDialog({
  where,
  folder,
  onDone,
}: {
  where: Where;
  folder: FolderItem;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  // What it holds: its keys from the overview row, and its folders from the
  // listing beside the table, or from its own listing when that has not come.
  const children = useQuery({
    ...foldersQueryOptions({ project: where.project, path: folder.path }),
    enabled: folder.folderCount === null,
  });
  const folderCount = folder.folderCount ?? children.data?.length ?? null;
  const keys = secretCount(folder);
  // Not knowing is treated as holding something: the recursive delete says so.
  const holds = folderCount === null || folderCount + keys > 0;
  const remove = useMutation({
    mutationFn: () => deleteFolder(where, folder.id, holds),
    onSuccess: async () => {
      await invalidate();
      onDone();
    },
  });
  const contents = [
    folderCount ? m.secrets_count_folders({ count: folderCount }) : null,
    keys > 0 ? m.secrets_count({ count: keys }) : null,
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <ConfirmDialog
      isOpen
      onOpenChange={(open) => !open && onDone()}
      onConfirm={() => remove.mutate()}
      title={
        <Rich
          text={m.secrets_folder_delete_title({ name: folder.name })}
          tags={{ name: (s) => <span dir="ltr">{s}</span> }}
        />
      }
      description={
        holds ? (
          contents ? (
            <>
              {m.secrets_folder_delete_recursive()} {contents}
            </>
          ) : (
            m.secrets_folder_delete_recursive_unknown()
          )
        ) : (
          m.secrets_folder_delete_description()
        )
      }
      confirmLabel={m.common_delete()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}

/**
 * The one confirmation a key's deletion goes through, from the side panel or
 * the key's row for that environment.
 * It needs `secrets: delete` at this address, which is what offers it, and it
 * takes only this environment's copy.
 */
function DeleteSecretDialog({
  where,
  secretKey,
  isOpen,
  onOpenChange,
  onDeleted,
}: {
  where: SecretsIn;
  secretKey: string;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onDeleted: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const remove = useMutation({
    mutationFn: () => deleteSecret(where, secretKey),
    onSuccess: async () => {
      await invalidate();
      onDeleted();
    },
  });

  return (
    <ConfirmDialog
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      onConfirm={() => remove.mutate()}
      title={
        <Rich text={m.secrets_delete_confirm_title({ key: secretKey })} tags={{ key: (s) => s }} />
      }
      description={m.secrets_delete_confirm_description()}
      confirmLabel={m.common_delete()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}

/**
 * A key in one environment, as its listing describes it: comment, version and
 * whether the value is hidden from the caller. Never its value, which the form
 * fetches only when its field is focused.
 */
function EditPanel({
  where,
  secretKey,
  envName,
  onDone,
}: {
  where: SecretsIn & { path: string };
  secretKey: string;
  envName: string;
  onDone: () => void;
}) {
  const listing = useQuery(secretsQueryOptions(where));
  if (listing.isPending) return <Spinner className="text-accent" />;
  if (listing.isError) return <FieldError>{describeError(listing.error)}</FieldError>;
  const secret = listing.data.find((s) => s.key === secretKey);
  if (!secret) return null;
  return <SecretForm where={where} secret={secret} envName={envName} onDone={onDone} />;
}

/**
 * Create or edit, in one environment. When editing, the value stays unfetched
 * until the field is focused; saving only a comment fetches the current value
 * at that moment, since a write always carries one. A key whose value is
 * hidden from the caller is never fetched at all: there is nothing to write
 * back, so the panel only reads. A new key picks one or more environments
 * from those the caller may create in here, and is written to each in turn.
 */
function SecretForm({
  where,
  secret,
  environments,
  envName,
  initialKey,
  onDone,
}: {
  where: SecretsIn & { path: string };
  secret?: Secret;
  /** For a new key: the environments it may be created in, in the project's order. */
  environments?: OverviewEnvironment[];
  /** For an existing key: the name of the environment it is open in. */
  envName?: string;
  /** Prefills a new secret's key, for instance from a missing cell's Add button. */
  initialKey?: string;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project));
  const hidden = secret?.secretValueHidden ?? false;
  const [envs, setEnvs] = useState<string[]>(() => {
    const first = environments?.some((e) => e.slug === where.env)
      ? where.env
      : environments?.[0]?.slug;
    return first ? [first] : [];
  });
  // The environment a new key's last write failed in, to name it beside the error.
  const [failedIn, setFailedIn] = useState<string | null>(null);
  // Moving a key is checked as a delete here and a create there (D08), and
  // deleting one is the same check, so both are offered to whoever may take
  // this key away from this folder of this environment. There is no Rename:
  // the server has no route for it.
  const mayDelete =
    !!secret &&
    can(permissions.permissions, 'secrets', 'delete', {
      environment: where.env,
      secretPath: where.path,
      secretName: secret.key,
    });
  const [key, setKey] = useState(secret?.key ?? initialKey ?? '');
  const [value, setValue] = useState('');
  const [loaded, setLoaded] = useState(false);
  const [comment, setComment] = useState(secret?.comment ?? '');
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<unknown>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [moving, setMoving] = useState(false);
  const [showHistory, setShowHistory] = useState(false);
  // The findings the server wants acknowledged before it writes this key;
  // the next save carries the acknowledgement. Editing the key starts over.
  const [flagged, setFlagged] = useState<ErrorBody[] | null>(null);

  const save = useMutation({
    mutationFn: async () => {
      const k = key.trim();
      if (!secret) {
        // One write per environment. Each one written leaves the field, so
        // after a failure the field holds only what is left and a retry
        // writes just that.
        const input = flagged ? { value, comment, acknowledgeWarnings: true } : { value, comment };
        for (const env of envs) {
          try {
            await putSecret({ ...where, env }, k, input);
          } catch (e) {
            setFailedIn(env);
            throw e;
          }
          setEnvs((prev) => prev.filter((s) => s !== env));
        }
        return;
      }
      let v = value;
      if (!loaded && v === '') {
        v = (await getSecretValue(where, secret.key)).value ?? '';
      }
      const input = comment === secret.comment ? { value: v } : { value: v, comment };
      await putSecret(where, k, flagged ? { ...input, acknowledgeWarnings: true } : input);
    },
    onMutate: () => setFailedIn(null),
    onSuccess: async () => {
      await invalidate();
      onDone();
    },
    onError: async (e) => {
      const warnings = flaggedWarnings(e);
      if (warnings) setFlagged(warnings);
      // Some environments may have been written before the one that failed.
      if (!secret) await invalidate();
    },
  });
  async function load() {
    if (!secret || loaded) return;
    setLoading(true);
    setLoadError(null);
    try {
      setValue((await getSecretValue(where, secret.key)).value ?? '');
      setLoaded(true);
    } catch (e) {
      setLoadError(e);
      throw e;
    } finally {
      setLoading(false);
    }
  }

  const keyProblem =
    key === ''
      ? null
      : key.length > maxKeyLength
        ? m.secrets_key_too_long({ max: maxKeyLength })
        : key.includes(keyWildcard)
          ? m.secrets_key_wildcard()
          : null;
  const canSave = hidden
    ? false
    : secret
      ? true
      : key !== '' && !keyProblem && value !== '' && envs.length > 0;
  const envLabel = (slug: string) => environments?.find((e) => e.slug === slug)?.name ?? slug;

  function submit(e: FormEvent) {
    e.preventDefault();
    if (canSave) save.mutate();
  }

  return (
    <form onSubmit={submit} className="space-y-6">
      <FieldGroup>
        {secret || !environments ? null : (
          <Field>
            <FieldLabel htmlFor="secret-environment">{m.secrets_field_environments()}</FieldLabel>
            <Combobox
              multiple
              items={environments.map((e) => e.slug)}
              value={envs}
              // Kept in the project's order, whatever order they were picked in.
              onValueChange={(next: string[]) =>
                setEnvs(environments.map((e) => e.slug).filter((s) => next.includes(s)))
              }
              itemToStringLabel={envLabel}
              filter={(slug: string, query: string) => {
                const q = query.trim().toLocaleLowerCase();
                return !q || envLabel(slug).toLocaleLowerCase().includes(q) || slug.includes(q);
              }}
            >
              <ComboboxChips
                inputProps={{
                  id: 'secret-environment',
                  placeholder: envs.length === 0 ? m.secrets_env_pick_placeholder() : undefined,
                }}
              >
                {envs.map((slug) => (
                  <ComboboxChip
                    key={slug}
                    removeLabel={m.secrets_env_remove({ environment: envLabel(slug) })}
                  >
                    <bdi className="truncate">{envLabel(slug)}</bdi>
                  </ComboboxChip>
                ))}
              </ComboboxChips>
              <ComboboxContent>
                <ComboboxEmpty>{m.secrets_env_pick_empty()}</ComboboxEmpty>
                <ComboboxList>
                  {(slug: string) => (
                    <ComboboxItem key={slug} value={slug}>
                      <bdi className="truncate">{envLabel(slug)}</bdi>
                    </ComboboxItem>
                  )}
                </ComboboxList>
              </ComboboxContent>
            </Combobox>
          </Field>
        )}
        {secret ? null : (
          <Field>
            <FieldLabel htmlFor="key" hint="DB_PASSWORD">
              {m.secrets_field_key()}
            </FieldLabel>
            <Input
              id="key"
              isMono
              dir="ltr"
              value={key}
              onChange={(e) => {
                setKey(e.target.value);
                setFlagged(null);
              }}
              autoFocus
              required
              spellCheck={false}
              autoComplete="off"
              isError={!!keyProblem}
            />
            <FieldError>{keyProblem}</FieldError>
          </Field>
        )}
        {hidden ? (
          <Field>
            <FieldLabel>{m.secrets_field_value()}</FieldLabel>
            <div>
              <HiddenValue />
            </div>
            <FieldDescription>{m.secrets_value_hidden_explanation()}</FieldDescription>
          </Field>
        ) : (
          <SecretField
            label={m.secrets_field_value()}
            hint={secret ? m.secrets_field_value_hint() : undefined}
            value={value}
            onChange={(v) => {
              setValue(v);
              if (secret) setLoaded(true);
            }}
            onLoad={secret ? load : undefined}
            isLoading={loading}
            error={loadError ? describeError(loadError) : null}
          />
        )}
        {hidden ? (
          secret?.comment ? (
            <Field>
              <FieldLabel>{m.secrets_field_comment()}</FieldLabel>
              <p dir="auto" className="text-[15px]">
                {secret.comment}
              </p>
            </Field>
          ) : null
        ) : (
          <Field>
            <FieldLabel htmlFor="comment" hint={m.secrets_field_comment_hint()}>
              {m.secrets_field_comment()}
            </FieldLabel>
            <Input
              id="comment"
              dir="auto"
              value={comment}
              onChange={(e) => setComment(e.target.value)}
              autoComplete="off"
            />
          </Field>
        )}
        {flagged ? (
          <div
            role="alert"
            className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm leading-snug"
          >
            <p className="font-medium text-warning">{m.secrets_key_flagged()}</p>
            <ul className="mt-1 list-disc ps-5">
              {flagged.map((w) => (
                <li key={w.code}>{describeCode(w.code, w.params)}</li>
              ))}
            </ul>
          </div>
        ) : null}
        <FieldError>
          {save.isError && !flaggedWarnings(save.error) ? (
            failedIn ? (
              <Rich
                text={m.secrets_create_failed_in({
                  environment: envLabel(failedIn),
                  reason: describeError(save.error),
                })}
                tags={{ env: (s) => <bdi className="font-medium">{s}</bdi> }}
              />
            ) : (
              describeError(save.error)
            )
          ) : null}
        </FieldError>
      </FieldGroup>
      <div className="flex flex-wrap items-center gap-2">
        {hidden ? null : (
          <Button type="submit" variant="primary" isDisabled={!canSave} isPending={save.isPending}>
            {flagged ? m.secrets_save_anyway() : secret ? m.common_save() : m.secrets_create()}
          </Button>
        )}
        <Button variant="ghost" onClick={onDone} isDisabled={save.isPending}>
          {hidden ? m.common_close() : m.common_cancel()}
        </Button>
        {mayDelete ? (
          <span className="ms-auto flex items-center gap-2">
            <Button onClick={() => setMoving(true)}>
              <FolderInputIcon />
              {m.secrets_move()}
            </Button>
            <Button variant="danger" onClick={() => setConfirmDelete(true)}>
              {m.common_delete()}
            </Button>
          </span>
        ) : null}
      </div>

      {secret ? (
        <div className="border-t border-border pt-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-medium">
              {m.secrets_history_title()}{' '}
              <span className="font-normal text-accent">
                {m.secrets_version_count({ count: secret.version })}
              </span>
            </h3>
            <Button variant="ghost" size="sm" onClick={() => setShowHistory((s) => !s)}>
              {showHistory ? m.common_hide() : m.common_show()}
            </Button>
          </div>
          {showHistory ? (
            <History where={where} secretKey={secret.key} canReveal={!hidden} />
          ) : null}
        </div>
      ) : null}

      {secret ? (
        <DeleteSecretDialog
          where={where}
          secretKey={secret.key}
          isOpen={confirmDelete}
          onOpenChange={setConfirmDelete}
          onDeleted={onDone}
        />
      ) : null}
      {secret && moving ? (
        <MoveDialog
          where={where}
          secretKey={secret.key}
          envName={envName}
          onDone={() => setMoving(false)}
          // The key has left this folder, so the panel has nothing left to show.
          onMoved={onDone}
        />
      ) : null}
    </form>
  );
}

function History({
  where,
  secretKey,
  canReveal,
}: {
  where: SecretsIn;
  secretKey: string;
  canReveal: boolean;
}) {
  const history = useQuery(secretHistoryQueryOptions(where, secretKey));
  if (history.isPending) return <Spinner className="mt-3 text-accent" />;
  if (history.isError) return <FieldError>{describeError(history.error)}</FieldError>;
  return (
    <ol className="mt-3 space-y-2">
      {history.data.versions.map((v) => (
        <HistoryEntry
          key={v.version}
          where={where}
          secretKey={secretKey}
          entry={v}
          current={v.version === history.data.currentVersion}
          canReveal={canReveal}
        />
      ))}
    </ol>
  );
}

function HistoryEntry({
  where,
  secretKey,
  entry,
  current,
  canReveal,
}: {
  where: SecretsIn;
  secretKey: string;
  entry: SecretVersion;
  current: boolean;
  canReveal: boolean;
}) {
  const [value, setValue] = useState<string | null>(null);
  const reveal = useMutation({
    mutationFn: () => getSecretValue(where, secretKey, entry.version),
    onSuccess: (v) => setValue(v.value ?? ''),
  });
  return (
    <li className="rounded-md border border-border px-3 py-2 text-sm">
      <div className="flex items-center gap-3">
        <span className="font-medium tabular-nums">
          {m.secrets_version_short({ version: entry.version })}
        </span>
        {current ? <Badge variant="shaded">{m.secrets_version_current()}</Badge> : null}
        <span className="text-accent">
          {entry.createdByName ? (
            <bdi>{entry.createdByName}</bdi>
          ) : entry.createdBy.type === 'user' ? (
            m.secrets_version_deleted_user()
          ) : (
            m.secrets_version_deleted_identity()
          )}
          {' · '}
          <time dateTime={entry.createdAt} title={fullTime(entry.createdAt)}>
            {timeAgo(entry.createdAt)}
          </time>
        </span>
        <span className="ms-auto flex items-center gap-1">
          {!canReveal ? null : value === null ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => reveal.mutate()}
              isPending={reveal.isPending}
            >
              {m.common_reveal()}
            </Button>
          ) : (
            <>
              <CopyButton value={value} />
              <Button variant="ghost" size="sm" onClick={() => setValue(null)}>
                {m.common_hide()}
              </Button>
            </>
          )}
        </span>
      </div>
      <FieldError>{reveal.isError ? describeError(reveal.error) : null}</FieldError>
      {value !== null ? (
        <pre
          dir="auto"
          className="mt-2 max-h-40 overflow-auto rounded bg-foreground/5 p-2 font-mono text-[13px] break-all whitespace-pre-wrap"
        >
          {value === '' ? <span className="text-muted">{m.secrets_value_empty()}</span> : value}
        </pre>
      ) : null}
    </li>
  );
}
