import { CopyTextButton, Field, FieldError, FieldGroup, FieldLabel } from '@/components/primitive';
import type { TotpSetup } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { OtpInput } from '../OtpInput';
import { QrCode } from '../QrCode';

/** The base32 secret in groups of four, as M6.1 shows it, so it can be read
 * aloud and typed by hand. */
const groupSecret = (secret: string) => secret.replace(/(.{4})(?=.)/g, '$1 ');

interface TotpSetupStepsProps {
  /**
   * The secret and its `otpauth://` URI, straight from the mutation that
   * asked for them. It is shown once and held in the caller's own state: it
   * is never a query, never storage and never a URL (D06).
   */
  setup: TotpSetup;
  code: string;
  onCodeChange: (code: string) => void;
  /** What went wrong with the last code, under the field. */
  problem?: string | null;
  isError?: boolean;
  /** The code field's id, so each screen can have its own label. */
  id?: string;
}

/**
 * The two steps of setting up an authenticator (M6.1): the QR code and the
 * key to scan, then the six digits it shows. The account page's dialog and
 * the required set-up inside signing in are the same two steps, so they are
 * written once here; each caller supplies its own title and its own button.
 *
 * The QR code is drawn in the browser from the URI, so the server never
 * renders a secret into an image.
 */
function TotpSetupSteps({
  setup,
  code,
  onCodeChange,
  problem,
  isError,
  id = 'totp-code',
}: TotpSetupStepsProps) {
  return (
    <>
      <div className="space-y-2">
        <p className="text-sm">
          <span className="me-2 font-semibold">{m.totp_setup_step_one_n()}</span>
          {m.totp_setup_step_one()}
        </p>
        <div className="flex flex-wrap items-start gap-4">
          <QrCode value={setup.otpauthUri} label={m.totp_setup_qr_label()} className="size-36" />
          <div className="min-w-0 flex-1 space-y-2">
            <div className="text-sm font-medium text-label">{m.totp_setup_key()}</div>
            <code dir="ltr" className="block font-mono text-sm break-all select-all">
              {groupSecret(setup.secret)}
            </code>
            <CopyTextButton value={setup.secret} variant="ghost" label={m.totp_setup_copy_key()} />
          </div>
        </div>
      </div>
      <FieldGroup>
        <Field>
          <FieldLabel htmlFor={id}>
            <span className="me-2 font-semibold">{m.totp_setup_step_two_n()}</span>
            {m.totp_setup_step_two()}
          </FieldLabel>
          <OtpInput id={id} value={code} onChange={onCodeChange} autoFocus isError={isError} />
        </Field>
        <FieldError>{problem}</FieldError>
      </FieldGroup>
    </>
  );
}

export { TotpSetupSteps };
export type { TotpSetupStepsProps };
