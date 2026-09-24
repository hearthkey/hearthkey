import * as React from 'react';
import { useMutation } from '@tanstack/react-query';
import { ChevronRightIcon, KeyRoundIcon, SmartphoneIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  Icon,
  Input,
  Spinner,
} from '@/components/primitive';
import {
  describeError,
  enrollPasskey,
  enrollPasskeyOptions,
  enrollTotpConfirm,
  enrollTotpSetup,
} from '@/lib/api';
import type { MfaEnrollmentRequired, TotpSetup } from '@/lib/api';
import type { Session } from '@/lib/session';
import {
  PasskeyAbandoned,
  createCredential,
  credentialSynced,
  suggestedPasskeyName,
  webauthnAvailable,
} from '@/lib/webauthn';
import { m } from '@/paraglide/messages';
import { AuthPanel } from '../AuthPanel';
import { RecoveryCodesDialog } from '../RecoveryCodesDialog';
import { TotpSetupSteps } from '../TotpSetupSteps';
import { spentChallenge } from './spentChallenge';

export interface EnrolmentPanelProps {
  /** The `mfa_enroll` challenge, with its `mfaToken`: component state only. */
  challenge: MfaEnrollmentRequired;
  /** Back to the first step, with the sentence to show there. */
  onRestart: (message?: string) => void;
  /** The session, once the factor is on and the codes have been saved. */
  onSignedIn: (session: Session) => void;
}

/** One of the two ways to set up a factor, as M7.1 draws them: an icon, a
 * name with a line under it, and a chevron. */
function Choice({
  icon: ChoiceIcon,
  title,
  badge,
  children,
  onClick,
}: {
  icon: typeof KeyRoundIcon;
  title: string;
  badge?: React.ReactNode;
  children: React.ReactNode;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex w-full cursor-pointer items-center gap-3 rounded-md border border-border bg-container p-4 text-start hover:border-foreground/20 hover:bg-foreground/5"
    >
      <ChoiceIcon className="size-5 shrink-0 text-accent" />
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
          {title}
          {badge}
        </span>
        <span className="block text-sm text-accent">{children}</span>
      </span>
      <Icon icon={ChevronRightIcon} className="size-4 shrink-0 text-accent" mirrors />
    </button>
  );
}

/**
 * The set-up a server that requires two-step verification asks for inside the
 * sign-in (D06, M7.1). There is no session yet: the account chooses a factor,
 * sets it up against the `/auth/mfa/enroll/*` routes with the challenge the
 * password step answered with, and the call that turns it on hands over both
 * the session and the ten recovery codes — which are shown once, here, before
 * the app opens.
 *
 * The codes and the session live in this component's state and nowhere else:
 * both mutations carry `gcTime: 0`, so neither answer outlives the panel.
 */
