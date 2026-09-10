import { useCallback, useMemo, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { ConfirmDialog } from '@/components/Dialog'
import { Panel } from '@/components/Panel'
import { SecretField } from '@/components/SecretField'
import { CopyButton } from '@/components/Copy'
import {
  Button,
  Field,
  KeyName,
  PageSummary,
  Problem,
  Table,
  Td,
  Th,
  inputClass,
} from '@/components/ui'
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
import { fullTime, splitKey, timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'

export const Route = createFileRoute('/secrets')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(secretsQueryOptions),
  pendingComponent: () => <p className="text-stone-500">Loading secrets…</p>,
  errorComponent: ({ error }) => <Problem>{describeError(error)}</Problem>,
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
      <PageSummary title="Secrets">
        Every key holds one value, a comment and the history of the values before it. Group keys
        with slashes, as in <code className="font-mono text-[13px]">jellyfin/DB_PASSWORD</code>;
        identities are given prefixes to read, and the CLI turns a prefix into environment
        variables.
      </PageSummary>
      <div className="flex flex-wrap items-center gap-3">
        <input
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter by prefix, e.g. jellyfin/"
          spellCheck={false}
          className={`${inputClass} max-w-sm font-mono text-[14px]`}
        />
        <span className="text-sm text-stone-500">
          {rows.length === data.secrets.length
            ? `${data.secrets.length} ${data.secrets.length === 1 ? 'key' : 'keys'}`
            : `${rows.length} of ${data.secrets.length} keys`}
        </span>
        <Button className="ml-auto" onClick={() => setPanel({ mode: 'new' })}>
          New secret
        </Button>
      </div>

      <Table>
        <thead>
          <tr className="border-b border-stone-200 dark:border-stone-800">
            <Th>Key</Th>
            <Th>Comment</Th>
            <Th className="text-right">Version</Th>
            <Th>Updated</Th>
          </tr>
        </thead>
        <tbody>
          {rows.length === 0 ? (
            <tr>
              <Td colSpan={4} className="py-6 text-stone-500">
                {data.secrets.length === 0 ? 'No secrets yet.' : 'Nothing under that prefix.'}
              </Td>
            </tr>
          ) : (
            rows.map((s) => (
              <SecretRow
                key={s.key}
                secret={s}
                onOpen={() => setPanel({ mode: 'edit', key: s.key })}
              />
            ))
          )}
        </tbody>
      </Table>
      {data.truncated ? (
        <p className="text-sm text-stone-500">
          Showing the first {data.limit} keys. The CLI reaches the rest with a prefix.
        </p>
      ) : null}

      <Panel
        open={panel !== null}
        onClose={closePanel}
        title={panel?.mode === 'edit' ? <KeyName {...keyParts(panel.key)} /> : 'New secret'}
      >
        {panel?.mode === 'new' ? (
          <SecretForm onDone={closePanel} />
        ) : panel?.mode === 'edit' && editing ? (
          <SecretForm secret={editing} onDone={closePanel} />
        ) : null}
      </Panel>
    </section>
  )
}

function keyParts(key: string) {
  const [path, name] = splitKey(key)
  return { path, name }
}

