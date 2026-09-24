import { useState } from 'react';
import type { FormEvent } from 'react';
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import {
  Button,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive';
import {
  AuthPanel,
  DeadLinkPanel,
  EnrolmentPanel,
  PasswordStrengthMeter,
  SecondStepPanel,
} from '@/components/platform';
import type { SecondStepDone } from '@/components/platform';
import { ApiError, describeError, isMfaRequired, isSession } from '@/lib/api';
import type { MfaEnrollmentRequired, MfaRequired } from '@/lib/api';
import { acceptInvitation, getInvitation } from '@/lib/api/invitations';
import type { Invitation } from '@/lib/api/invitations';
import { peekLinkToken, useLinkToken } from '@/lib/linkToken';
import { Rich } from '@/lib/i18n';
import { setSession } from '@/lib/session';
import type { Session } from '@/lib/session';
import { recoverySignIn } from '@/lib/signInNotice';
import { m } from '@/paraglide/messages';

/**
 * The invitation page proper, at a path with no token in it. `/invite/$token`
 * redirects here with the token held in memory (`src/lib/linkToken.ts`); no
 * token held means the page was opened or reloaded without its link, which is
 * a dead link as far as this browser is concerned.
 */
export const Route = createFileRoute('/invite/')({
  loader: () => {
    const token = peekLinkToken('invitation');
    return token ? getInvitation(token) : null;
  },
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: () => <SignInLink />,
  component: InvitePage,
});

/** The dead-link panel with its one way out: back to the ordinary sign-in
 * page, since a link that no longer works is not one to retry. */
function SignInLink() {
  return (
    <DeadLinkPanel>
      <Button render={<Link to="/login" />} variant="outline" size="lg" isFullWidth>
        {m.dead_link_button()}
      </Button>
    </DeadLinkPanel>
  );
}

const strong = (s: string) => <span className="font-medium text-foreground">{s}</span>;

/** What the accepted invitation asked for next, if anything. */
type After =
  | { at: 'second'; challenge: MfaRequired }
  | { at: 'enrol'; challenge: MfaEnrollmentRequired }
  | { at: 'sign-in'; message?: string };

function InvitePage() {
  const token = useLinkToken('invitation');
  const invitation = Route.useLoaderData();
  if (token === undefined || invitation === null) return <SignInLink />;
  return <InviteForm token={token} invitation={invitation} />;
}

function InviteForm({ token, invitation }: { token: string; invitation: Invitation }) {
  const navigate = useNavigate();
  const [firstName, setFirstName] = useState('');
  const [lastName, setLastName] = useState('');
  const [password, setPassword] = useState('');
  const [confirm, setConfirm] = useState('');
  // Where accepting has got to. Accepting answers a login result exactly as
  // signing in does (P2 §3), so the step it may ask for next is the very
  // panel `/login` uses, with the challenge in this component's state.
  const [after, setAfter] = useState<After | null>(null);

  const accept = useMutation({
    mutationFn: () => acceptInvitation(token, { firstName, lastName, password }),
    onSuccess: (result) => {
      if (isSession(result)) return finish(result);
      setAfter(
        isMfaRequired(result)
          ? { at: 'second', challenge: result }
          : { at: 'enrol', challenge: result },
      );
    },
  });

  function finish(session: Session) {
    setSession(session);
    void navigate({ to: '/secrets', replace: true });
  }

  /** A second step that went through. A recovery code cannot be what a new
   * account signs in with, but the panel is shared and so is this. */
  function afterSecondStep(done: SecondStepDone) {
    if (!recoverySignIn(done.method, done.recoveryCodesRemaining)) return finish(done.session);
    setSession(done.session);
    void navigate({ to: '/account', hash: 'security', replace: true });
  }

  /** The invitation is spent by now, so there is no first step to go back to:
   * the account exists and the way on is the ordinary sign-in page. */
  const restart = (message?: string) => setAfter({ at: 'sign-in', message });
  const tokenDead = accept.error instanceof ApiError && accept.error.code === 'invitation_invalid';
  const mismatch = confirm !== '' && confirm !== password;

  if (tokenDead) return <SignInLink />;

  if (after?.at === 'second') {
    return (
      <SecondStepPanel
        challenge={after.challenge}
        email={invitation.email}
        onRestart={restart}
        onSignedIn={afterSecondStep}
      />
    );
  }

  if (after?.at === 'enrol') {
    return <EnrolmentPanel challenge={after.challenge} onRestart={restart} onSignedIn={finish} />;
  }

  if (after?.at === 'sign-in') {
    return (
      <AuthPanel
        title={m.invite_created_title()}
        intro={
          <>
            {after.message ? <p>{after.message}</p> : null}
            <p>{m.invite_created_intro()}</p>
          </>
        }
      >
        <Button render={<Link to="/login" />} variant="primary" size="lg" isFullWidth>
          {m.invite_created_button()}
        </Button>
      </AuthPanel>
    );
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    if (mismatch) return;
    accept.mutate();
  }

  return (
    <AuthPanel
      title={m.invite_title()}
      intro={
        <p>
          <Rich
            text={m.invite_intro({ inviter: invitation.invitedByName, email: invitation.email })}
            tags={{ name: strong, email: strong }}
          />
        </p>
      }
    >
      <form onSubmit={submit}>
        <FieldGroup>
          <div className="grid grid-cols-2 gap-4">
            <Field>
              <FieldLabel htmlFor="first-name">{m.invite_first_name()}</FieldLabel>
              <Input
                id="first-name"
                type="text"
                name="firstName"
                size="lg"
                autoComplete="given-name"
                autoFocus
                required
                value={firstName}
                onChange={(e) => setFirstName(e.target.value)}
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="last-name">{m.invite_last_name()}</FieldLabel>
              <Input
                id="last-name"
                type="text"
                name="lastName"
                size="lg"
                autoComplete="family-name"
                required
                value={lastName}
                onChange={(e) => setLastName(e.target.value)}
              />
            </Field>
          </div>
          <Field>
            <FieldLabel htmlFor="password">{m.invite_password()}</FieldLabel>
            <Input
              id="password"
              type="password"
              name="password"
              size="lg"
              autoComplete="new-password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <PasswordStrengthMeter password={password} />
          </Field>
          <Field>
            <FieldLabel htmlFor="confirm">{m.invite_confirm()}</FieldLabel>
            <Input
              id="confirm"
              type="password"
              name="confirm"
              size="lg"
              autoComplete="new-password"
              required
              isError={mismatch}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
            />
          </Field>
          <FieldError>
            {mismatch
              ? m.invite_password_mismatch()
              : accept.isError
                ? describeError(accept.error)
                : null}
          </FieldError>
          <Button
            type="submit"
            variant="primary"
            size="lg"
            isFullWidth
            isPending={accept.isPending}
            isDisabled={mismatch}
          >
            {m.invite_submit()}
          </Button>
        </FieldGroup>
      </form>
    </AuthPanel>
  );
}
