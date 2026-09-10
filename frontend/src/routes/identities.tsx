import { useCallback, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { CopyBox, CopyButton } from '@/components/Copy'
import { ConfirmDialog } from '@/components/Dialog'
import { Panel } from '@/components/Panel'
import { Button, Field, Problem, Table, Td, TextArea, Th } from '@/components/ui'
import {
  createIdentity,
  deleteIdentity,
  describeError,
  identitiesQueryOptions,
  patternPattern,
  rotateIdentity,
  statusQueryOptions,
  updateIdentity,
  type Identity,
  type IdentityCredentials,
} from '@/lib/api'
import { fullTime, parsePatterns, timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader } from '@/lib/header'

export const Route = createFileRoute('/identities')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(identitiesQueryOptions),
  pendingComponent: () => <p className="text-stone-500">Loading identities…</p>,
  errorComponent: ({ error }) => <Problem>{describeError(error)}</Problem>,
  component: IdentitiesPage,
})

type PanelState =
  | null
  | { mode: 'new' }
  | { mode: 'credentials'; creds: IdentityCredentials; why: 'created' | 'rotated' }

function IdentitiesPage() {
  const { data: identities } = useSuspenseQuery(identitiesQueryOptions)
  const [panel, setPanel] = useState<PanelState>(null)
  const closePanel = useCallback(() => setPanel(null), [])
  const showCredentials = (creds: IdentityCredentials, why: 'created' | 'rotated') =>
    setPanel({ mode: 'credentials', creds, why })
  useHeader([{ label: 'Identities' }])

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start gap-3">
        <p className="max-w-2xl text-[15px] leading-relaxed text-stone-500">
          A machine identity signs in with a client id and secret and can read the keys matching its
          allow patterns, and nothing else. <code className="font-mono text-[13px]">*</code> stands
          for any run of characters, including slashes.
        </p>
        <Button className="ml-auto" onClick={() => setPanel({ mode: 'new' })}>
          New identity
        </Button>
      </div>

      <Table>
        <thead>
          <tr className="border-b border-stone-200 dark:border-stone-800">
            <Th>Name</Th>
            <Th>Client id</Th>
            <Th>May read</Th>
            <Th>Last login</Th>
            <Th />
          </tr>
        </thead>
        <tbody>
          {identities.length === 0 ? (
            <tr>
              <Td colSpan={5} className="py-6 text-stone-500">
                No identities yet.
              </Td>
            </tr>
          ) : (
            identities.map((i) => (
              <IdentityRow
                key={i.id}
                identity={i}
                onRotated={(c) => showCredentials(c, 'rotated')}
              />
            ))
          )}
        </tbody>
      </Table>

      <Panel
        open={panel !== null}
        onClose={closePanel}
        locked={panel?.mode === 'credentials'}
        title={
          panel?.mode === 'credentials'
            ? panel.why === 'created'
              ? `${panel.creds.name} is ready`
              : `New secret for ${panel.creds.name}`
            : 'New identity'
        }
      >
        {panel?.mode === 'new' ? (
          <CreateForm onCreated={(c) => showCredentials(c, 'created')} onCancel={closePanel} />
        ) : panel?.mode === 'credentials' ? (
          <Credentials creds={panel.creds} onDone={closePanel} />
        ) : null}
      </Panel>
    </section>
  )
}