export function EnrolmentPanel({ challenge, onRestart, onSignedIn }: EnrolmentPanelProps) {
  const passkeyOffered = challenge.methods.includes('passkey') && webauthnAvailable();
  const [choice, setChoice] = React.useState<null | 'passkey' | 'totp'>(null);
  const [setup, setSetup] = React.useState<TotpSetup | null>(null);
  const [code, setCode] = React.useState('');
  const [credential, setCredential] = React.useState<unknown>(null);
  const [name, setName] = React.useState('');
  // Shown once, then gone: never a query, never storage, never a URL.
  const [done, setDone] = React.useState<{ session: Session; codes: string[] } | null>(null);

  const onError = (error: unknown) => {
    const gone = spentChallenge(error);
    if (gone) onRestart(gone);
  };

  const start = useMutation({
    gcTime: 0,
    mutationFn: () => enrollTotpSetup(challenge.mfaToken),
    onSuccess: setSetup,
    onError,
  });
  const confirm = useMutation({
    gcTime: 0,
    mutationFn: () => enrollTotpConfirm({ mfaToken: challenge.mfaToken, code }),
    onSuccess: ({ recoveryCodes, ...session }) => setDone({ session, codes: recoveryCodes }),
    onError,
  });
  const ask = useMutation({
    mutationFn: async () => {
      const { publicKey } = await enrollPasskeyOptions(challenge.mfaToken);
      return createCredential(publicKey);
    },
    onSuccess: (made) => {
      setCredential(made);
      setName(suggestedPasskeyName(made, m.passkey_this_device_name()));
    },
    onError,
  });
  const save = useMutation({
    gcTime: 0,
    mutationFn: () =>
      enrollPasskey({ mfaToken: challenge.mfaToken, credential, name: name.trim() }),
    onSuccess: ({ recoveryCodes, ...session }) => setDone({ session, codes: recoveryCodes }),
    onError,
  });

  function choose(next: 'passkey' | 'totp') {
    setChoice(next);
    if (next === 'totp') start.mutate();
    else ask.mutate();
  }

  function back() {
    setChoice(null);
    setSetup(null);
    setCode('');
    setCredential(null);
    setName('');
    start.reset();
    confirm.reset();
    ask.reset();
    save.reset();
  }

  const goBack = (
    <Button variant="ghost" size="lg" isFullWidth onClick={back}>
      {m.sign_in_enrol_back()}
    </Button>
  );

  // The codes go when the dialog does, out of this panel's state and out of
  // the mutation that fetched them; only then does the app open.
  const codesDialog = (
    <RecoveryCodesDialog
      codes={done?.codes ?? null}
      onDone={() => {
        const session = done?.session;
        setDone(null);
        confirm.reset();
        save.reset();
        if (session) onSignedIn(session);
      }}
    />
  );

  if (choice === 'totp') {
    return (
      <AuthPanel title={m.totp_setup_title()}>
        {setup === null ? (
          <div className="flex justify-center py-8">
            {start.isError ? (
              <FieldError>{describeError(start.error)}</FieldError>
            ) : (
              <Spinner className="text-accent" />
            )}
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              confirm.mutate();
            }}
            className="space-y-5"
          >
            <TotpSetupSteps
              setup={setup}
              code={code}
              onCodeChange={setCode}
              isError={confirm.isError}
              problem={confirm.isError ? describeError(confirm.error) : null}
              id="enrol-totp-code"
            />
            <Button
              type="submit"
              variant="primary"
              size="lg"
              isFullWidth
              isPending={confirm.isPending}
              isDisabled={code.length < 6}
            >
              {m.totp_setup_turn_on()}
            </Button>
          </form>
        )}
        {goBack}
        {codesDialog}
      </AuthPanel>
    );
  }

  if (choice === 'passkey') {
    return (
      <AuthPanel title={m.passkey_add_title()} intro={m.passkey_add_description()}>
        {credential === null ? (
          <div className="space-y-5">
            {ask.isError ? (
              <>
                <FieldError>
                  {ask.error instanceof PasskeyAbandoned
                    ? m.passkey_failed()
                    : describeError(ask.error)}
                </FieldError>
                <Button
                  variant="primary"
                  size="lg"
                  isFullWidth
                  onClick={() => ask.mutate()}
                  isPending={ask.isPending}
                >
                  <KeyRoundIcon />
                  {m.common_try_again()}
                </Button>
              </>
            ) : (
              <div className="flex items-center gap-3 rounded-md border border-border bg-container p-4">
                <Spinner className="text-primary" />
                <div>
                  <div className="text-sm font-medium">{m.passkey_waiting()}</div>
                  <div className="text-xs text-accent">{m.passkey_waiting_hint()}</div>
                </div>
              </div>
            )}
            {goBack}
          </div>
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate();
            }}
            className="space-y-5"
          >
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="enrol-passkey-name">{m.passkey_name_label()}</FieldLabel>
                <Input
                  id="enrol-passkey-name"
                  dir="auto"
                  size="lg"
                  required
                  autoFocus
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
                <FieldDescription>
                  {m.passkey_name_hint()}{' '}
                  {credentialSynced(credential) === null ? null : (
                    <Badge variant="shaded">
                      {credentialSynced(credential) ? m.passkey_synced() : m.passkey_this_device()}
                    </Badge>
                  )}
                </FieldDescription>
              </Field>
              <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
              <Button
                type="submit"
                variant="primary"
                size="lg"
                isFullWidth
                isPending={save.isPending}
                isDisabled={name.trim() === ''}
              >
                {m.common_save()}
              </Button>
            </FieldGroup>
            {goBack}
          </form>
        )}
        {codesDialog}
      </AuthPanel>
    );
  }

  return (
    <AuthPanel title={m.sign_in_enrol_title()} intro={m.sign_in_enrol_intro()}>
      <div className="space-y-3">
        {passkeyOffered ? (
          <Choice
            icon={KeyRoundIcon}
            title={m.sign_in_enrol_passkey()}
            badge={<Badge variant="success">{m.sign_in_enrol_recommended()}</Badge>}
            onClick={() => choose('passkey')}
          >
            {m.sign_in_enrol_passkey_hint()}
          </Choice>
        ) : null}
        <Choice icon={SmartphoneIcon} title={m.sign_in_enrol_totp()} onClick={() => choose('totp')}>
          {m.sign_in_enrol_totp_hint()}
        </Choice>
        {/* No session exists yet, so this drops the half-finished sign-in and
            goes back to the first step rather than revoking anything. */}
        <Button variant="ghost" size="lg" isFullWidth onClick={() => onRestart()}>
          {m.sign_in_enrol_sign_out()}
        </Button>
      </div>
    </AuthPanel>
  );
}