function SecretRow({ secret, onOpen }: { secret: Secret; onOpen: () => void }) {
  return (
    <tr
      onClick={onOpen}
      className="cursor-pointer border-b border-stone-100 last:border-0 hover:bg-stone-50 dark:border-stone-800/60 dark:hover:bg-stone-900"
    >
      <Td>
        <button
          type="button"
          onClick={onOpen}
          className="text-left outline-none focus-visible:underline"
        >
          <KeyName {...keyParts(secret.key)} />
        </button>
      </Td>
      <Td className="max-w-md truncate text-stone-600 dark:text-stone-400">{secret.comment}</Td>
      <Td className="text-right tabular-nums text-stone-600 dark:text-stone-400">
        {secret.version}
      </Td>
      <Td className="whitespace-nowrap text-stone-600 dark:text-stone-400">
        <time dateTime={secret.updatedAt} title={fullTime(secret.updatedAt)}>
          {timeAgo(secret.updatedAt)}
        </time>
      </Td>
    </tr>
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
    <form onSubmit={submit} className="space-y-5">
      {secret ? null : (
        <Field
          label="Key"
          hint="jellyfin/DB_PASSWORD"
          value={key}
          onChange={(e) => setKey(e.target.value)}
          autoFocus
          required
          spellCheck={false}
          autoComplete="off"
          className="font-mono text-[14px]"
        />
      )}
      {keyProblem ? <Problem>{keyProblem}</Problem> : null}
      <SecretField
        label="Value"
        hint={secret ? 'leave blank to keep the current value' : undefined}
        value={value}
        onChange={(v) => {
          setValue(v)
          if (secret) setLoaded(true)
        }}
        onReveal={secret && !loaded ? reveal : undefined}
        revealing={revealing}
        placeholder={secret ? '••••••••' : undefined}
        autoFocus={!!secret}
      />
      {revealError ? <Problem>{describeError(revealError)}</Problem> : null}
      <Field
        label="Comment"
        hint="optional"
        value={comment}
        onChange={(e) => setComment(e.target.value)}
        autoComplete="off"
      />
      <Problem>{save.isError ? describeError(save.error) : null}</Problem>
      <div className="flex items-center gap-2">
        <Button type="submit" disabled={!canSave || save.isPending}>
          {save.isPending ? 'Saving…' : secret ? 'Save' : 'Create'}
        </Button>
        <Button variant="secondary" onClick={onDone} disabled={save.isPending}>
          Cancel
        </Button>
        {secret ? (
          <Button variant="danger" className="ml-auto" onClick={() => setConfirmDelete(true)}>
            Delete
          </Button>
        ) : null}
      </div>

      {secret ? (
        <div className="border-t border-stone-200 pt-5 dark:border-stone-800">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-medium">
              History{' '}
              <span className="font-normal text-stone-500">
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
          open={confirmDelete}
          onClose={() => setConfirmDelete(false)}
          onConfirm={() => remove.mutate()}
          title={`Delete ${secret.key}?`}
          confirmLabel="Delete"
          pending={remove.isPending}
          error={remove.error}
        >
          <p>
            Anything reading it stops getting a value. Its history stays until the key is created
            again.
          </p>
        </ConfirmDialog>
      ) : null}
    </form>
  )
}

function History({ secretKey }: { secretKey: string }) {
  const history = useQuery(secretHistoryQueryOptions(secretKey))
  if (history.isPending) return <p className="mt-3 text-sm text-stone-500">Loading…</p>
  if (history.isError) return <Problem>{describeError(history.error)}</Problem>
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
    <li className="rounded-md border border-stone-200 px-3 py-2 text-sm dark:border-stone-800">
      <div className="flex items-center gap-3">
        <span className="font-medium tabular-nums">
          v{entry.version}
          {current ? <span className="ml-1.5 font-normal text-stone-500">current</span> : null}
        </span>
        <span className="text-stone-500">
          {entry.createdByName || `deleted ${entry.createdBy.type}`}
          {' · '}
          <time dateTime={entry.createdAt} title={fullTime(entry.createdAt)}>
            {timeAgo(entry.createdAt)}
          </time>
        </span>
        <span className="ml-auto">
          {value === null ? (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => reveal.mutate()}
              disabled={reveal.isPending}
            >
              {reveal.isPending ? 'Loading…' : 'Reveal'}
            </Button>
          ) : (
            <span className="flex gap-1">
              <CopyButton text={value} />
              <Button variant="ghost" size="sm" onClick={() => setValue(null)}>
                Hide
              </Button>
            </span>
          )}
        </span>
      </div>
      {reveal.isError ? <Problem>{describeError(reveal.error)}</Problem> : null}
      {value !== null ? (
        <pre className="mt-2 max-h-40 overflow-auto rounded bg-stone-50 p-2 font-mono text-[13px] break-all whitespace-pre-wrap dark:bg-stone-900">
          {value === '' ? <span className="text-stone-400">(empty)</span> : value}
        </pre>
      ) : null}
    </li>
  )
}
