import { useCallback, useEffect, useRef, useState } from 'react';
import type { FormEvent } from 'react';
import { Link, createFileRoute, redirect, useNavigate } from '@tanstack/react-router';
import { useMutation, useSuspenseQuery } from '@tanstack/react-query';
import { KeyRoundIcon } from 'lucide-react';
import {
  Button,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive';
import { AuthPanel, EnrolmentPanel, OrDivider, SecondStepPanel } from '@/components/platform';
import type { SecondStepDone } from '@/components/platform';
import {
  describeError,
  isMfaRequired,
  isSession,
  login,
  passkeyLogin,
  passkeyLoginOptions,
  statusQueryOptions,
} from '@/lib/api';
import type { LoginResult, MfaEnrollmentRequired, MfaRequired } from '@/lib/api';
import { safeRedirect, restoreSession } from '@/lib/guard';
import { getSession, setSession } from '@/lib/session';
import type { Session } from '@/lib/session';
import { recoverySignIn } from '@/lib/signInNotice';
import { conditionalMediationAvailable, getCredential, webauthnAvailable } from '@/lib/webauthn';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/login')({
  // The key is always returned, as undefined when unsafe: a child's validated
  // search is merged over the parent's raw one, so leaving it out would keep
  // the unsafe value.
  validateSearch: (search: Record<string, unknown>): { redirect?: string } => ({
    redirect: safeRedirect(search.redirect),
  }),
  beforeLoad: async ({ context, search }) => {
    await restoreSession();
    if (getSession()) {
      throw redirect({ to: search.redirect ?? '/', replace: true });
    }
    // A fresh server has nobody to sign in; it wants an admin first. The same
    // answer says whether this server can send mail and verify a passkey,
    // which is what the panel below leaves out when it cannot.
    const status = await context.queryClient.ensureQueryData(statusQueryOptions);
    if (status.setupRequired) {
      throw redirect({ to: '/setup', search, replace: true });
    }
  },
  // The same `['status']` entry `beforeLoad` already filled, read here the
  // way every other page loads its data.
  loader: ({ context }) => context.queryClient.ensureQueryData(statusQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: LoginPage,
});

/**
 * Where a sign-in has got to. The `mfaToken` of a challenge lives here, in
 * this component's state, and nowhere else: not in the URL, not in a history
 * entry or its state, not in storage and not in a query cache (D06). Leaving
 * the page loses it, which is correct — the password step is a cheap thing to
 * repeat and the challenge is worth five minutes at most.
 */
type Step =
  | { at: 'credentials' }
  | { at: 'second'; challenge: MfaRequired; email: string }
  | { at: 'enrol'; challenge: MfaEnrollmentRequired };

