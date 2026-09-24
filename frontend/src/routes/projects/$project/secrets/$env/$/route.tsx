import { useCallback, useMemo, useState } from 'react';
import type { FormEvent, MouseEvent, ReactNode } from 'react';
import { Link, createFileRoute, useNavigate } from '@tanstack/react-router';
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  useSuspenseQuery,
} from '@tanstack/react-query';
import {
  EllipsisIcon,
  FolderIcon,
  FolderInputIcon,
  FolderPlusIcon,
  PencilIcon,
  PlusIcon,
  ShieldIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Badge,
  Button,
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
  IconButton,
  Input,
  Sheet,
  SheetBody,
  SheetContent,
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
import {
  ConfirmDialog,
  EnvTab,
  EnvTabs,
  FolderPath,
  KeyName,
  PageHeader,
  SecretField,
} from '@/components/platform';
import {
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
import type { ErrorBody, Folder, Secret, SecretsIn, SecretVersion } from '@/lib/api';
import { can } from '@/lib/can';
import type { Rule } from '@/lib/can';
import { fullTime, timeAgo } from '@/lib/format';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/projects/$project/secrets/$env/$')({
  // `key` names a key another page (the overview grid) already knows the
  // location of: opened for editing when it exists here, or the new-secret
  // panel prefilled with it otherwise. Optional, and never required reading.
  validateSearch: (search: Record<string, unknown>): { key?: string } => ({
    key: typeof search.key === 'string' ? search.key : undefined,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context, params }) => {
    const where = { project: params.project, env: params.env, path: splatPath(params._splat) };
    return Promise.all([
      context.queryClient.ensureQueryData(foldersQueryOptions(where)),
      context.queryClient.ensureQueryData(secretsQueryOptions(where)),
    ]);
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  component: SecretsPage,
});

/** The side panel: a key being written, or one being looked at. */
type PanelState = null | { mode: 'new'; key?: string } | { mode: 'edit'; key: string };

/** The one dialog that can be open over the table. */
type DialogState =
  | null
  | { kind: 'create-folder' }
  | { kind: 'rename-folder'; folder: Folder }
  | { kind: 'move-folder'; folder: Folder }
  | { kind: 'delete-folder'; folder: Folder }
  | { kind: 'move-secret'; secret: Secret }
  | { kind: 'delete-secret'; secret: Secret };

/** A click on the row itself, never one that landed on a control inside it. */
const onRow = (open: () => void) => (e: MouseEvent) => {
  if (!(e.target as HTMLElement).closest('a,button')) open();
};

/** What the table shows in place of a value it never loaded. */
const MASK = '••••••••••••';

function SecretsPage() {
  const params = Route.useParams();
  const { key: openKey } = Route.useSearch();
  const where = useMemo(
    () => ({ project: params.project, env: params.env, path: splatPath(params._splat) }),
    [params.project, params.env, params._splat],
  );
  const { data: project } = useSuspenseQuery(projectQueryOptions(where.project));
  // The caller's own rules, loaded by the project layout. They decide which
  // controls are offered here; the server decides what is allowed.
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project));
  const rules = permissions.permissions;
  const at = { environment: where.env, secretPath: where.path };
  const mayCreateSecret = can(rules, 'secrets', 'create', at);
  const mayCreateFolder = can(rules, 'secret-folders', 'create', at);

  // What the folder holds, as the loader fetched it.
  const { data: allFolders } = useSuspenseQuery(foldersQueryOptions(where));
  const { data: allSecrets } = useSuspenseQuery(secretsQueryOptions(where));

  // The filter belongs to the folder it was typed in, and the server applies
  // it: a folder may hold more keys than one page carries, so a filter that
  // only looked at what arrived would lie. The narrowed answer is its own
  // query; until it comes back the folder's own listing stays on screen.
  const [filter, setFilter] = useState('');
  const [filteredAt, setFilteredAt] = useState(`${where.env}${where.path}`);
  if (filteredAt !== `${where.env}${where.path}`) {
    setFilteredAt(`${where.env}${where.path}`);
    setFilter('');
  }
  const search = filter.trim();
  const filtering = search !== '';
  const folders = useQuery({
    ...foldersQueryOptions(where, { search }),
    enabled: filtering,
    placeholderData: keepPreviousData,
  });
  const secrets = useQuery({
    ...secretsQueryOptions(where, { search }),
    enabled: filtering,
    placeholderData: keepPreviousData,
  });
  const folderRows = (filtering ? (folders.data ?? allFolders) : allFolders).folders;
  const secretRows = (filtering ? (secrets.data ?? allSecrets) : allSecrets).secrets;

  // The panel is the address. `?key=` names the key it is showing, so a
  // reload, a shared link or the Back button all land on what is on screen,
  // and closing the panel takes it back out rather than leaving a key that
  // reopens itself. Every change goes through the router (`replace`, so
  // opening and closing a panel does not fill the history), never around it.
  const navigate = Route.useNavigate();
  const setOpenKey = useCallback(
    (key: string | undefined) => void navigate({ search: { key }, replace: true }),
    [navigate],
  );
  const [newPanelOpen, setNewPanelOpen] = useState(false);
  const panel: PanelState = openKey
    ? allSecrets.secrets.some((s) => s.key === openKey)
      ? { mode: 'edit', key: openKey }
      : // A key the overview grid found missing here: the new-secret panel,
        // prefilled with it, and the address still names it.
        { mode: 'new', key: openKey }
    : newPanelOpen
      ? { mode: 'new' }
      : null;
  const openPanel = useCallback((key: string) => setOpenKey(key), [setOpenKey]);
  const openNewPanel = useCallback(() => {
    setNewPanelOpen(true);
    setOpenKey(undefined);
  }, [setOpenKey]);
  const closePanel = useCallback(() => {
    setNewPanelOpen(false);
    setOpenKey(undefined);
  }, [setOpenKey]);
  const [dialog, setDialog] = useState<DialogState>(null);
  const closeDialog = useCallback(() => setDialog(null), []);

  const editing = panel?.mode === 'edit' ? secretRows.find((s) => s.key === panel.key) : undefined;

  // The project's own crumb comes from the layout route; this page adds where
  // in the project it is.
  const crumbs = useMemo(() => {
    const crumbs: Crumb[] = [
      { label: m.secrets_title() },
      { label: <bdi dir="ltr">{where.env}</bdi> },
    ];
    if (where.path !== rootPath) {
      crumbs.push({ label: <bdi dir="ltr">{where.path}</bdi> });
    }
    return crumbs;
  }, [where]);
  useHeader(crumbs);

  const summary = [
    folderRows.length > 0 ? m.secrets_count_folders({ count: folderRows.length }) : null,
    m.secrets_count({ count: secretRows.length }),
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <section className="space-y-4">
      <PageHeader title={m.secrets_title()} description={m.secrets_intro()} />

      <div className="flex flex-wrap items-center gap-3">
        <EnvTabs className="flex-1">
          {project.environments.map((env) => (
            <EnvTab
              key={env.id}
              render={
                <Link
                  to="/projects/$project/secrets/$env/$"
                  params={{
                    project: params.project,
                    env: env.slug,
                    _splat: pathSplat(where.path),
                  }}
                />
              }
            >
              <bdi>{env.name}</bdi>
            </EnvTab>
          ))}
        </EnvTabs>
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
        {mayCreateFolder ? (
          <Button onClick={() => setDialog({ kind: 'create-folder' })}>
            <FolderPlusIcon />
            {m.secrets_new_folder()}
          </Button>
        ) : null}
        {mayCreateSecret ? (
          <Button variant="primary" onClick={openNewPanel}>
            <PlusIcon />
            {m.secrets_new()}
          </Button>
        ) : null}
      </div>

      <FolderPath
        env={where.env}
        path={where.path}
        summary={summary}
        linkTo={(to) => (
          <Link
            to="/projects/$project/secrets/$env/$"
            params={{ project: params.project, env: params.env, _splat: pathSplat(to) }}
          />
        )}
      />

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.secrets_column_name()}</TableHead>
            <TableHead>{m.secrets_column_value()}</TableHead>
            <TableHead variant="numeric">{m.secrets_column_version()}</TableHead>
            <TableHead>{m.secrets_column_updated()}</TableHead>
            <TableHead variant="action">
              <span className="sr-only">{m.secrets_column_actions()}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {folderRows.length === 0 && secretRows.length === 0 ? (
            <TableEmpty colSpan={5}>
              {search === '' ? m.secrets_empty() : m.secrets_empty_filtered()}
            </TableEmpty>
          ) : null}
          {folderRows.map((folder) => (
            <FolderRow
              key={folder.id}
              folder={folder}
              where={where}
              rules={rules}
              onRename={() => setDialog({ kind: 'rename-folder', folder })}
              onMove={() => setDialog({ kind: 'move-folder', folder })}
              onDelete={() => setDialog({ kind: 'delete-folder', folder })}
            />
          ))}
          {secretRows.map((secret) => (
            <SecretRow
              key={secret.id}
              secret={secret}
              where={where}
              rules={rules}
              onOpen={() => openPanel(secret.key)}
              onMove={() => setDialog({ kind: 'move-secret', secret })}
              onDelete={() => setDialog({ kind: 'delete-secret', secret })}
            />
          ))}
        </TableBody>
      </Table>

      <Sheet open={panel !== null} onOpenChange={(o) => !o && closePanel()}>
        <SheetContent initialFocus="panel">
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'edit' ? <KeyName name={panel.key} /> : m.secrets_new()}
            </SheetTitle>
          </SheetHeader>
          <SheetBody>
            {panel?.mode === 'new' ? (
              <SecretForm where={where} initialKey={panel.key} onDone={closePanel} />
            ) : panel?.mode === 'edit' && editing ? (
              <SecretForm where={where} secret={editing} onDone={closePanel} />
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
      {dialog?.kind === 'move-secret' ? (
        <MoveDialog where={where} secret={dialog.secret} onDone={closeDialog} />
      ) : null}
      {dialog?.kind === 'delete-folder' ? (
        <DeleteFolderDialog where={where} folder={dialog.folder} onDone={closeDialog} />
      ) : null}
      {dialog?.kind === 'delete-secret' ? (
        <DeleteSecretDialog
          where={where}
          secret={dialog.secret}
          isOpen
          onOpenChange={(open) => !open && closeDialog()}
          onDeleted={() => {
            closeDialog();
            // The panel is looking at the key that just went; nothing is left
            // in it to read or write.
            if (panel?.mode === 'edit' && panel.key === dialog.secret.key) closePanel();
          }}
        />
      ) : null}
    </section>
  );
}

