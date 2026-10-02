import { DoorRefusal } from '@/components/platform';
import type { DoorCode } from '@/components/platform';
import { ApiError } from '@/lib/api';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Door refusal',
  description:
    "What a page inside an organization's project shows when the organization's door turns the session away, one panel per code, naming the organization from the error's params (isolated, so a name in another script keeps its direction). The way through is always to sign in again, which comes back to the same page; the two-step one also points at the account for someone with no second step yet. Sign in again is pending while the sign-out runs, and a failed sign-out says so and leaves the session as it was.",
};

const refusal = (code: DoorCode, organizationName = 'Acme') =>
  new ApiError(403, code, code, {
    organizationId: 'o1',
    organizationSlug: 'acme',
    organizationName,
  }) as ApiError & { code: DoorCode };

const securityLink = (s: string) => (
  <a href="#" className="text-primary underline">
    {s}
  </a>
);

export default function DoorRefusalStory() {
  return (
    <Stack className="gap-8">
      <Example label="Two-step required" note="403 mfa_required_by_organization">
        <DoorRefusal
          error={refusal('mfa_required_by_organization')}
          onSignInAgain={() => {}}
          securityLink={securityLink}
        />
      </Example>
      <Example label="Session too old" note="403 organization_session_expired">
        <DoorRefusal
          error={refusal('organization_session_expired', 'شركة الشبكة')}
          onSignInAgain={() => {}}
          securityLink={securityLink}
        />
      </Example>
      <Example label="Token too old" note="403 organization_token_expired">
        <DoorRefusal
          error={refusal('organization_token_expired')}
          onSignInAgain={() => {}}
          securityLink={securityLink}
        />
      </Example>
      <Example label="Signing out" note="pending, then failed">
        <Stack className="gap-4">
          <DoorRefusal
            error={refusal('organization_session_expired')}
            onSignInAgain={() => {}}
            isPending
            securityLink={securityLink}
          />
          <DoorRefusal
            error={refusal('organization_session_expired')}
            onSignInAgain={() => {}}
            failed
            securityLink={securityLink}
          />
        </Stack>
      </Example>
    </Stack>
  );
}
