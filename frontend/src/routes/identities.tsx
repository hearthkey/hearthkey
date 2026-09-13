import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import {
  Badge,
  Button,
  CopyButton,
  CopyTextButton,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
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
  TextArea,
} from '@/components/primitive'
import { ConfirmDialog, CopyBox, PageHeader } from '@/components/platform'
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
import { useHeader, type Crumb } from '@/lib/header'
import { Rich } from '@/lib/i18n'
import { m } from '@/paraglide/messages'

export const Route = createFileRoute('/identities')({
  beforeLoad: ({ location }) => requireSession(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(identitiesQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: IdentitiesPage,
})

const crumbs: Crumb[] = [{ label: m.identities_title() }]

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
  useHeader(crumbs)

  return (
    <section className="space-y-4">
      <PageHeader
        title={m.identities_title()}
        description={
          <Rich
            text={m.identities_intro()}
            tags={{ code: (s) => <code className="font-mono text-[13px]">{s}</code> }}
          />
        }
      />
      <div className="flex justify-end">
        <Button variant="primary" onClick={() => setPanel({ mode: 'new' })}>
          <PlusIcon />
          {m.identities_new()}
        </Button>
      </div>

      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.identities_column_name()}</TableHead>
            <TableHead>{m.identities_column_client_id()}</TableHead>
            <TableHead>{m.identities_column_may_read()}</TableHead>
            <TableHead>{m.identities_column_last_login()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {identities.length === 0 ? (
            <TableEmpty colSpan={5}>{m.identities_empty()}</TableEmpty>
          ) : (
            identities.map((i) => (
              <IdentityRow
                key={i.id}
                identity={i}
                onRotated={(c) => showCredentials(c, 'rotated')}
              />
            ))
          )}
        </TableBody>
      </Table>

      <Sheet
        open={panel !== null}
        onOpenChange={(o) => !o && closePanel()}
        isDismissable={panel?.mode !== 'credentials'}
      >
        <SheetContent>
          <SheetHeader>
            <SheetTitle>
              {panel?.mode === 'credentials' ? (
                panel.why === 'created' ? (
                  <Rich
                    text={m.identities_credentials_created_title({ name: panel.creds.name })}
                    tags={{ name: (s) => s }}
                  />
                ) : (
                  <Rich
                    text={m.identities_credentials_rotated_title({ name: panel.creds.name })}
                    tags={{ name: (s) => s }}
                  />
                )
              ) : (
                m.identities_new()
              )}
            </SheetTitle>
            {panel?.mode === 'credentials' ? (
              <SheetDescription>{m.identities_credentials_description()}</SheetDescription>
            ) : null}
          </SheetHeader>
          <SheetBody>
            {panel?.mode === 'new' ? (
              <CreateForm onCreated={(c) => showCredentials(c, 'created')} onCancel={closePanel} />
            ) : panel?.mode === 'credentials' ? (
              <Credentials creds={panel.creds} onDone={closePanel} />
            ) : null}
          </SheetBody>
        </SheetContent>
      </Sheet>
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
  const [saved, setSaved] = useState(false)
  const [confirm, setConfirm] = useState<null | 'rotate' | 'delete'>(null)
  const invalidate = () => queryClient.invalidateQueries({ queryKey: ['identities'] })

  // The inline edit closes on save, so the row itself says it happened, briefly.
  useEffect(() => {
    if (!saved) return
    const timer = setTimeout(() => setSaved(false), 4_000)
    return () => clearTimeout(timer)
  }, [saved])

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
      <TableRow className="bg-container-hover hover:bg-container-hover">
        <TableCell colSpan={5}>
          <EditForm
            identity={identity}
            onDone={(changed) => {
              setEditing(false)
              if (changed) setSaved(true)
            }}
          />
        </TableCell>
      </TableRow>
    )
  }

  return (
    <TableRow>
      <TableCell className="font-medium">
        <span className="inline-flex items-center gap-2">
          {identity.name}
          {saved ? (
            <Badge variant="success" role="status">
              {m.identities_saved()}
            </Badge>
          ) : null}
        </span>
      </TableCell>
      <TableCell>
        <span className="inline-flex items-center gap-1">
          <code dir="ltr" className="font-mono text-[13px] text-label">
            {identity.clientId}
          </code>
          <CopyButton value={identity.clientId} />
        </span>
      </TableCell>
      <TableCell>
        <Patterns patterns={identity.allowPatterns} />
      </TableCell>
      <TableCell className="whitespace-nowrap text-label">
        {identity.lastLoginAt ? (
          <time dateTime={identity.lastLoginAt} title={fullTime(identity.lastLoginAt)}>
            {timeAgo(identity.lastLoginAt)}
          </time>
        ) : (
          <span className="text-muted">{m.identities_never()}</span>
        )}
      </TableCell>
      <TableCell variant="action">
        <span className="inline-flex gap-1">
          <Button variant="ghost" size="sm" onClick={() => setEditing(true)}>
            {m.identities_edit()}
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setConfirm('rotate')}>
            {m.identities_rotate()}
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setConfirm('delete')}>
            {m.common_delete()}
          </Button>
        </span>
        <ConfirmDialog
          isOpen={confirm === 'rotate'}
          onOpenChange={(o) => !o && setConfirm(null)}
          onConfirm={() => rotate.mutate()}
          title={
            <Rich
              text={m.identities_rotate_confirm_title({ name: identity.name })}
              tags={{ name: (s) => s }}
            />
          }
          description={m.identities_rotate_confirm_description()}
          confirmLabel={m.identities_rotate()}
          variant="primary"
          isPending={rotate.isPending}
          error={rotate.error}
        />
        <ConfirmDialog
          isOpen={confirm === 'delete'}
          onOpenChange={(o) => !o && setConfirm(null)}
          onConfirm={() => remove.mutate()}
          title={
            <Rich
              text={m.identities_delete_confirm_title({ name: identity.name })}
              tags={{ name: (s) => s }}
            />
          }
          description={m.identities_delete_confirm_description()}
          confirmLabel={m.common_delete()}
          isPending={remove.isPending}
          error={remove.error}
        />
      </TableCell>
    </TableRow>
  )
}

