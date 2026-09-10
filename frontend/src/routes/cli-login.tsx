import { useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery } from '@tanstack/react-query'
import { AuthPanel, Button, Ember, Problem } from '@/components/ui'
import {
  ApiError,
  approveCliLogin,
  cliLoginQueryOptions,
  deliverToCli,
  denyCliLogin,
  type CliLogin,
} from '@/lib/api'
import { requireSession } from '@/lib/guard'
import { useHeader } from '@/lib/header'

export const Route = createFileRoute('/cli-login')({
  validateSearch: (search: Record<string, unknown>) => ({
    id: typeof search.id === 'string' ? search.id : '',
    port: Number.isInteger(Number(search.port)) ? Number(search.port) : 0,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({ id: search.id }),
  loader: ({ context, deps }) => context.queryClient.ensureQueryData(cliLoginQueryOptions(deps.id)),
  pendingComponent: () => <p className="text-stone-500">Looking up the request…</p>,
  errorComponent: ({ error }) => (
    <AuthPanel title="This login request is no longer open">
      <p className="text-[15px] leading-relaxed text-stone-500">
        {error instanceof ApiError && error.status === 404
          ? 'It may have expired, or already been decided. Run the login command again in your terminal to get a fresh link.'
          : error instanceof Error
            ? error.message
            : String(error)}
      </p>
    </AuthPanel>
  ),
  component: CliLoginPage,
})

type Outcome = { kind: 'delivered' } | { kind: 'undelivered'; token: string } | { kind: 'denied' }

function CliLoginPage() {
  useHeader([{ label: 'Authorize a terminal' }])
  const { id, port } = Route.useSearch()
  const { data: request } = useSuspenseQuery(cliLoginQueryOptions(id))
  const [outcome, setOutcome] = useState<Outcome | null>(null)

  const approve = useMutation({
    mutationFn: async () => {
      const session = await approveCliLogin(id)
      const delivered = port > 0 && (await deliverToCli(port, id, session.token))
      return delivered
        ? { kind: 'delivered' as const }
        : { kind: 'undelivered' as const, token: session.token }
    },
    onSuccess: setOutcome,
  })
  const deny = useMutation({
    mutationFn: () => denyCliLogin(id),
    onSuccess: () => setOutcome({ kind: 'denied' }),
  })

  if (outcome?.kind === 'delivered') {
    return (
      <AuthPanel
        title="Return to your terminal"
        intro="The command line is signed in and has carried on."
      />
    )
  }
  if (outcome?.kind === 'undelivered') {
    return <Undelivered token={outcome.token} />
  }
  if (outcome?.kind === 'denied') {
    return (
      <AuthPanel title="Request denied" intro="The terminal was told no. Nothing was signed in." />
    )
  }

  const busy = approve.isPending || deny.isPending
  const error = approve.error ?? deny.error
  return (
    <AuthPanel
      title="Authorize this terminal?"
      intro="A command line asked to sign in as you. Approve it only if you just ran the login command yourself."
    >
      <RequestSummary request={request} />
      <Problem>
        {error instanceof ApiError && error.code === 'already_decided'
          ? 'This request was already decided elsewhere.'
          : error instanceof Error
            ? error.message
            : null}
      </Problem>
      <div className="mt-6 flex items-center gap-3">
        <Button onClick={() => approve.mutate()} disabled={busy} autoFocus>
          {approve.isPending ? 'Approving…' : 'Approve'}
        </Button>
        <Button variant="secondary" onClick={() => deny.mutate()} disabled={busy}>
          Deny
        </Button>
        <span className="ml-auto">
          <Ember glow size="lg" />
        </span>
      </div>
    </AuthPanel>
  )
}

function RequestSummary({ request }: { request: CliLogin }) {
  const started = new Date(request.createdAt)
  const age = Math.max(0, Math.round((Date.now() - started.getTime()) / 1000))
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-[15px]">
      <dt className="text-stone-500">Terminal</dt>
      <dd className="font-mono">{request.label || 'unnamed'}</dd>
      <dt className="text-stone-500">Started</dt>
      <dd>
        {age < 5
          ? 'just now'
          : age < 120
            ? `${age} seconds ago`
            : `${Math.round(age / 60)} minutes ago`}
      </dd>
    </dl>
  )
}

function Undelivered({ token }: { token: string }) {
  const [shown, setShown] = useState(false)
  const [copied, setCopied] = useState(false)

  async function copy() {
    await navigator.clipboard.writeText(token)
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }

  return (
    <AuthPanel
      title="Approved, but your terminal could not be reached"
      intro="That is expected when the command line runs on another machine. It will collect this sign-in from the server by itself within a few seconds. If it does not, paste the token below into the terminal."
    >
      {shown ? (
        <div className="space-y-3">
          <textarea
            readOnly
            value={token}
            rows={3}
            onFocus={(e) => e.currentTarget.select()}
            className="block w-full resize-none rounded-md border border-stone-300 bg-white p-3 font-mono text-sm break-all dark:border-stone-700 dark:bg-stone-900"
          />
          <Button variant="secondary" onClick={copy}>
            {copied ? 'Copied' : 'Copy token'}
          </Button>
        </div>
      ) : (
        <Button variant="secondary" onClick={() => setShown(true)}>
          Show the token
        </Button>
      )}
    </AuthPanel>
  )
}
