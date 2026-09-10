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
  describeError,
  getSecretValue,
  keyPattern,
  maxKeyLength,
  putSecret,
  secretHistoryQueryOptions,
  secretsQueryOptions,
  type Secret,
  type SecretVersion,
} from '@/lib/api'
import { fullTime, timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'

export const Route = createFileRoute('/secrets')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(secretsQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: SecretsPage,
})

type PanelState = null | { mode: 'new' } | { mode: 'edit'; key: string }

function SecretsPage() {
  const { data } = useSuspenseQuery(secretsQueryOptions)
  const [filter, setFilter] = useState('')
  const [panel, setPanel] = useState<PanelState>(null)
  const closePanel = useCallback(() => setPanel(null), [])

  const rows = useMemo(() => {
    const q = filter.trim()
    return q ? data.secrets.filter((s) => s.key.startsWith(q)) : data.secrets
  }, [data.secrets, filter])

  const editing = panel?.mode === 'edit' ? data.secrets.find((s) => s.key === panel.key) : undefined

  // The header shows the filter as a path: each segment narrows to itself.
  const crumbs: Crumb[] = [{ label: 'Secrets', onSelect: () => setFilter('') }]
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
  if (crumbs.length === 1) crumbs[0] = { label: 'Secrets' }
  useHeader(crumbs)

  return (
    <section className="space-y-4">
      <PageHeader
        title="Secrets"
        description={
          <>
            Every key holds one value, a comment and the history of the values before it. Group keys
            with slashes, as in <code className="font-mono text-[13px]">jellyfin/DB_PASSWORD</code>;
            identities are given prefixes to read, and the CLI turns a prefix into environment
            variables.
          </>
        }
      />
      <div className="flex flex-wrap items-center gap-3">
        <Input
          type="search"
          isMono
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter by prefix, e.g. jellyfin/"
          spellCheck={false}
          className="max-w-sm"
        />
        <span className="text-sm text-accent">
          {rows.length === data.secrets.length
            ? `${data.secrets.length} ${data.secrets.length === 1 ? 'key' : 'keys'}`
            : `${rows.length} of ${data.secrets.length} keys`}
        </span>
        <Button variant="primary" className="ml-auto" onClick={() => setPanel({ mode: 'new' })}>
          <PlusIcon />
          New secret
        </Button>
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Key</TableHead>
            <TableHead>Comment</TableHead>
            <TableHead variant="numeric">Version</TableHead>
            <TableHead>Updated</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.length === 0 ? (
            <TableEmpty colSpan={4}>
              {data.secrets.length === 0 ? 'No secrets yet.' : 'Nothing under that prefix.'}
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
          Showing the first {data.limit} keys. The CLI reaches the rest with a prefix.
        </p>
      ) : null}

      <Sheet open={panel !== null} onOpenChange={(o) => !o && closePanel()}>
        <SheetContent>
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'edit' ? <KeyName name={panel.key} /> : 'New secret'}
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
          className="text-left outline-none focus-visible:underline"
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
 * Create or edit. When editing, the value stays unfetched until revealed or
 * replaced; saving only a comment fetches the current value at that moment,
 * since a write always carries one.
 */
