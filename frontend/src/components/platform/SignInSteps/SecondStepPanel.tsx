import * as React from 'react';
import { useMutation } from '@tanstack/react-query';
import { KeyRoundIcon } from 'lucide-react';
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
import { describeError, mfaPasskey, mfaPasskeyOptions, mfaRecovery, mfaTotp } from '@/lib/api';
import type { MfaMethod, MfaRequired } from '@/lib/api';
import type { Session } from '@/lib/session';
import { PasskeyAbandoned, getCredential, webauthnAvailable } from '@/lib/webauthn';
import { m } from '@/paraglide/messages';
import { AuthPanel } from '../AuthPanel';
import { OrDivider } from '../OrDivider';
import { OtpInput } from '../OtpInput';
import { spentChallenge } from './spentChallenge';

/** How the second step went: the session the password step withheld, and
 * which method finished it. A recovery code says how many are left, which is
 * what the account page's banner reports. */
export interface SecondStepDone {
  session: Session;
  method: MfaMethod;
  recoveryCodesRemaining?: number;
}

export interface SecondStepPanelProps {
  /** The challenge, with its `mfaToken`. It is held by the page in component
   * state and reaches no URL, no history entry and no storage (D06). */
  challenge: MfaRequired;
  /** The address the password went in under, shown above the code field. */
  email: string;
  /**
   * Back to the first step. `message` is the sentence to show there: the
   * challenge is gone, either because the person said "not you?" or because
   * five wrong codes burnt it (M7.1).
   */
  onRestart: (message?: string) => void;
  onSignedIn: (done: SecondStepDone) => void;
}

/**
 * The second step of a sign-in (D06, M7.1). It opens on the strongest method
 * the account has — the browser's own passkey prompt at once where there is
 * one, otherwise the code field — and the others are a switch away.
 *
 * Every call carries the challenge rather than a session, because there is no
 * session yet: the call that succeeds is what makes one.
 */
export function SecondStepPanel({ challenge, email, onRestart, onSignedIn }: SecondStepPanelProps) {
  const passkeyOffered = challenge.methods.includes('passkey') && webauthnAvailable();
  const totpOffered = challenge.methods.includes('totp');
  const recoveryOffered = challenge.methods.includes('recovery');
  const [method, setMethod] = React.useState<MfaMethod>(() =>
    passkeyOffered ? 'passkey' : totpOffered ? 'totp' : 'recovery',
  );
  const [code, setCode] = React.useState('');

  const onError = (error: unknown) => {
    const gone = spentChallenge(error);
    if (gone) onRestart(gone);
  };

  const withCode = useMutation({
    mutationFn: async (): Promise<SecondStepDone> => {
      if (method !== 'recovery') {
        return { session: await mfaTotp({ mfaToken: challenge.mfaToken, code }), method };
      }
      // The count comes away from the session it arrived with: the page hands
      // one to the session store and the other to the account page's banner.
      const { recoveryCodesRemaining, ...session } = await mfaRecovery({
        mfaToken: challenge.mfaToken,
        code,
      });
      return { session, method, recoveryCodesRemaining };
    },
    onSuccess: onSignedIn,
    onError,
  });

  const withPasskey = useMutation({
    mutationFn: async () => {
      const { publicKey } = await mfaPasskeyOptions(challenge.mfaToken);
      return mfaPasskey({
        mfaToken: challenge.mfaToken,
        credential: await getCredential(publicKey),
      });
    },
    onSuccess: (session) => onSignedIn({ session, method: 'passkey' }),
    onError,
  });

  // The passkey prompt opens by itself, which is what "the strongest
  // available method" means for a browser that can raise one.
  React.useEffect(() => {
    if (method === 'passkey' && withPasskey.isIdle) withPasskey.mutate();
  }, [method, withPasskey]);

  function choose(next: MfaMethod) {
    setCode('');
    withCode.reset();
    withPasskey.reset();
    setMethod(next);
  }

  const problem = withCode.isError
    ? describeError(withCode.error)
    : withPasskey.error instanceof PasskeyAbandoned
      ? m.sign_in_passkey_failed()
      : withPasskey.isError
        ? describeError(withPasskey.error)
        : null;

  const incomplete = method === 'totp' ? code.length < 6 : code.trim() === '';
  const others = [
    passkeyOffered && method !== 'passkey' ? ('passkey' as const) : null,
    totpOffered && method !== 'totp' ? ('totp' as const) : null,
    recoveryOffered && method !== 'recovery' ? ('recovery' as const) : null,
  ].filter((one) => one !== null);

  return (
    <AuthPanel
      title={m.sign_in_second_step_title()}
      intro={
        <p>
          <span dir="ltr">{email}</span> ·{' '}
          <button
            type="button"
            className="cursor-pointer underline underline-offset-2 hover:text-foreground"
            onClick={() => onRestart()}
          >
            {m.sign_in_not_you()}
          </button>
        </p>
      }
    >
      {method === 'passkey' ? (
        <div className="space-y-5">
          {withPasskey.isError ? (
            <>
              <FieldError>{problem}</FieldError>
              <Button variant="primary" size="lg" isFullWidth onClick={() => withPasskey.mutate()}>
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
        </div>
      ) : (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!incomplete) withCode.mutate();
          }}
        >
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="second-step-code">
                {method === 'totp' ? m.common_authenticator_code() : m.sign_in_recovery_label()}
              </FieldLabel>
              {method === 'totp' ? (
                <OtpInput
                  id="second-step-code"
                  value={code}
                  onChange={setCode}
                  autoFocus
                  isError={withCode.isError}
                />
              ) : (
                <>
                  <Input
                    id="second-step-code"
                    dir="ltr"
                    size="lg"
                    autoComplete="one-time-code"
                    autoFocus
                    required
                    isError={withCode.isError}
                    value={code}
                    onChange={(e) => setCode(e.target.value)}
                  />
                  <FieldDescription>{m.sign_in_recovery_hint()}</FieldDescription>
                </>
              )}
            </Field>
            <FieldError>{problem}</FieldError>
            <Button
              type="submit"
              variant="primary"
              size="lg"
              isFullWidth
              isPending={withCode.isPending}
              isDisabled={incomplete}
            >
              {m.sign_in_continue()}
            </Button>
          </FieldGroup>
        </form>
      )}

      {others.length > 0 ? (
        <div className="mt-6 space-y-3">
          <OrDivider label={m.sign_in_another_way()} />
          {others.map((one) => (
            <Button
              key={one}
              variant={one === 'recovery' ? 'ghost' : 'outline'}
              size="lg"
              isFullWidth
              onClick={() => choose(one)}
            >
              {one === 'passkey' ? <KeyRoundIcon /> : null}
              {one === 'passkey'
                ? m.common_use_a_passkey()
                : one === 'totp'
                  ? m.sign_in_use_authenticator()
                  : m.sign_in_use_recovery()}
            </Button>
          ))}
        </div>
      ) : null}
    </AuthPanel>
  );
}