function IdentityRow({
  identity,
  onRotated,
}: {
  identity: Identity
  onRotated: (c: IdentityCredentials) => void
}) {
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState(false)
  const [confirm, setConfirm] = useState<null | 'rotate' | 'delete'>(null)
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['identities'] })

  const rotate = useMutation({
    mutationFn: () => rotateIdentity(identity.id),
    onSuccess: async (creds) => {
      setConfirm(null)
      await invalidate()
      onRotated(creds)
    },
  })
  const remove = useMutation({
    mutationFn: () => deleteIdentity(identity.id),
    onSuccess: async () => {
      setConfirm(null)
      await invalidate()
    },
  })

  if (editing) {
    return (
      <tr className="border-b border-stone-100 bg-stone-50 last:border-0 dark:border-stone-800/60 dark:bg-stone-900">
        <Td colSpan={5}>
          <EditForm identity={identity} onDone={() => setEditing(false)} />
        </Td>
      </tr>
    )
  }

  return (
    <tr className="border-b border-stone-100 last:border-0 dark:border-stone-800/60">
      <Td className="font-medium">{identity.name}</Td>
      <Td>
        <span className="inline-flex items-center gap-2">
          <code className="font-mono text-[13px] text-stone-600 dark:text-stone-400">
            {identity.clientId}
          </code>
          <CopyButton text={identity.clientId} />
        </span>
      </Td>
      <Td>
        <Patterns patterns={identity.allowPatterns} />
      </Td>
      <Td className="whitespace-nowrap text-stone-600 dark:text-stone-400">
        {identity.lastLoginAt ? (
          <time dateTime={identity.lastLoginAt} title={fullTime(identity.lastLoginAt)}>
            {timeAgo(identity.lastLoginAt)}
          </time>
        ) : (
          <span className="text-stone-400">never</span>
        )}
      </Td>
      <Td className="whitespace-nowrap text-right">
        <span className="inline-flex gap-1">
          <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
            Edit
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setConfirm('rotate')}>
            Rotate secret
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setConfirm('delete')}>
            Delete
          </Button>
        </span>
        <ConfirmDialog
          open={confirm === 'rotate'}
          onClose={() => setConfirm(null)}
          onConfirm={() => rotate.mutate()}
          title={`Rotate the secret for ${identity.name}?`}
          confirmLabel="Rotate secret"
          pending={rotate.isPending}
          error={rotate.error}
        >
          <p>
            The current client secret stops working at once and a new one is shown to you once.
            Tokens it already holds keep working for up to an hour.
          </p>
        </ConfirmDialog>
        <ConfirmDialog
          open={confirm === 'delete'}
          onClose={() => setConfirm(null)}
          onConfirm={() => remove.mutate()}
          title={`Delete ${identity.name}?`}
          confirmLabel="Delete"
          pending={remove.isPending}
          error={remove.error}
        >
          <p>Its tokens are revoked immediately. Anything using its credentials stops working.</p>
        </ConfirmDialog>
      </Td>
    </tr>
  )
}

function Patterns({ patterns }: { patterns: string[] }) {
  if (patterns.length === 0) return <span className="text-stone-400">nothing</span>
  return (
    <span className="flex flex-wrap gap-1">
      {patterns.map((p) => (
        <code
          key={p}
          className="rounded bg-stone-100 px-1.5 py-0.5 font-mono text-[13px] dark:bg-stone-800"
        >
          {p}
        </code>
      ))}
    </span>
  )
}

function patternsProblem(patterns: string[]): string | null {
  const bad = patterns.find((p) => !patternPattern.test(p))
  return bad
    ? `"${bad}" is not a valid pattern. Use letters, digits, _ . - and *, with / between segments.`
    : null
}

/** Inline edit of the name and patterns, inside the row. */
function EditForm({ identity, onDone }: { identity: Identity; onDone: () => void }) {
  const queryClient = useQueryClient()
  const [name, setName] = useState(identity.name)
  const [text, setText] = useState(identity.allowPatterns.join('\n'))
  const patterns = parsePatterns(text)
  const problem = patternsProblem(patterns)
  const update = useMutation({
    mutationFn: () => {
      const input: { name?: string; allowPatterns?: string[] } = {}
      if (name.trim() !== identity.name) input.name = name.trim()
      if (patterns.join('\n') !== identity.allowPatterns.join('\n')) input.allowPatterns = patterns
      return Object.keys(input).length
        ? updateIdentity(identity.id, input)
        : Promise.resolve(identity)
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['identities'] })
      onDone()
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!problem && name.trim()) update.mutate()
  }

  return (
    <form onSubmit={submit} className="grid max-w-2xl gap-4 py-1 sm:grid-cols-2">
      <Field
        label="Name"
        value={name}
        onChange={(e) => setName(e.target.value)}
        required
        autoFocus
        autoComplete="off"
      />
      <TextArea
        label="May read"
        hint="one pattern per line"
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={3}
        spellCheck={false}
        className="font-mono text-[14px]"
      />
      <div className="sm:col-span-2">
        <Problem>{problem ?? (update.isError ? describeError(update.error) : null)}</Problem>
      </div>
      <div className="flex gap-2 sm:col-span-2">
        <Button type="submit" size="sm" disabled={!!problem || !name.trim() || update.isPending}>
          {update.isPending ? 'Saving…' : 'Save'}
        </Button>
        <Button variant="secondary" size="sm" onClick={onDone} disabled={update.isPending}>
          Cancel
        </Button>
      </div>
    </form>
  )
}

