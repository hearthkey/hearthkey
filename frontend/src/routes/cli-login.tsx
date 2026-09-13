import { useState } from 'react'
import { createFileRoute } from '@tanstack/react-router'
import { useMutation, useSuspenseQuery } from '@tanstack/react-query'
import { Button, CopyTextButton, FieldError, Spinner, TextArea } from '@/components/primitive'
import { AuthPanel, Ember } from '@/components/platform'
import {
  approveCliLogin,
  cliLoginQueryOptions,
  deliverToCli,
  denyCliLogin,
  describeError,
  type CliLogin,
} from '@/lib/api'
import { timeAgo } from '@/lib/format'
import { requireSession } from '@/lib/guard'
import { useHeader, type Crumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

const crumbs: Crumb[] = [{ label: m.cli_login_crumb() }]

export const Route = createFileRoute('/cli-login')({
  validateSearch: (search: Record<string, unknown>) => ({
    id: typeof search.id === 'string' ? search.id : '',
    port: Number.isInteger(Number(search.port)) ? Number(search.port) : 0,
  }),
  beforeLoad: ({ location }) => requireSession(location.href),
  loaderDeps: ({ search }) => ({ id: search.id }),
  loader: ({ context, deps }) => context.queryClient.ensureQueryData(cliLoginQueryOptions(deps.id)),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => (
    <AuthPanel title={m.cli_login_closed_title()}>
      <p className="text-[15px] leading-relaxed text-accent">{describeError(error)}</p>
    </AuthPanel>
  ),
  component: CliLoginPage,
})

type Outcome = { kind: 'delivered' } | { kind: 'undelivered'; token: string } | { kind: 'denied' }

function CliLoginPage() {
  useHeader(crumbs)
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
    return <AuthPanel title={m.cli_login_delivered_title()} intro={m.cli_login_delivered_intro()} />
  }
  if (outcome?.kind === 'undelivered') {
    return <Undelivered token={outcome.token} />
  }
  if (outcome?.kind === 'denied') {
    return <AuthPanel title={m.cli_login_denied_title()} intro={m.cli_login_denied_intro()} />
  }

  const busy = approve.isPending || deny.isPending
  const error = approve.error ?? deny.error
  return (
    <AuthPanel title={m.cli_login_title()} intro={m.cli_login_intro()}>
      <RequestSummary request={request} />
      <FieldError>{error ? describeError(error) : null}</FieldError>
      <div className="mt-6 flex items-center gap-3">
        <Button
          variant="primary"
          onClick={() => approve.mutate()}
          isPending={approve.isPending}
          isDisabled={busy}
          autoFocus
        >
          {m.cli_login_approve()}
        </Button>
        <Button
          variant="outline"
          onClick={() => deny.mutate()}
          isPending={deny.isPending}
          isDisabled={busy}
        >
          {m.cli_login_deny()}
        </Button>
        <span className="ms-auto">
          <Ember glow size="lg" />
        </span>
      </div>
    </AuthPanel>
  )
}

function RequestSummary({ request }: { request: CliLogin }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-[15px]">
      <dt className="text-accent">{m.cli_login_terminal()}</dt>
      <dd className="font-mono">{request.label || m.cli_login_unnamed()}</dd>
      <dt className="text-accent">{m.cli_login_started()}</dt>
      <dd>
        <time dateTime={request.createdAt}>{timeAgo(request.createdAt)}</time>
      </dd>
    </dl>
  )
}

function Undelivered({ token }: { token: string }) {
  const [shown, setShown] = useState(false)
  return (
    <AuthPanel title={m.cli_login_undelivered_title()} intro={m.cli_login_undelivered_intro()}>
      {shown ? (
        <div className="space-y-3">
          <TextArea
            readOnly
            isMono
            dir="ltr"
            value={token}
            rows={3}
            onFocus={(e) => e.currentTarget.select()}
            className="resize-none break-all"
          />
          <CopyTextButton value={token} label={m.cli_login_copy_token()} />
        </div>
      ) : (
        <Button variant="outline" onClick={() => setShown(true)}>
          {m.cli_login_show_token()}
        </Button>
      )}
    </AuthPanel>
  )
}