function Patterns({ patterns }: { patterns: string[] }) {
  if (patterns.length === 0) return <span className="text-muted">{m.identities_no_patterns()}</span>
  return (
    <span className="flex flex-wrap gap-1">
      {patterns.map((p) => (
        <Badge key={p} variant="code" dir="ltr">
          {p}
        </Badge>
      ))}
    </span>
  )
}

function patternsProblem(patterns: string[]): string | null {
  const bad = patterns.find((p) => !patternPattern.test(p))
  return bad ? m.identities_pattern_invalid({ pattern: bad }) : null
}

/**
 * Inline edit of the name and patterns, inside the row. `onDone` says
 * whether anything was written.
 */
function EditForm({
  identity,
  onDone,
}: {
  identity: Identity
  onDone: (changed: boolean) => void
}) {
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
      return Object.keys(input).length ? updateIdentity(identity.id, input) : Promise.resolve(null)
    },
    onSuccess: async (updated) => {
      if (updated) await queryClient.invalidateQueries({ queryKey: ['identities'] })
      onDone(updated !== null)
    },
  })

  function submit(e: FormEvent) {
    e.preventDefault()
    if (!problem && name.trim()) update.mutate()
  }

  return (
    <form onSubmit={submit} className="grid max-w-2xl gap-4 py-1 sm:grid-cols-2">
      <Field>
        <FieldLabel htmlFor={`name-${identity.id}`}>{m.identities_field_name()}</FieldLabel>
        <Input
          id={`name-${identity.id}`}
          value={name}
          onChange={(e) => setName(e.target.value)}
          required
          autoFocus
          autoComplete="off"
        />
      </Field>
      <Field>
        <FieldLabel htmlFor={`patterns-${identity.id}`} hint={m.identities_field_patterns_hint()}>
          {m.identities_field_patterns()}
        </FieldLabel>
        <TextArea
          id={`patterns-${identity.id}`}
          isMono
          dir="ltr"
          value={text}
          onChange={(e) => setText(e.target.value)}
          rows={3}
          spellCheck={false}
          isError={!!problem}
        />
      </Field>
      <div className="sm:col-span-2">
        <FieldError>{problem ?? (update.isError ? describeError(update.error) : null)}</FieldError>
      </div>
      <div className="flex gap-2 sm:col-span-2">
        <Button
          type="submit"
          variant="primary"
          size="sm"
          isDisabled={!!problem || !name.trim()}
          isPending={update.isPending}
        >
          {m.common_save()}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => onDone(false)}
          isDisabled={update.isPending}
        >
          {m.common_cancel()}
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
    <form onSubmit={submit} className="space-y-6">
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor="new-name" hint="jellyfin">
            {m.identities_field_name()}
          </FieldLabel>
          <Input
            id="new-name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
            autoFocus
            autoComplete="off"
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="new-patterns" hint={m.identities_field_patterns_hint()}>
            {m.identities_field_patterns()}
          </FieldLabel>
          <TextArea
            id="new-patterns"
            isMono
            dir="ltr"
            placeholder={'jellyfin/*\nshared/TZ'}
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={4}
            spellCheck={false}
            isError={!!problem}
          />
          {patterns.length === 0 ? (
            <FieldDescription>{m.identities_patterns_none_note()}</FieldDescription>
          ) : null}
        </Field>
        <FieldError>{problem ?? (create.isError ? describeError(create.error) : null)}</FieldError>
      </FieldGroup>
      <div className="flex gap-2">
        <Button
          type="submit"
          variant="primary"
          isDisabled={!!problem || !name.trim()}
          isPending={create.isPending}
        >
          {m.identities_create()}
        </Button>
        <Button variant="ghost" onClick={onCancel} isDisabled={create.isPending}>
          {m.common_cancel()}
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
      <CopyBox label={m.identities_credentials_client_id()} value={creds.clientId} />
      <CopyBox label={m.identities_credentials_client_secret()} value={creds.clientSecret} />
      <div>
        <div className="mb-1 flex items-center justify-between">
          <span className="text-sm font-medium">{m.identities_credentials_env_title()}</span>
          <CopyTextButton value={env} label={m.identities_credentials_copy_all()} />
        </div>
        <pre
          dir="ltr"
          className="rounded-md border border-border bg-container p-3 font-mono text-[13px] break-all whitespace-pre-wrap select-all"
        >
          {env}
        </pre>
      </div>
      <Button variant="primary" onClick={onDone}>
        {m.identities_credentials_done()}
      </Button>
    </div>
  )
}
