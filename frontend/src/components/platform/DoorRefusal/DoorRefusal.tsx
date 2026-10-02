import type { ReactNode } from 'react';
import { LockKeyholeIcon } from 'lucide-react';
import { Button, FieldError } from '@/components/primitive';
import { ApiError } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/** The three codes an organization's door answers with, each fixed by signing in again. */
const doorCodes = [
  'mfa_required_by_organization',
  'organization_session_expired',
  'organization_token_expired',
] as const;

type DoorCode = (typeof doorCodes)[number];

/** The refusal an organization's door made, or null for any other failure. */
function doorRefusal(error: unknown): (ApiError & { code: DoorCode }) | null {
  return error instanceof ApiError && (doorCodes as readonly string[]).includes(error.code)
    ? (error as ApiError & { code: DoorCode })
    : null;
}

const text = (code: DoorCode, organization: string) => {
  switch (code) {
    case 'mfa_required_by_organization':
      return { title: m.door_mfa_title({ organization }), body: m.door_mfa_body() };
    case 'organization_session_expired':
      return { title: m.door_session_title({ organization }), body: m.door_session_body() };
    case 'organization_token_expired':
      return { title: m.door_token_title({ organization }), body: m.door_token_body() };
  }
};

/**
 * What a page inside an organization shows when its door turned the session
 * away: one panel per code, naming the organization from the error's params,
 * with the one way through, which is signing in again. The session still
 * works everywhere else, so nothing here signs anyone out unasked. No router
 * of its own, so the gallery can draw it: the caller passes what Sign in
 * again does and how the account link is drawn.
 */
function DoorRefusal({
  error,
  onSignInAgain,
  isPending = false,
  failed = false,
  securityLink,
}: {
  error: ApiError & { code: DoorCode };
  onSignInAgain: () => void;
  isPending?: boolean;
  /** Signing out did not go through, so the session is still the one refused. */
  failed?: boolean;
  /** Draws "add one" as a link to the account's two-step settings. */
  securityLink: (text: string) => ReactNode;
}) {
  const organization =
    typeof error.params.organizationName === 'string' ? error.params.organizationName : '';
  const { title, body } = text(error.code, organization);
  return (
    <section
      data-slot="door-refusal"
      className="max-w-xl space-y-3 rounded-lg border border-border bg-container p-6"
    >
      <LockKeyholeIcon className="size-5 text-accent" aria-hidden="true" />
      <h1 className="text-[15px] font-semibold">
        <Rich text={title} tags={{ org: (s) => s }} />
      </h1>
      <p className="text-sm leading-relaxed text-accent">{body}</p>
      {error.code === 'mfa_required_by_organization' ? (
        <p className="text-sm leading-relaxed text-accent">
          <Rich
            text={m.door_mfa_no_factor()}
            tags={{
              link: securityLink,
            }}
          />
        </p>
      ) : null}
      <FieldError>{failed ? m.door_sign_out_failed() : null}</FieldError>
      <Button variant="primary" isPending={isPending} onClick={onSignInAgain}>
        {m.door_sign_in_again()}
      </Button>
    </section>
  );
}

export { DoorRefusal, doorRefusal };
export type { DoorCode };
