import { useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import {
  Badge,
  Button,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  Input,
  Spinner,
} from '@/components/primitive';
import { ConfirmDialog, PageHeader, noAutofill } from '@/components/platform';
import { describeCode, describeError, statusQueryOptions } from '@/lib/api';
import { fullTime, timeAgo } from '@/lib/format';
import { requireInstanceAdmin } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import {
  checkInLicense,
  licenseQueryOptions,
  organizationsKey,
  removeLicenseKey,
  setLicenseKey,
} from '@/ee/api';
import type { CheckInOutcome, License, LicenseState } from '@/ee/api';
import { LicenseStateBadge } from '@/ee/components/LicenseNotice';

/**
 * The licence page, for instance admins in every edition: it is how a key is
 * entered in the first place. What the lease says, what the last check-in
 * sent and what came of it, and the key itself, which is written here and
 * never read back. Checking in with no key asks nothing of anyone: the
 * server answers that it is a community server.
 */
export const Route = createFileRoute('/admin/(ee)/license')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(licenseQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  component: LicensePage,
});

const crumbs: Crumb[] = [{ label: m.license_title() }];

function LicensePage() {
  useHeader(crumbs);
  return (
    <section className="max-w-2xl space-y-6">
      <PageHeader title={m.license_title()} description={m.license_intro()} />
      <StateCard />
      <CheckInCard />
      <KeyCard />
    </section>
  );
}

/**
 * After anything that may change the licence: the page's own copy is the
 * answer, and the facts other pages read from it (the features on
 * `/status`, the banner on the organization list) are read again.
 */
function useLicenseWritten() {
  const queryClient = useQueryClient();
  return async (license: License | null) => {
    if (license) queryClient.setQueryData(licenseQueryOptions.queryKey, license);
    await Promise.all([
      license ? null : queryClient.invalidateQueries({ queryKey: licenseQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: statusQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: organizationsKey }),
    ]);
  };
}

function Card({ heading, children }: { heading: string; children: ReactNode }) {
  return (
    <div className="rounded-lg border border-border bg-container p-5">
      <h2 className="mb-3 text-sm font-semibold">{heading}</h2>
      {children}
    </div>
  );
}

/** A date the lease names, in full, or a dash when it names none. */
function DateValue({ iso }: { iso: string | null }) {
  if (!iso) return <span className="text-muted">{m.common_dash()}</span>;
  return <time dateTime={iso}>{fullTime(iso)}</time>;
}

const stateSentence: Record<LicenseState, () => string> = {
  community: () => m.license_state_community_description(),
  licensed: () => m.license_state_licensed_description(),
  grace: () => m.license_state_grace_description(),
  lapsed: () => m.license_state_lapsed_description(),
};

function StateCard() {
  const { data: license } = useSuspenseQuery(licenseQueryOptions);
  return (
    <Card heading={m.license_state_heading()}>
      <p className="mb-4 flex flex-wrap items-center gap-2 text-sm text-accent">
        <LicenseStateBadge state={license.state} />
        <span>{stateSentence[license.state]()}</span>
      </p>
      <dl className="grid grid-cols-[auto_1fr] items-start gap-x-6 gap-y-3 text-sm">
        <dt className="text-accent">{m.license_id_label()}</dt>
        <dd>
          {license.licenseId ? (
            <code dir="ltr" className="font-mono text-[13px]">
              {license.licenseId}
            </code>
          ) : (
            <span className="text-muted">{m.common_dash()}</span>
          )}
        </dd>
        <dt className="text-accent">{m.license_features_label()}</dt>
        <dd>
          <span className="inline-flex items-center gap-2">
            {m.license_feature_organizations()}
            <Badge variant={license.features.organizations ? 'success' : 'outline'}>
              {license.features.organizations ? m.license_feature_on() : m.license_feature_off()}
            </Badge>
          </span>
        </dd>
        <dt className="text-accent">{m.license_subscription_ends_label()}</dt>
        <dd>
          <DateValue iso={license.subscriptionEndsAt} />
        </dd>
        <dt className="text-accent">{m.license_lease_valid_until_label()}</dt>
        <dd className="space-y-1">
          <DateValue iso={license.leaseValidUntil} />
          {license.leaseValidUntil ? (
            <p className="text-xs text-accent">{m.license_lease_hint()}</p>
          ) : null}
        </dd>
        {license.revokedAt ? (
          <>
            <dt className="text-accent">{m.license_revoked_label()}</dt>
            <dd>
              <DateValue iso={license.revokedAt} />
            </dd>
          </>
        ) : null}
        {license.graceEndsAt ? (
          <>
            <dt className="text-accent">
              {license.state === 'lapsed'
                ? m.license_grace_ended_label()
                : m.license_grace_ends_label()}
            </dt>
            <dd>
              <DateValue iso={license.graceEndsAt} />
            </dd>
          </>
        ) : null}
      </dl>
    </Card>
  );
}

const outcomeWords: Record<CheckInOutcome, () => string> = {
  ok: () => m.license_outcome_ok(),
  revoked: () => m.license_outcome_revoked(),
  bound_elsewhere: () => m.license_outcome_bound_elsewhere(),
  invalid: () => m.license_outcome_invalid(),
  unreachable: () => m.license_outcome_unreachable(),
  lease_refused: () => m.license_outcome_lease_refused(),
};

