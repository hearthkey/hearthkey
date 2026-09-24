import { useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useMutation, useSuspenseQuery } from '@tanstack/react-query';
import {
  Button,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive';
import { AuthPanel, Ember, noAutofill } from '@/components/platform';
import { approveCliLogin, cliLoginQueryOptions, denyCliLogin, describeError } from '@/lib/api';
import type { CliLogin } from '@/lib/api';
import { timeAgo } from '@/lib/format';
import { requireSession } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

const crumbs: Crumb[] = [{ label: m.cli_login_crumb() }];

export const Route = createFileRoute('/cli-login')({
  validateSearch: (search: Record<string, unknown>) => ({
    id: typeof search.id === 'string' ? search.id : '',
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
});

type Outcome = 'approved' | 'denied';

/**
 * The device-flow half of `hk login`. The link only names the request; what
 * approves it is the code the terminal printed, typed here, so a link sent
 * by someone else is worth nothing on its own. The page shows what the server
 * observed about the request beside what the terminal claimed about itself.
 */
function CliLoginPage() {
  useHeader(crumbs);
  const { id } = Route.useSearch();
  const { data: request } = useSuspenseQuery(cliLoginQueryOptions(id));
  const [code, setCode] = useState('');
  const [outcome, setOutcome] = useState<Outcome | null>(null);

  const approve = useMutation({
    mutationFn: () => approveCliLogin(id, code),
    onSuccess: () => setOutcome('approved'),
  });
  const deny = useMutation({
    mutationFn: () => denyCliLogin(id),
    onSuccess: () => setOutcome('denied'),
  });

  if (outcome === 'approved') {
    return <AuthPanel title={m.cli_login_approved_title()} intro={m.cli_login_approved_intro()} />;
  }
  if (outcome === 'denied') {
    return <AuthPanel title={m.cli_login_denied_title()} intro={m.cli_login_denied_intro()} />;
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    approve.mutate();
  }

  const busy = approve.isPending || deny.isPending;
  const error = approve.error ?? deny.error;
  return (
    <AuthPanel title={m.cli_login_title()} intro={m.cli_login_intro()}>
      <RequestSummary request={request} />
      <form onSubmit={submit} className="mt-6">
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="user-code">{m.cli_login_code()}</FieldLabel>
            <Input
              id="user-code"
              name="userCode"
              size="lg"
              isMono
              dir="ltr"
              autoCapitalize="characters"
              autoFocus
              required
              value={code}
              onChange={(e) => setCode(e.target.value)}
              {...noAutofill}
            />
            <FieldDescription>{m.cli_login_code_hint()}</FieldDescription>
          </Field>
          <FieldError>{error ? describeError(error) : null}</FieldError>
          <div className="flex items-center gap-3">
            <Button
              type="submit"
              variant="primary"
              isPending={approve.isPending}
              isDisabled={busy || code.trim() === ''}
            >
              {m.cli_login_approve()}
            </Button>
            <Button
              type="button"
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
        </FieldGroup>
      </form>
    </AuthPanel>
  );
}

function RequestSummary({ request }: { request: CliLogin }) {
  const elsewhere = request.startedFrom !== '' && request.startedFrom !== request.viewedFrom;
  return (
    <div>
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-[15px]">
        <dt className="text-accent">{m.cli_login_terminal()}</dt>
        <dd>
          <span className="font-mono" dir="auto">
            {request.label || m.cli_login_unnamed()}
          </span>{' '}
          <span className="text-sm text-accent">{m.cli_login_terminal_self_reported()}</span>
        </dd>
        <dt className="text-accent">{m.cli_login_started()}</dt>
        <dd>
          <time dateTime={request.createdAt}>{timeAgo(request.createdAt)}</time>
        </dd>
        <dt className="text-accent">{m.cli_login_started_from()}</dt>
        <dd className="font-mono" dir="ltr">
          {request.startedFrom || m.cli_login_unknown_address()}
        </dd>
      </dl>
      {elsewhere ? (
        <p role="status" className="mt-4 text-sm leading-snug text-warning">
          <Rich
            text={m.cli_login_address_differs({ address: request.viewedFrom })}
            tags={{ code: (s) => <code className="font-mono">{s}</code> }}
          />
        </p>
      ) : null}
    </div>
  );
}