function CreateForm({
  onCreated,
  onCancel,
}: {
  onCreated: (c: IdentityCredentials) => void
  onCancel: () => void
}) {
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [text, setText] = useState('')
  const patterns = parsePatterns(text)
  const problem = patternsProblem(patterns)
  const create = useMutation({
    mutationFn: () => createIdentity({ name: name.trim(), allowPatterns: patterns }),
    onSuccess: async (creds) => {
      await queryClient.invalidateQueries({ queryKey: ['identities'] })
      onCreated(creds)
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!problem && name.trim()) create.mutate()
  }

  return (
    <form onSubmit={submit} className="space-y-5">
      <Field
        label="Name"
        hint="jellyfin"
        value={name}
        onChange={(e) => setName(e.target.value)}
        required
        autoFocus
        autoComplete="off"
      />
      <TextArea
        label="May read"
        hint="one pattern per line"
        placeholder={'jellyfin/*\nshared/TZ'}
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={4}
        spellCheck={false}
        className="font-mono text-[14px]"
      />
      {patterns.length === 0 ? (
        <p className="text-sm text-stone-500">
          With no patterns the identity can sign in but read nothing. Patterns can be changed later.
        </p>
      ) : null}
      <Problem>{problem ?? (create.isError ? describeError(create.error) : null)}</Problem>
      <div className="flex gap-2">
        <Button type="submit" disabled={!!problem || !name.trim() || create.isPending}>
          {create.isPending ? 'Creating…' : 'Create identity'}
        </Button>
        <Button variant="secondary" onClick={onCancel} disabled={create.isPending}>
          Cancel
        </Button>
      </div>
    </form>
  )
}

/** The one time the secret is readable. Only its own button dismisses it. */
function Credentials({ creds, onDone }: { creds: IdentityCredentials; onDone: () => void }) {
  // The API origin is this page's origin unless the UI is served elsewhere
  // (HEARTHKEY_WEB_URL), in which case the server line is left to the reader.
  const status = useQuery(statusQueryOptions)
  const server = status.data && !status.data.webUrl ? window.location.origin : null
  const env = [
    server ? `HEARTHKEY_SERVER=${server}` : null,
    `HEARTHKEY_CLIENT_ID=${creds.clientId}`,
    `HEARTHKEY_CLIENT_SECRET=${creds.clientSecret}`,
  ]
    .filter(Boolean)
    .join('\n')
  return (
    <div className="space-y-5">
      <p className="text-[15px] leading-relaxed text-stone-600 dark:text-stone-300">
        Copy the client secret now. It is shown only this once; the server keeps a hash. If it is
        lost, rotate the identity to get a new one.
      </p>
      <CopyBox label="Client id" value={creds.clientId} />
      <CopyBox label="Client secret" value={creds.clientSecret} />
      <div>
        <div className="mb-1 flex items-center justify-between">
          <span className="text-sm font-medium">As environment variables</span>
          <CopyButton text={env} label="Copy all" />
        </div>
        <pre className="rounded-md border border-stone-300 bg-stone-50 p-3 font-mono text-[13px] break-all whitespace-pre-wrap select-all dark:border-stone-700 dark:bg-stone-900">
          {env}
        </pre>
      </div>
      <Button onClick={onDone}>I have saved it</Button>
    </div>
  )
}