/** What a check-in that did not succeed means, and what to do about it. */
const outcomeSentence: Record<Exclude<CheckInOutcome, 'ok'>, () => string> = {
  revoked: () => m.license_outcome_revoked_description(),
  bound_elsewhere: () => describeCode('license_bound_elsewhere'),
  invalid: () => describeCode('license_invalid'),
  unreachable: () => describeCode('license_service_unreachable'),
  lease_refused: () => m.license_outcome_lease_refused_description(),
};

function CheckInCard() {
  const { data: license } = useSuspenseQuery(licenseQueryOptions);
  const written = useLicenseWritten();
  const checkIn = useMutation({
    mutationFn: checkInLicense,
    onSuccess: (updated) => written(updated),
    // A failed attempt is still recorded in `lastCheckIn`: read it again.
    onError: () => written(null),
  });
  const last = license.lastCheckIn;

  return (
    <Card heading={m.license_check_in_heading()}>
      {last ? (
        <div className="space-y-4 text-sm">
          <p className="flex flex-wrap items-center gap-2">
            <Badge variant={last.outcome === 'ok' ? 'success' : 'warning'}>
              {outcomeWords[last.outcome]()}
            </Badge>
            <time dateTime={last.at} title={fullTime(last.at)} className="text-accent">
              {timeAgo(last.at)}
            </time>
          </p>
          {last.outcome !== 'ok' ? (
            <p className="text-accent">{outcomeSentence[last.outcome]()}</p>
          ) : null}
          <div>
            <h3 className="mb-2 text-xs font-medium tracking-wide text-accent">
              {m.license_counts_heading()}
            </h3>
            <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-1.5">
              <dt className="text-accent">{m.license_count_organizations()}</dt>
              <dd className="tabular-nums">{last.counts.organizations}</dd>
              <dt className="text-accent">{m.license_count_active_people()}</dt>
              <dd className="tabular-nums">{last.counts.activePeople}</dd>
              <dt className="text-accent">{m.license_count_identities()}</dt>
              <dd className="tabular-nums">{last.counts.identities}</dd>
            </dl>
          </div>
        </div>
      ) : (
        <p className="text-sm text-accent">{m.license_check_in_never()}</p>
      )}
      <p className="mt-4 text-xs text-accent">{m.license_check_in_sends()}</p>
      <div className="mt-4 flex flex-wrap items-center gap-3">
        <Button isPending={checkIn.isPending} onClick={() => checkIn.mutate()}>
          {m.license_check_in_now()}
        </Button>
      </div>
      <FieldError className="mt-2">
        {checkIn.isError ? describeError(checkIn.error) : null}
      </FieldError>
    </Card>
  );
}

function KeyCard() {
  const { data: license } = useSuspenseQuery(licenseQueryOptions);
  const written = useLicenseWritten();
  const [key, setKey] = useState('');
  const [isRemoving, setIsRemoving] = useState(false);

  const save = useMutation({
    mutationFn: () => setLicenseKey(key.trim()),
    onSuccess: async (updated) => {
      setKey('');
      await written(updated);
    },
  });
  const remove = useMutation({
    mutationFn: removeLicenseKey,
    onSuccess: async () => {
      setIsRemoving(false);
      await written(null);
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    if (key.trim()) save.mutate();
  }

  // A community server holds no key; any other state came from one, whether
  // it is still in force or not.
  const hasKey = license.state !== 'community';

  if (license.keyFromEnvironment) {
    return (
      <Card heading={m.license_key_heading()}>
        <p className="text-sm text-accent">
          <Rich
            text={m.license_key_from_environment()}
            tags={{ code: (s) => <code dir="ltr">{s}</code> }}
          />
        </p>
      </Card>
    );
  }

  return (
    <Card heading={m.license_key_heading()}>
      <form onSubmit={submit} className="space-y-3">
        <Field>
          <FieldLabel htmlFor="license-key">
            {hasKey ? m.license_key_replace_label() : m.license_key_label()}
          </FieldLabel>
          <Input
            id="license-key"
            isMono
            dir="ltr"
            value={key}
            onChange={(event) => setKey(event.target.value)}
            {...noAutofill}
          />
          <FieldDescription>{m.license_key_hint()}</FieldDescription>
        </Field>
        <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
        <div className="flex flex-wrap gap-2">
          <Button
            type="submit"
            variant="primary"
            isDisabled={!key.trim()}
            isPending={save.isPending}
          >
            {m.license_key_save()}
          </Button>
          {hasKey ? (
            <Button variant="danger" onClick={() => setIsRemoving(true)}>
              {m.license_key_remove()}
            </Button>
          ) : null}
        </div>
      </form>
      <ConfirmDialog
        isOpen={isRemoving}
        onOpenChange={setIsRemoving}
        onConfirm={() => remove.mutate()}
        title={m.license_key_remove_title()}
        description={m.license_key_remove_description()}
        confirmLabel={m.license_key_remove()}
        isPending={remove.isPending}
        error={remove.error}
      />
    </Card>
  );
}
