import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import {
  Badge,
  Button,
  CopyButton,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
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
} from '@/components/primitive'
import { ConfirmDialog, KeyName, PageHeader, SecretField } from '@/components/platform'
import {
  deleteSecret,
  describeCode,
  describeError,
  flaggedWarnings,
  getSecretValue,
  keyWildcard,
  maxKeyLength,
  permissionsQueryOptions,
  putSecret,
  secretHistoryQueryOptions,
  secretsKey,
  secretsQueryOptions,
  type ErrorBody,
  type Secret,
  type SecretsIn,
  type SecretVersion,
} from '@/lib/api'
import { can } from '@/lib/can'
import { fullTime, timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { Rich } from '@/lib/i18n'
import { m } from '@/paraglide/messages'

/** The folder the address names: the splat, or the environment's root. */
const folderPath = (splat: string | undefined) => {
  const trimmed = (splat ?? '').replace(/^\/+|\/+$/g, '')
  return trimmed === '' ? '/' : '/' + trimmed
}

export const Route = createFileRoute('/projects/$project/secrets/$env/$')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context, params }) =>
    context.queryClient.ensureQueryData(
      secretsQueryOptions({
        project: params.project,
        env: params.env,
        path: folderPath(params._splat),
      }),
    ),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: SecretsPage,
})

type PanelState = null | { mode: 'new' } | { mode: 'edit'; key: string }

function SecretsPage() {
  const params = Route.useParams()
  const where: SecretsIn = useMemo(
    () => ({ project: params.project, env: params.env, path: folderPath(params._splat) }),
    [params.project, params.env, params._splat],
  )
  const { data } = useSuspenseQuery(secretsQueryOptions(where))
  // The caller's own rules, loaded by the project layout. They decide which
  // controls are offered here; the server decides what is allowed.
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project))
  const mayCreate = can(permissions.permissions, 'secrets', 'create', {
    environment: where.env,
    secretPath: where.path,
  })
  const [filter, setFilter] = useState('')
  const needle = filter.trim()
  const rows = useMemo(
    () => (needle === '' ? data.secrets : data.secrets.filter((s) => s.key.includes(needle))),
    [data.secrets, needle],
  )
  const [panel, setPanel] = useState<PanelState>(null)
  const closePanel = useCallback(() => setPanel(null), [])

  const editing = panel?.mode === 'edit' ? rows.find((s) => s.key === panel.key) : undefined

  // The project's own crumb comes from the layout route; this page adds where
  // in the project it is.
  const crumbs = useMemo(() => {
    const crumbs: Crumb[] = [
      { label: m.secrets_title() },
      { label: <bdi dir="ltr">{where.env}</bdi> },
    ]
    if (where.path !== '/') {
      crumbs.push({ label: <bdi dir="ltr">{where.path}</bdi> })
    }
    return crumbs
  }, [where])
  useHeader(crumbs)

  return (
    <section className="space-y-4">
      <PageHeader title={m.secrets_title()} description={m.secrets_intro()} />
      <div className="flex flex-wrap items-center gap-3">
        <Input
          type="search"
          isMono
          dir="ltr"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder={m.secrets_filter_placeholder()}
          spellCheck={false}
          className="max-w-sm"
        />
        <span className="text-sm text-accent">
          {needle === ''
            ? m.secrets_count({ count: data.secrets.length })
            : m.secrets_count_filtered({ shown: rows.length, total: data.secrets.length })}
        </span>
        {mayCreate ? (
          <Button variant="primary" className="ms-auto" onClick={() => setPanel({ mode: 'new' })}>
            <PlusIcon />
            {m.secrets_new()}
          </Button>
        ) : null}
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.secrets_column_key()}</TableHead>
            <TableHead>{m.secrets_column_comment()}</TableHead>
            <TableHead variant="numeric">{m.secrets_column_version()}</TableHead>
            <TableHead>{m.secrets_column_updated()}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.length === 0 ? (
            <TableEmpty colSpan={4}>
              {data.secrets.length === 0 ? m.secrets_empty() : m.secrets_empty_filtered()}
            </TableEmpty>
          ) : (
            rows.map((s) => (
              <SecretRow
                key={s.key}
                secret={s}
                onOpen={() => setPanel({ mode: 'edit', key: s.key })}
              />
            ))
          )}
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
              <SecretForm where={where} onDone={closePanel} />
            ) : panel?.mode === 'edit' && editing ? (
              <SecretForm where={where} secret={editing} onDone={closePanel} />
            ) : null}
          </SheetBody>
        </SheetContent>
      </Sheet>
    </section>
  )
}

function SecretRow({ secret, onOpen }: { secret: Secret; onOpen: () => void }) {
  return (
    <TableRow onClick={onOpen}>
      <TableCell>
        <button
          type="button"
          onClick={onOpen}
          className="text-start outline-none focus-visible:underline"
        >
          <KeyName name={secret.key} />
        </button>
      </TableCell>
      <TableCell isTruncatable className="text-label">
        {secret.comment}
      </TableCell>
      <TableCell variant="numeric" className="text-label">
        {secret.version}
      </TableCell>
      <TableCell className="whitespace-nowrap text-label">
        <time dateTime={secret.updatedAt} title={fullTime(secret.updatedAt)}>
          {timeAgo(secret.updatedAt)}
        </time>
      </TableCell>
    </TableRow>
  )
}