function SecretForm({ secret, onDone }: { secret?: Secret; onDone: () => void }) {
  const queryClient = useQueryClient()
  const [key, setKey] = useState(secret?.key ?? '')
  const [value, setValue] = useState('')
  const [loaded, setLoaded] = useState(false)
  const [comment, setComment] = useState(secret?.comment ?? '')
  const [revealing, setRevealing] = useState(false)
  const [revealError, setRevealError] = useState<unknown>(null)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [showHistory, setShowHistory] = useState(false)

  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['secrets'] })

  const save = useMutation({
    mutationFn: async () => {
      const k = key.trim()
      let v = value
      if (secret && !loaded && v === '') {
        v = (await getSecretValue(secret.key)).value
      }
      const input = secret && comment === secret.comment ? { value: v } : { value: v, comment }
      return putSecret(k, input)
    },
    onSuccess: async () => {
      await invalidate()
      onDone()
    },
  })
  const remove = useMutation({
    mutationFn: () => deleteSecret(secret!.key),
    onSuccess: async () => {
      await invalidate()
      onDone()
    },
  })

  async function reveal() {
    if (!secret || loaded) return
    setRevealing(true)
    setRevealError(null)
    try {
      setValue((await getSecretValue(secret.key)).value)
      setLoaded(true)
    } catch (e) {
      setRevealError(e)
      throw e
    } finally {
      setRevealing(false)
    }
  }

  const keyProblem =
    key === ''
      ? null
      : key.length > maxKeyLength
        ? `Keys are at most ${maxKeyLength} characters.`
        : !keyPattern.test(key)
          ? 'Letters, digits, _ . and -, with / between segments.'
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
              Key
            </FieldLabel>
            <Input
              id="key"
              isMono
              value={key}
              onChange={(e) => setKey(e.target.value)}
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
          label="Value"
          hint={secret ? 'leave blank to keep the current value' : undefined}
          value={value}
          onChange={(v) => {
            setValue(v)
            if (secret) setLoaded(true)
          }}
          onReveal={secret && !loaded ? reveal : undefined}
          isRevealing={revealing}
          error={revealError ? describeError(revealError) : null}
          placeholder={secret ? '••••••••' : undefined}
          autoFocus={!!secret}
        />
        <Field>
          <FieldLabel htmlFor="comment" hint="optional">
            Comment
          </FieldLabel>
          <Input
            id="comment"
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            autoComplete="off"
          />
        </Field>
        <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
      </FieldGroup>
      <div className="flex items-center gap-2">
        <Button type="submit" variant="primary" isDisabled={!canSave} isPending={save.isPending}>
          {secret ? 'Save' : 'Create'}
        </Button>
        <Button variant="ghost" onClick={onDone} isDisabled={save.isPending}>
          Cancel
        </Button>
        {secret ? (
          <Button variant="danger" className="ml-auto" onClick={() => setConfirmDelete(true)}>
            Delete
          </Button>
        ) : null}
      </div>

      {secret ? (
        <div className="border-t border-border pt-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-medium">
              History{' '}
              <span className="font-normal text-accent">
                {secret.version} {secret.version === 1 ? 'version' : 'versions'}
              </span>
            </h3>
            <Button variant="ghost" size="sm" onClick={() => setShowHistory((s) => !s)}>
              {showHistory ? 'Hide' : 'Show'}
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
          title={`Delete ${secret.key}?`}
          description="Anything reading it stops getting a value. Its history stays until the key is created again."
          confirmLabel="Delete"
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
        <span className="font-medium tabular-nums">v{entry.version}</span>
        {current ? <Badge variant="shaded">current</Badge> : null}
        <span className="text-accent">
          {entry.createdByName || `deleted ${entry.createdBy.type}`}
          {' · '}
          <time dateTime={entry.createdAt} title={fullTime(entry.createdAt)}>
            {timeAgo(entry.createdAt)}
          </time>
        </span>
        <span className="ml-auto flex items-center gap-1">
          {value === null ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => reveal.mutate()}
              isPending={reveal.isPending}
            >
              Reveal
            </Button>
          ) : (
            <>
              <CopyButton value={value} />
              <Button variant="ghost" size="sm" onClick={() => setValue(null)}>
                Hide
              </Button>
            </>
          )}
        </span>
      </div>
      <FieldError>{reveal.isError ? describeError(reveal.error) : null}</FieldError>
      {value !== null ? (
        <pre className="mt-2 max-h-40 overflow-auto rounded bg-foreground/5 p-2 font-mono text-[13px] break-all whitespace-pre-wrap">
          {value === '' ? <span className="text-muted">(empty)</span> : value}
        </pre>
      ) : null}
    </li>
  )
}