/** Invalidates everything a write to one project can have changed. */
function useInvalidate(project: string) {
  const queryClient = useQueryClient();
  return useCallback(async () => {
    // A folder carries its keys with it, so both listings are stale after one,
    // and so is the overview grid, which shows the same presence by folder.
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
        render={<IconButton variant="ghost-muted" size="xs" aria-label={label} />}
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">{children}</DropdownMenuContent>
    </DropdownMenu>
  );
}

function FolderRow({
  folder,
  where,
  rules,
  onRename,
  onMove,
  onDelete,
}: {
  folder: Folder;
  where: SecretsIn & { path: string };
  rules: Rule[];
  onRename: () => void;
  onMove: () => void;
  onDelete: () => void;
}) {
  const navigate = useNavigate();
  const to = {
    to: '/projects/$project/secrets/$env/$',
    params: { project: where.project, env: where.env, _splat: pathSplat(folder.path) },
  } as const;
  // Moving or renaming a folder changes which rules cover everything under it,
  // so the server checks the subtree as well; `edit` is what offers the item.
  const at = { environment: where.env, secretPath: folder.path };
  const mayEdit = can(rules, 'secret-folders', 'edit', at);
  const mayDelete = can(rules, 'secret-folders', 'delete', at);
  const holds =
    folder.folderCount === 0 && folder.secretCount === 0
      ? m.secrets_folder_empty()
      : [
          folder.folderCount > 0 ? m.secrets_count_folders({ count: folder.folderCount }) : null,
          folder.secretCount > 0 ? m.secrets_count({ count: folder.secretCount }) : null,
        ]
          .filter(Boolean)
          .join(' · ');

  return (
    <TableRow onClick={onRow(() => void navigate(to))}>
      <TableCell>
        <span className="flex items-center gap-2">
          <FolderIcon className="size-4 shrink-0 text-primary" />
          <Link
            {...to}
            className="rounded font-mono text-[14px] font-medium outline-0 hover:underline focus-visible:ring-2 focus-visible:ring-ring/50"
          >
            <bdi dir="ltr">{folder.name}</bdi>
          </Link>
        </span>
      </TableCell>
      <TableCell isTruncatable className="text-label">
        {holds}
      </TableCell>
      <TableCell variant="numeric" />
      <TableCell className="whitespace-nowrap text-label">
        <time dateTime={folder.updatedAt} title={fullTime(folder.updatedAt)}>
          {timeAgo(folder.updatedAt)}
        </time>
      </TableCell>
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

/** The badge a key the caller may describe but not read carries, in place of a mask. */
function HiddenValue() {
  return (
    <Badge variant="outline">
      <ShieldIcon />
      {m.secrets_value_hidden()}
    </Badge>
  );
}

function SecretRow({
  secret,
  where,
  rules,
  onOpen,
  onMove,
  onDelete,
}: {
  secret: Secret;
  where: SecretsIn & { path: string };
  rules: Rule[];
  onOpen: () => void;
  onMove: () => void;
  onDelete: () => void;
}) {
  // Moving a key is checked as a delete here and a create there (D08), and
  // deleting one is the same check, so the whole menu is offered to whoever
  // may take this key away from this folder. There is no Rename: the server
  // has no route for it.
  const mayDelete = can(rules, 'secrets', 'delete', {
    environment: where.env,
    secretPath: where.path,
    secretName: secret.key,
  });
  return (
    <TableRow onClick={onRow(onOpen)}>
      <TableCell>
        <button
          type="button"
          onClick={onOpen}
          className="text-start outline-none focus-visible:underline"
        >
          <KeyName name={secret.key} />
        </button>
      </TableCell>
      <TableCell>
        {secret.secretValueHidden ? (
          <HiddenValue />
        ) : (
          <span className="font-mono text-[14px] tracking-widest text-muted">{MASK}</span>
        )}
      </TableCell>
      <TableCell variant="numeric" className="text-label">
        {m.secrets_version_short({ version: secret.version })}
      </TableCell>
      <TableCell className="whitespace-nowrap text-label">
        <time dateTime={secret.updatedAt} title={fullTime(secret.updatedAt)}>
          {timeAgo(secret.updatedAt)}
        </time>
        {secret.updatedByName ? (
          <>
            {' · '}
            <bdi>{secret.updatedByName}</bdi>
          </>
        ) : null}
      </TableCell>
      <TableCell variant="action" onClick={(e) => e.stopPropagation()}>
        {mayDelete ? (
          <RowMenu label={m.secrets_key_menu({ key: secret.key })}>
            <DropdownMenuItem onClick={onMove}>
              <FolderInputIcon />
              {m.secrets_move()}
            </DropdownMenuItem>
            <DropdownMenuItem variant="danger" onClick={onDelete}>
              <Trash2Icon />
              {m.common_delete()}
            </DropdownMenuItem>
          </RowMenu>
        ) : null}
      </TableCell>
    </TableRow>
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
  where: SecretsIn & { path: string };
  folder?: Folder;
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
 * parent; a key moves between folders of the same environment. Neither creates
 * the destination: a path that is not there is refused by the server.
 */
function MoveDialog({
  where,
  folder,
  secret,
  onDone,
}: {
  where: SecretsIn & { path: string };
  folder?: Folder;
  secret?: Secret;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const [destination, setDestination] = useState(
    folder ? parentPath(folder.path) : (secret?.path ?? where.path),
  );
  const move = useMutation({
    mutationFn: async () => {
      if (folder) await updateFolder(where, folder.id, { parentPath: destination });
      else await moveSecrets(where, { from: where.path, to: destination, keys: [secret!.key] });
    },
    onSuccess: async () => {
      await invalidate();
      onDone();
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
                text={m.secrets_move_key_title({ key: secret?.key ?? '' })}
                tags={{ key: (s) => <span dir="ltr">{s}</span> }}
              />
            )}
          </DialogTitle>
          <DialogDescription>
            {folder ? m.secrets_move_folder_description() : m.secrets_move_key_description()}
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
 * Deleting a folder. An empty one goes on its own; one that holds anything
 * says what it holds, and the same button takes the subtree with it, which is
 * what `recursive` means to the server.
 */
function DeleteFolderDialog({
  where,
  folder,
  onDone,
}: {
  where: SecretsIn & { path: string };
  folder: Folder;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const holds = folder.folderCount + folder.secretCount > 0;
  const remove = useMutation({
    mutationFn: () => deleteFolder(where, folder.id, holds),
    onSuccess: async () => {
      await invalidate();
      onDone();
    },
  });
  const contents = [
    folder.folderCount > 0 ? m.secrets_count_folders({ count: folder.folderCount }) : null,
    folder.secretCount > 0 ? m.secrets_count({ count: folder.secretCount }) : null,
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
          <>
            {m.secrets_folder_delete_recursive()} {contents}
          </>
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
 * The one confirmation a key's deletion goes through, asked for from the row
 * menu and from the side panel's own Delete. Both need `secrets: delete` at
 * this address, which is what offers either of them.
 */
function DeleteSecretDialog({
  where,
  secret,
  isOpen,
  onOpenChange,
  onDeleted,
}: {
  where: SecretsIn & { path: string };
  secret: Secret;
  isOpen: boolean;
  onOpenChange: (open: boolean) => void;
  onDeleted: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const remove = useMutation({
    mutationFn: () => deleteSecret(where, secret.key),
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
        <Rich text={m.secrets_delete_confirm_title({ key: secret.key })} tags={{ key: (s) => s }} />
      }
      description={m.secrets_delete_confirm_description()}
      confirmLabel={m.common_delete()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}

/**
 * Create or edit. When editing, the value stays unfetched until the field is
 * focused; saving only a comment fetches the current value at that moment,
 * since a write always carries one. A key whose value is hidden from the
 * caller is never fetched at all: there is nothing to write back, so the panel
 * only reads.
 */
function SecretForm({
  where,
  secret,
  initialKey,
  onDone,
}: {
  where: SecretsIn & { path: string };
  secret?: Secret;
  /** Prefills a new secret's key, for instance from the overview grid's Missing button. */
  initialKey?: string;
  onDone: () => void;
}) {
  const invalidate = useInvalidate(where.project);
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project));
  const hidden = secret?.secretValueHidden ?? false;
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
  const [showHistory, setShowHistory] = useState(false);
  // The findings the server wants acknowledged before it writes this key;
  // the next save carries the acknowledgement. Editing the key starts over.
  const [flagged, setFlagged] = useState<ErrorBody[] | null>(null);

  const save = useMutation({
    mutationFn: async () => {
      const k = key.trim();
      let v = value;
      if (secret && !loaded && v === '') {
        v = (await getSecretValue(where, secret.key)).value ?? '';
      }
      const input = secret && comment === secret.comment ? { value: v } : { value: v, comment };
      return putSecret(where, k, flagged ? { ...input, acknowledgeWarnings: true } : input);
    },
    onSuccess: async () => {
      await invalidate();
      onDone();
    },
    onError: (e) => {
      const warnings = flaggedWarnings(e);
      if (warnings) setFlagged(warnings);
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
  const canSave = hidden ? false : secret ? true : key !== '' && !keyProblem && value !== '';

  function submit(e: FormEvent) {
    e.preventDefault();
    if (canSave) save.mutate();
  }

  return (
    <form onSubmit={submit} className="space-y-6">
      <FieldGroup>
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
          {save.isError && !flaggedWarnings(save.error) ? describeError(save.error) : null}
        </FieldError>
      </FieldGroup>
      <div className="flex items-center gap-2">
        {hidden ? null : (
          <Button type="submit" variant="primary" isDisabled={!canSave} isPending={save.isPending}>
            {flagged ? m.secrets_save_anyway() : secret ? m.common_save() : m.secrets_create()}
          </Button>
        )}
        <Button variant="ghost" onClick={onDone} isDisabled={save.isPending}>
          {hidden ? m.common_close() : m.common_cancel()}
        </Button>
        {mayDelete ? (
          <Button variant="danger" className="ms-auto" onClick={() => setConfirmDelete(true)}>
            {m.common_delete()}
          </Button>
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
          secret={secret}
          isOpen={confirmDelete}
          onOpenChange={setConfirmDelete}
          onDeleted={onDone}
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