function LoginPage() {
  const { redirect } = Route.useSearch();
  const navigate = useNavigate();
  const { data: facts } = useSuspenseQuery(statusQueryOptions);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [step, setStep] = useState<Step>({ at: 'credentials' });
  // Why the person is back at the first step, when they did not ask to be.
  const [restarted, setRestarted] = useState<string | null>(null);

  const finish = useCallback(
    (session: Session) => {
      setSession(session);
      void navigate({ to: redirect ?? '/', replace: true });
    },
    [navigate, redirect],
  );

  const arrive = useCallback(
    (result: LoginResult) => {
      if (isSession(result)) return finish(result);
      // The password is done with either way; nothing keeps it about.
      setPassword('');
      setRestarted(null);
      setStep(
        isMfaRequired(result)
          ? { at: 'second', challenge: result, email }
          : { at: 'enrol', challenge: result },
      );
    },
    [email, finish],
  );

  const signIn = useMutation({ mutationFn: login, onSuccess: arrive });

  const withPasskey = useMutation({
    mutationFn: async () => {
      const { challengeId, publicKey } = await passkeyLoginOptions();
      return passkeyLogin({ challengeId, credential: await getCredential(publicKey) });
    },
    onSuccess: finish,
  });

  const passkeysOffered = facts.passkeysAvailable && webauthnAvailable();

  /**
   * Passkey autofill (D06, M7.1): the browser offers a saved passkey in the
   * autofill list of the email field, which is why that field is marked
   * `autocomplete="username webauthn"`. The call sits waiting for the person
   * to pick one and is abandoned when this form goes away; a browser without
   * conditional mediation simply never starts one, and the button is still
   * there.
   */
  // Through a ref, so that a re-render — every keystroke in the email field
  // is one — cannot abort and restart the offer while it is on screen.
  const finishRef = useRef(finish);
  useEffect(() => {
    finishRef.current = finish;
  }, [finish]);

  useEffect(() => {
    // getSession() rather than a dependency: signing in re-renders the root,
    // which mounts this page again for the moment before the navigation
    // lands, and nobody already signed in should be offered a passkey.
    if (step.at !== 'credentials' || !passkeysOffered || getSession()) return;
    const abort = new AbortController();
    void (async () => {
      if (!(await conditionalMediationAvailable()) || abort.signal.aborted) return;
      try {
        const { challengeId, publicKey } = await passkeyLoginOptions();
        const credential = await getCredential(publicKey, {
          mediation: 'conditional',
          signal: abort.signal,
        });
        if (!abort.signal.aborted)
          finishRef.current(await passkeyLogin({ challengeId, credential }));
      } catch {
        // Dismissed, abandoned, or the person typed a password instead:
        // there is nothing to report about an offer that was not taken.
      }
    })();
    return () => abort.abort();
  }, [step.at, passkeysOffered]);

  function submit(e: FormEvent) {
    e.preventDefault();
    signIn.mutate({ email, password });
  }

  /** Back to the password, with the sentence saying why (M7.1). */
  function restart(message?: string) {
    setStep({ at: 'credentials' });
    setRestarted(message ?? null);
  }

  /**
   * A recovery code lands on Account › Security instead of wherever the
   * person was going: they have just spent one of ten single-use codes, and
   * the thing to do about it is set a factor up again (M7.1).
   */
  function afterSecondStep(done: SecondStepDone) {
    if (!recoverySignIn(done.method, done.recoveryCodesRemaining)) return finish(done.session);
    setSession(done.session);
    void navigate({ to: '/account', hash: 'security', replace: true });
  }

  if (step.at === 'second') {
    return (
      <SecondStepPanel
        challenge={step.challenge}
        email={step.email}
        onRestart={restart}
        onSignedIn={afterSecondStep}
      />
    );
  }

  if (step.at === 'enrol') {
    return <EnrolmentPanel challenge={step.challenge} onRestart={restart} onSignedIn={finish} />;
  }

  return (
    <AuthPanel title={m.login_title()}>
      {passkeysOffered ? (
        <div className="mb-5 space-y-5">
          <Button
            variant="outline"
            size="lg"
            isFullWidth
            isPending={withPasskey.isPending}
            onClick={() => withPasskey.mutate()}
          >
            <KeyRoundIcon />
            {m.login_passkey()}
          </Button>
          <OrDivider label={m.common_or()} />
        </div>
      ) : null}
      <form onSubmit={submit}>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="email">{m.login_email()}</FieldLabel>
            <Input
              id="email"
              type="email"
              name="email"
              size="lg"
              // "webauthn" is what puts a saved passkey in the autofill list
              // beside the saved addresses. It follows the server's answer
              // rather than this browser's support: a browser that cannot do
              // WebAuthn ignores the token, and one that can may still be
              // offered a credential this server would refuse to verify.
              autoComplete={facts.passkeysAvailable ? 'username webauthn' : 'username'}
              autoFocus
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </Field>
          <Field>
            <div className="flex flex-wrap items-baseline gap-x-3">
              <FieldLabel htmlFor="password" className="flex-1">
                {m.login_password()}
              </FieldLabel>
              {facts.mailConfigured ? (
                <Link
                  to="/forgot-password"
                  className="text-xs text-accent underline underline-offset-2 hover:text-foreground"
                >
                  {m.login_forgot()}
                </Link>
              ) : (
                // No SMTP, so there is no link to send: the way back in is an
                // administrator with a fresh one (D04).
                <span className="text-xs text-accent">{m.login_forgot_unavailable()}</span>
              )}
            </div>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </Field>
          <FieldError>
            {signIn.isError
              ? describeError(signIn.error)
              : withPasskey.isError
                ? describeError(withPasskey.error)
                : restarted}
          </FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={signIn.isPending}
          >
            {m.login_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  );
}