/**
 * Create or edit. When editing, the value stays unfetched until the field is
 * focused; saving only a comment fetches the current value at that moment,
 * since a write always carries one.
 */
function SecretForm({
  where,
  secret,
  onDone,
}: {
  where: SecretsIn
  secret?: Secret
  onDone: () => void
}) {
  const queryClient = useQueryClient()
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(where.project))
  const mayDelete =
    !!secret &&
    can(permissions.permissions, 'secrets', 'delete', {
      environment: where.env,
      secretPath: where.path,
      secretName: secret.key,
    })
  const [key, setKey] = useState(secret?.key ?? '')
  const [value, setValue] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [comment, setComment] = useState(secret?.comment ?? '')
  const [loading, setLoading] = useState(false)
  const [loadError, setLoadError] = useState<unknown>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [showHistory, setShowHistory] = useState(false)
  // The findings the server wants acknowledged before it writes this key;
  // the next save carries the acknowledgement. Editing the key starts over.
  const [flagged, setFlagged] = useState<ErrorBody[] | null>(null)

  const invalidate = () => queryClient.invalidateQueries({ queryKey: secretsKey(where.project) })

  const save = useMutation({
    mutationFn: async () => {
      const k = key.trim()
      let v = value
      if (secret && !loaded && v === '') {
        v = (await getSecretValue(where, secret.key)).value ?? ''
      }
      const input = secret && comment === secret.comment ? { value: v } : { value: v, comment }
      return putSecret(where, k, flagged ? { ...input, acknowledgeWarnings: true } : input)
    },
    onSuccess: async () => {
      await invalidate()
      onDone()
    },
    onError: (e) => {
      const warnings = flaggedWarnings(e)
      if (warnings) setFlagged(warnings)
    },
  })
  const remove = useMutation({
    mutationFn: () => deleteSecret(where, secret!.key),
    onSuccess: async () => {
      await invalidate()
      onDone()
    },
  })

  async function load() {
    if (!secret || loaded) return
    setLoading(true)
    setLoadError(null)
    try {
      setValue((await getSecretValue(where, secret.key)).value ?? '')
      setLoaded(true)
    } catch (e) {
      setLoadError(e)
      throw e
    } finally {
      setLoading(false)
    }
  }

  const keyProblem =
    key === ''
      ? null
      : key.length > maxKeyLength
        ? m.secrets_key_too_long({ max: maxKeyLength })
        : key.includes(keyWildcard)
          ? m.secrets_key_wildcard()
          : null
  const canSave = secret ? true : key !== '' && !keyProblem && value !== ''

  function submit(e: FormEvent) {
    e.preventDefault()
    if (canSave) save.mutate()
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
                setKey(e.target.value)
                setFlagged(null)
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
        <SecretField
          label={m.secrets_field_value()}
          hint={secret ? m.secrets_field_value_hint() : undefined}
          value={value}
          onChange={(v) => {
            setValue(v)
            if (secret) setLoaded(true)
          }}
          onLoad={secret ? load : undefined}
          isLoading={loading}
          error={loadError ? describeError(loadError) : null}
        />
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
        <Button type="submit" variant="primary" isDisabled={!canSave} isPending={save.isPending}>
          {flagged ? m.secrets_save_anyway() : secret ? m.common_save() : m.secrets_create()}
        </Button>
        <Button variant="ghost" onClick={onDone} isDisabled={save.isPending}>
          {m.common_cancel()}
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
          {showHistory ? <History where={where} secretKey={secret.key} /> : null}
        </div>
      ) : null}

      {secret ? (
        <ConfirmDialog
          isOpen={confirmDelete}
          onOpenChange={setConfirmDelete}
          onConfirm={() => remove.mutate()}
          title={
            <Rich
              text={m.secrets_delete_confirm_title({ key: secret.key })}
              tags={{ key: (s) => s }}
            />
          }
          description={m.secrets_delete_confirm_description()}
          confirmLabel={m.common_delete()}
          isPending={remove.isPending}
          error={remove.error}
        />
      ) : null}
    </form>
  )
}

function History({ where, secretKey }: { where: SecretsIn; secretKey: string }) {
  const history = useQuery(secretHistoryQueryOptions(where, secretKey))
  if (history.isPending) return <Spinner className="mt-3 text-accent" />
  if (history.isError) return <FieldError>{describeError(history.error)}</FieldError>
  return (
    <ol className="mt-3 space-y-2">
      {history.data.versions.map((v) => (
        <HistoryEntry
          key={v.version}
          where={where}
          secretKey={secretKey}
          entry={v}
          current={v.version === history.data.currentVersion}
        />
      ))}
    </ol>
  )
}

function HistoryEntry({
  where,
  secretKey,
  entry,
  current,
}: {
  where: SecretsIn
  secretKey: string
  entry: SecretVersion
  current: boolean
}) {
  const [value, setValue] = useState<string | null>(null)
  const reveal = useMutation({
    mutationFn: () => getSecretValue(where, secretKey, entry.version),
    onSuccess: (v) => setValue(v.value ?? ''),
  })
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
          {value === null ? (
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
  )
}
