import { useCallback, useDeferredValue, useMemo, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  useSuspenseQuery,
} from '@tanstack/react-query'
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
  putSecret,
  secretHistoryQueryOptions,
  secretsQueryOptions,
  type ErrorBody,
  type Secret,
  type SecretVersion,
} from '@/lib/api'
import { fullTime, timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { Rich } from '@/lib/i18n'
import { m } from '@/paraglide/messages'

export const Route = createFileRoute('/secrets')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(secretsQueryOptions()),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: SecretsPage,
})

type PanelState = null | { mode: 'new' } | { mode: 'edit'; key: string }

function SecretsPage() {
  // The full list came with the route; a prefix asks the server for a
  // narrower one, so the filter reaches keys past the row cap. The previous
  // rows stay on screen while the next answer is on its way.
  const { data: all } = useSuspenseQuery(secretsQueryOptions())
  const [filter, setFilter] = useState('')
  const prefix = useDeferredValue(filter.trim())
  const filtered = useQuery({
    ...secretsQueryOptions(prefix),
    enabled: prefix !== '',
    placeholderData: keepPreviousData,
  })
  const data = prefix === '' ? all : (filtered.data ?? all)
  const rows = useMemo(
    () => (prefix === '' ? data.secrets : data.secrets.filter((s) => s.key.startsWith(prefix))),
    [data.secrets, prefix],
  )
  const [panel, setPanel] = useState<PanelState>(null)
  const closePanel = useCallback(() => setPanel(null), [])

  const editing = panel?.mode === 'edit' ? rows.find((s) => s.key === panel.key) : undefined

  // The header shows the filter as a path: each segment narrows to itself.
  const crumbs = useMemo(() => {
    const crumbs: Crumb[] = [{ label: m.secrets_title(), onSelect: () => setFilter('') }]
    const segments = filter.trim().split('/')
    const last = segments.pop() ?? ''
    segments.forEach((seg, i) => {
      const prefix = segments.slice(0, i + 1).join('/') + '/'
      crumbs.push({
        label: <code className="font-mono text-[13px]">{seg}/</code>,
        onSelect: () => setFilter(prefix),
      })
    })
    if (last) crumbs.push({ label: <code className="font-mono text-[13px]">{last}…</code> })
    if (crumbs.length === 1) crumbs[0] = { label: m.secrets_title() }
    return crumbs
  }, [filter])
  useHeader(crumbs)

  return (
    <section className="space-y-4">
      <PageHeader
        title={m.secrets_title()}
        description={
          <Rich
            text={m.secrets_intro({ example: 'jellyfin/DB_PASSWORD' })}
            tags={{ code: (s) => <code className="font-mono text-[13px]">{s}</code> }}
          />
        }
      />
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
        <span className="text-sm text-accent" aria-busy={filtered.isFetching || undefined}>
          {prefix === ''
            ? all.truncated
              ? m.secrets_count_truncated({ limit: all.limit })
              : m.secrets_count({ count: all.secrets.length })
            : m.secrets_count_filtered({
                shown: data.truncated ? `${data.limit}+` : rows.length,
                total: all.truncated ? `${all.limit}+` : all.secrets.length,
              })}
        </span>
        <Button variant="primary" className="ms-auto" onClick={() => setPanel({ mode: 'new' })}>
          <PlusIcon />
          {m.secrets_new()}
        </Button>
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
              {all.secrets.length === 0 ? m.secrets_empty() : m.secrets_empty_filtered()}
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
      {data.truncated ? (
        <p className="text-sm text-accent">
          {prefix
            ? m.secrets_showing_first_under_prefix({ limit: data.limit })
            : m.secrets_showing_first({ limit: data.limit })}
        </p>
      ) : null}

      <Sheet open={panel !== null} onOpenChange={(o) => !o && closePanel()}>
        <SheetContent initialFocus="panel">
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'edit' ? <KeyName name={panel.key} /> : m.secrets_new()}
            </SheetTitle>
          </SheetHeader>
          <SheetBody>
            {panel?.mode === 'new' ? (
              <SecretForm onDone={closePanel} />
            ) : panel?.mode === 'edit' && editing ? (
              <SecretForm secret={editing} onDone={closePanel} />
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
function SecretForm({ secret, onDone }: { secret?: Secret; onDone: () => void }) {
  const queryClient = useQueryClient()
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

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['secrets'] })

  const save = useMutation({
    mutationFn: async () => {
      const k = key.trim()
      let v = value
      if (secret && !loaded && v === '') {
        v = (await getSecretValue(secret.key)).value
      }
      const input = secret && comment === secret.comment ? { value: v } : { value: v, comment }
      return putSecret(k, flagged ? { ...input, acknowledgeWarnings: true } : input)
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
    mutationFn: () => deleteSecret(secret!.key),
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
      setValue((await getSecretValue(secret.key)).value)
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
            <FieldLabel htmlFor="key" hint="jellyfin/DB_PASSWORD">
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
        {secret ? (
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
          {showHistory ? <History secretKey={secret.key} /> : null}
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

function History({ secretKey }: { secretKey: string }) {
  const history = useQuery(secretHistoryQueryOptions(secretKey))
  if (history.isPending) return <Spinner className="mt-3 text-accent" />
  if (history.isError) return <FieldError>{describeError(history.error)}</FieldError>
  return (
    <ol className="mt-3 space-y-2">
      {history.data.versions.map((v) => (
        <HistoryEntry
          key={v.version}
          secretKey={secretKey}
          entry={v}
          current={v.version === history.data.currentVersion}
        />
      ))}
    </ol>
  )
}

function HistoryEntry({
  secretKey,
  entry,
  current,
}: {
  secretKey: string
  entry: SecretVersion
  current: boolean
}) {
  const [value, setValue] = useState<string | null>(null)
  const reveal = useMutation({
    mutationFn: () => getSecretValue(secretKey, entry.version),
    onSuccess: (v) => setValue(v.value),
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
