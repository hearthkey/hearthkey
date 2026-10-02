import { useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
  useSuspenseQuery,
} from '@tanstack/react-query';
import { MoreHorizontalIcon, PlusIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
  IconButton,
  Input,
  Pagination,
  RadioGroup,
  RadioGroupItem,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableEmpty,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/primitive';
import { ConfirmDialog, PrincipalLabel } from '@/components/platform';
import {
  deleteMembership,
  describeError,
  fetchPage,
  isSlugInvalid,
  meQueryOptions,
  membershipsKey,
  organizationPath,
  slugify,
  tookSecondStep,
} from '@/lib/api';
import type { Membership, PageAt, RequireMfa } from '@/lib/api';
import { durationOf } from '@/lib/format';
import { Rich } from '@/lib/i18n';
import { usePagination } from '@/lib/pagination';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';
import {
  createGuardrail,
  deleteGuardrail,
  guardrailPageQueryOptions,
  guardrailsKey,
  organizationPolicyQueryOptions,
  updateOrganizationPolicy,
} from '@/ee/api';
import type {
  Guardrail,
  GuardrailAppliesTo,
  Organization,
  OrganizationPolicy,
  PatchPolicyRequest,
} from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import { memberName } from '@/routes/_project/access/-components/members';
import type { OrgTabAddress } from './address';

/**
 * What an organization asks of everyone acting inside it: two-step
 * verification, how long sessions and tokens last under the instance's own
 * limits, whether members may come from outside it, which built-in project
 * roles its projects do not offer, and its guardrails. Members read it;
 * admins change it, while the licence is in force: loosening is a change
 * too, and an admin who must loosen without one moves projects out instead.
 */
export function PolicyTab({
  organization,
  mayEdit,
  isAdmin,
  address,
}: {
  organization: Organization;
  /** The organization's `policy: edit`. */
  mayEdit: boolean;
  /** Holds the organization's admin role: whom `admins` binds. */
  isAdmin: boolean;
  /** The guardrails table's address. */
  address: OrgTabAddress;
}) {
  const growth = useLicensedGrowth();
  const { data: policy } = useSuspenseQuery(organizationPolicyQueryOptions(organization.slug));
  const editable = mayEdit && growth;
  const refusal = mayEdit && !growth ? <NeedsLicense /> : null;
  return (
    <div className="max-w-3xl space-y-6">
      {refusal ? <div>{refusal}</div> : null}
      <TwoStepCard
        organization={organization}
        policy={policy}
        editable={editable}
        isAdmin={isAdmin}
      />
      <CapsCard organization={organization} policy={policy} editable={editable} />
      <ExternalCard
        organization={organization}
        policy={policy}
        editable={editable}
        mayRemove={mayEdit}
      />
      <HiddenRolesCard organization={organization} policy={policy} editable={editable} />
      <GuardrailsCard
        organization={organization}
        editable={editable}
        mayDelete={mayEdit}
        address={address}
      />
    </div>
  );
}

function Card({
  heading,
  description,
  children,
}: {
  heading: string;
  description?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="rounded-lg border border-border bg-container p-5">
      <h2 className="text-sm font-semibold">{heading}</h2>
      {description ? <p className="mt-1 mb-3 text-sm text-accent">{description}</p> : null}
      <div className={description ? '' : 'mt-3'}>{children}</div>
    </section>
  );
}

/** One change to the policy, written at once, with the new policy in the cache. */
function usePolicyWrite(organization: Organization) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (input: PatchPolicyRequest) => updateOrganizationPolicy(organization.slug, input),
    onSuccess: (updated) =>
      queryClient.setQueryData(organizationPolicyQueryOptions(organization.slug).queryKey, updated),
  });
}

const mfaOptions = (): { value: RequireMfa; title: string; description: string }[] => [
  { value: 'off', title: m.org_policy_mfa_off(), description: m.org_policy_mfa_off_description() },
  {
    value: 'admins',
    title: m.org_policy_mfa_admins(),
    description: m.org_policy_mfa_admins_description(),
  },
  {
    value: 'everyone',
    title: m.org_policy_mfa_everyone(),
    description: m.org_policy_mfa_everyone_description(),
  },
];

/**
 * The three-way requirement, each change confirmed. One that would shut the
 * caller out of the organization, because this session signed in with a
 * password alone, is refused by the server; the confirmation says so before
 * it is asked, and shows the refusal if it comes.
 */
function TwoStepCard({
  organization,
  policy,
  editable,
  isAdmin,
}: {
  organization: Organization;
  policy: OrganizationPolicy;
  editable: boolean;
  isAdmin: boolean;
}) {
  const write = usePolicyWrite(organization);
  const me = useQuery(meQueryOptions).data;
  const [pending, setPending] = useState<RequireMfa | null>(null);
  const passwordOnly = me ? !tookSecondStep(me) : false;
  const locksMeOut =
    pending !== null &&
    passwordOnly &&
    (pending === 'everyone' || (pending === 'admins' && isAdmin));
  const options = mfaOptions();

  return (
    <Card heading={m.org_policy_mfa_heading()}>
      <RadioGroup<RequireMfa>
        aria-label={m.org_policy_mfa_heading()}
        value={pending ?? policy.requireMfa}
        disabled={!editable}
        onValueChange={(value) => {
          if (value !== policy.requireMfa) setPending(value);
        }}
      >
        {options.map((option) => (
          <label key={option.value} className="flex items-start gap-3 text-sm">
            <RadioGroupItem value={option.value} />
            <span>
              <span className="font-medium text-foreground">{option.title}</span>
              <span className="block text-accent">{option.description}</span>
            </span>
          </label>
        ))}
      </RadioGroup>
      <ConfirmDialog
        isOpen={pending !== null}
        onOpenChange={(open) => {
          if (open) return;
          setPending(null);
          write.reset();
        }}
        onConfirm={() => {
          if (pending) {
            write.mutate({ requireMfa: pending }, { onSuccess: () => setPending(null) });
          }
        }}
        title={m.org_policy_mfa_confirm_title()}
        description={
          <>
            {options.find((o) => o.value === pending)?.description}
            {locksMeOut ? (
              <span className="mt-2 block font-medium text-warning">
                {m.org_policy_mfa_lockout()}
              </span>
            ) : null}
          </>
        }
        confirmLabel={m.org_policy_mfa_confirm()}
        variant="primary"
        isPending={write.isPending}
        error={write.error}
      />
    </Card>
  );
}

type Cap = 'sessionIdleTimeout' | 'sessionMaxLifetime' | 'identityTokenTtl';
type Unit = 'minute' | 'hour' | 'day';
const unitSeconds: Record<Unit, number> = { minute: 60, hour: 3600, day: 86_400 };
/** The shortest a cap may be, as the server takes it. */
const minimumCap = 300;

/** A length in seconds, in the largest unit that says it exactly. */
function split(seconds: number): { amount: string; unit: Unit } {
  if (seconds % 86_400 === 0) return { amount: String(seconds / 86_400), unit: 'day' };
  if (seconds % 3600 === 0) return { amount: String(seconds / 3600), unit: 'hour' };
  return { amount: String(Math.round(seconds / 60)), unit: 'minute' };
}

/**
 * The session and token caps, each the instance's own value or a shorter one:
 * an organization can make them shorter, never longer, so the instance's
 * limits always hold. Shortening one below an open session's age signs that
 * session out of the organization's projects at its next request.
 */
function CapsCard({
  organization,
  policy,
  editable,
}: {
  organization: Organization;
  policy: OrganizationPolicy;
  editable: boolean;
}) {
  const caps: { key: Cap; label: string; description: string; max: number; min: number }[] = [
    {
      key: 'sessionIdleTimeout',
      label: m.org_policy_cap_idle(),
      description: m.org_policy_cap_idle_description(),
      max: policy.instanceLimits.sessionIdleTimeout,
      min: minimumCap,
    },
    {
      key: 'sessionMaxLifetime',
      label: m.org_policy_cap_lifetime(),
      description: m.org_policy_cap_lifetime_description(),
      max: policy.instanceLimits.sessionMaxLifetime,
      min: minimumCap,
    },
    {
      key: 'identityTokenTtl',
      label: m.org_policy_cap_token(),
      description: m.org_policy_cap_token_description(),
      max: policy.instanceLimits.identityTokenTtl,
      min: policy.instanceLimits.identityTokenTtlMin,
    },
  ];
  return (
    <Card heading={m.org_policy_caps_heading()} description={m.org_policy_caps_description()}>
      <div className="divide-y divide-border">
        {caps.map((cap) => (
          <CapRow
            key={cap.key}
            organization={organization}
            cap={cap}
            value={policy[cap.key]}
            editable={editable}
          />
        ))}
      </div>
    </Card>
  );
}

function CapRow({
  organization,
  cap,
  value,
  editable,
}: {
  organization: Organization;
  cap: { key: Cap; label: string; description: string; max: number; min: number };
  value: number | null;
  editable: boolean;
}) {
  const write = usePolicyWrite(organization);
  const start = split(value ?? cap.max);
  const [isEditing, setIsEditing] = useState(false);
  const [amount, setAmount] = useState(start.amount);
  const [unit, setUnit] = useState<Unit>(start.unit);
  const seconds = Number(amount) * unitSeconds[unit];
  const problem = !/^\d+$/.test(amount.trim())
    ? m.org_policy_cap_whole()
    : seconds > cap.max
      ? m.org_policy_cap_too_long({ max: durationOf(cap.max) })
      : seconds < cap.min
        ? m.org_policy_cap_too_short({ min: durationOf(cap.min) })
        : null;
  const id = `org-policy-${cap.key}`;

  function submit(event: FormEvent) {
    event.preventDefault();
    if (problem) return;
    write.mutate({ [cap.key]: seconds }, { onSuccess: () => setIsEditing(false) });
  }

  return (
    <div className="space-y-2 py-3">
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-0 flex-1">
          <p className="font-medium text-foreground">{cap.label}</p>
          <p className="text-sm text-accent">{cap.description}</p>
        </div>
        <span className="text-sm">
          {value === null ? (
            <Rich
              text={m.org_policy_cap_instance({ length: durationOf(cap.max) })}
              tags={{ length: (s) => <span className="font-medium">{s}</span> }}
            />
          ) : (
            <span className="font-medium">{durationOf(value)}</span>
          )}
        </span>
        {editable && !isEditing ? (
          <span className="flex gap-1">
            <Button size="sm" onClick={() => setIsEditing(true)}>
              {m.org_policy_cap_change()}
            </Button>
            {value !== null ? (
              <Button
                size="sm"
                variant="ghost"
                isPending={write.isPending}
                onClick={() => write.mutate({ [cap.key]: null })}
              >
                {m.org_policy_cap_reset()}
              </Button>
            ) : null}
          </span>
        ) : null}
      </div>
      <p className="text-xs text-accent">
        {m.org_policy_cap_ceiling({ max: durationOf(cap.max) })}
      </p>
      {isEditing ? (
        <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
          <Field className="w-28">
            <FieldLabel htmlFor={id}>{cap.label}</FieldLabel>
            <Input
              id={id}
              inputMode="numeric"
              dir="ltr"
              autoComplete="off"
              value={amount}
              isError={problem !== null}
              onChange={(e) => setAmount(e.target.value)}
            />
          </Field>
          <Field className="w-32">
            <FieldLabel htmlFor={`${id}-unit`}>{m.org_policy_cap_unit()}</FieldLabel>
            <Select
              items={(['minute', 'hour', 'day'] as const).map((u) => ({
                value: u,
                label: unitName(u),
              }))}
              value={unit}
              onValueChange={(next) => setUnit(next as Unit)}
            >
              <SelectTrigger id={`${id}-unit`}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {(['minute', 'hour', 'day'] as const).map((u) => (
                  <SelectItem key={u} value={u}>
                    {unitName(u)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Button
            type="submit"
            variant="primary"
            isPending={write.isPending}
            isDisabled={!!problem}
          >
            {m.common_save()}
          </Button>
          <Button
            variant="ghost"
            onClick={() => {
              setIsEditing(false);
              write.reset();
            }}
          >
            {m.common_cancel()}
          </Button>
        </form>
      ) : null}
      <FieldError>
        {isEditing ? problem : null}
        {write.isError ? describeError(write.error) : null}
      </FieldError>
    </div>
  );
}

function unitName(unit: Unit): string {
  if (unit === 'minute') return m.org_policy_unit_minutes();
  if (unit === 'hour') return m.org_policy_unit_hours();
  return m.org_policy_unit_days();
}

/** The memberships held by principals from outside the organization: in it, or in its projects. */
const externalPageQueryOptions = (organization: string, at: PageAt) =>
  queryOptions({
    queryKey: [...membershipsKey({ organization }), 'external', at],
    queryFn: () =>
      fetchPage<Membership>(
        `${organizationPath(organization)}/memberships`,
        'memberships',
        { external: 'true' },
        at,
      ),
  });

/**
 * Whether people, identities and groups from outside the organization may be
 * added to it and its projects. Turning it off removes nobody: the ones
 * already in are listed here, each with a way to remove them.
 */
function ExternalCard({
  organization,
  policy,
  editable,
  mayRemove,
}: {
  organization: Organization;
  policy: OrganizationPolicy;
  editable: boolean;
  mayRemove: boolean;
}) {
  const queryClient = useQueryClient();
  const write = usePolicyWrite(organization);
  const [confirmOff, setConfirmOff] = useState(false);
  const [removing, setRemoving] = useState<Membership | null>(null);
  const [cursor, setCursor] = useState<string | undefined>();
  const { data: page, pagination } = usePagination(
    { filters: {}, cursor, setCursor: (next) => setCursor(next) },
    (params) => externalPageQueryOptions(organization.slug, params),
    (d) => d.items.length,
  );
  const scope = { organization: organization.slug };
  const remove = useMutation({
    mutationFn: (membership: Membership) => deleteMembership(scope, membership.id),
    onSuccess: async () => {
      setRemoving(null);
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: membershipsKey(scope) }),
        queryClient.invalidateQueries({
          queryKey: organizationPolicyQueryOptions(organization.slug).queryKey,
        }),
      ]);
    },
  });

  return (
    <Card heading={m.org_policy_external_heading()}>
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1 text-sm">
          <p className="font-medium text-foreground">{m.org_policy_external_label()}</p>
          <p className="text-accent">
            {policy.allowExternalMembers
              ? m.org_policy_external_on_description()
              : m.org_policy_external_off_description()}
          </p>
        </div>
        <Switch
          aria-label={m.org_policy_external_label()}
          checked={policy.allowExternalMembers}
          disabled={!editable || write.isPending}
          onCheckedChange={(next) => {
            if (next) write.mutate({ allowExternalMembers: true });
            else setConfirmOff(true);
          }}
        />
      </div>
      <FieldError>{write.isError && !confirmOff ? describeError(write.error) : null}</FieldError>
      <h3 className="mt-4 mb-2 text-sm font-medium">
        {m.org_policy_external_present({ count: policy.externalMemberCount })}
      </h3>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.org_policy_external_column_member()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={2}>{m.org_policy_external_empty()}</TableEmpty>
          ) : (
            page.items.map((membership) => (
              <TableRow key={membership.id}>
                <TableCell>
                  <PrincipalLabel
                    kind={membership.subject.type}
                    name={memberName(membership)}
                    photoUrl={membership.user?.photoUrl}
                    status={membership.user?.status}
                  />
                </TableCell>
                <TableCell variant="action">
                  {mayRemove ? (
                    <Button variant="ghost" size="sm" onClick={() => setRemoving(membership)}>
                      {m.access_menu_remove()}
                    </Button>
                  ) : null}
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      <ConfirmDialog
        isOpen={confirmOff}
        onOpenChange={(open) => {
          if (open) return;
          setConfirmOff(false);
          write.reset();
        }}
        onConfirm={() =>
          write.mutate({ allowExternalMembers: false }, { onSuccess: () => setConfirmOff(false) })
        }
        title={m.org_policy_external_off_title()}
        description={m.org_policy_external_off_confirm({ count: policy.externalMemberCount })}
        confirmLabel={m.org_policy_external_off()}
        variant="primary"
        isPending={write.isPending}
        error={write.error}
      />
      {removing ? (
        <ConfirmDialog
          isOpen
          onOpenChange={(open) => !open && setRemoving(null)}
          onConfirm={() => remove.mutate(removing)}
          title={
            <Rich
              text={m.org_access_remove_title({ name: memberName(removing) })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          }
          description={m.org_policy_external_remove_description()}
          confirmLabel={m.access_menu_remove()}
          isPending={remove.isPending}
          error={remove.error}
        />
      ) : null}
    </Card>
  );
}

const hideable = ['member', 'viewer', 'no-access'] as const;

/**
 * The built-in project roles the organization's projects do not offer, on
 * top of the ones the instance hides. Admin is always offered. Hiding one
 * takes it from nobody who holds it already.
 */
function HiddenRolesCard({
  organization,
  policy,
  editable,
}: {
  organization: Organization;
  policy: OrganizationPolicy;
  editable: boolean;
}) {
  const write = usePolicyWrite(organization);
  const [pending, setPending] = useState<string | null>(null);
  return (
    <Card heading={m.org_policy_roles_heading()} description={m.org_policy_roles_description()}>
      <div className="divide-y divide-border">
        <div className="flex items-center gap-3 py-2.5">
          <p className="min-w-0 flex-1 font-medium text-foreground">{roleName('admin')}</p>
          <span className="text-sm text-accent">{m.admin_settings_roles_admin_note()}</span>
        </div>
        {hideable.map((role) => {
          const hidden = policy.hiddenRoles.includes(role);
          return (
            <div key={role} className="flex items-center gap-3 py-2.5">
              <p className="min-w-0 flex-1 font-medium text-foreground">{roleName(role)}</p>
              <span className="text-sm text-accent">
                {hidden ? m.admin_settings_roles_hidden() : m.admin_settings_roles_shown()}
              </span>
              <Switch
                aria-label={roleName(role)}
                checked={!hidden}
                disabled={!editable || write.isPending}
                onCheckedChange={(shown) => {
                  if (shown) {
                    write.mutate({ hiddenRoles: policy.hiddenRoles.filter((r) => r !== role) });
                  } else {
                    setPending(role);
                  }
                }}
              />
            </div>
          );
        })}
      </div>
      <FieldError>{write.isError && !pending ? describeError(write.error) : null}</FieldError>
      <ConfirmDialog
        isOpen={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        onConfirm={() => {
          if (pending) {
            write.mutate(
              { hiddenRoles: [...policy.hiddenRoles, pending] },
              { onSuccess: () => setPending(null) },
            );
          }
        }}
        title={
          pending ? (
            <Rich
              text={m.admin_settings_hide_confirm_title({ role: roleName(pending) })}
              tags={{ role: (s) => s }}
            />
          ) : null
        }
        description={m.org_policy_roles_hide_confirm()}
        confirmLabel={m.common_hide()}
        variant="primary"
        isPending={write.isPending}
        error={write.error}
      />
    </Card>
  );
}

const appliesToWords: Record<GuardrailAppliesTo, () => string> = {
  users: () => m.org_guardrail_applies_users(),
  identities: () => m.org_guardrail_applies_identities(),
  all: () => m.org_guardrail_applies_all(),
};

/**
 * The guardrails: forbid-only rule lists that bind every principal of one
 * kind in every project the organization owns, whatever their roles say.
 * They never reach the organization's own administration, so it cannot lock
 * itself out of undoing one. Deleting one is a reduction and stays on.
 */
function GuardrailsCard({
  organization,
  editable,
  mayDelete,
  address,
}: {
  organization: Organization;
  editable: boolean;
  mayDelete: boolean;
  address: OrgTabAddress;
}) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
  const [deleting, setDeleting] = useState<Guardrail | null>(null);
  const { data: page, pagination } = usePagination(
    { filters: { search: '' }, cursor: address.cursor, setCursor: address.onCursor },
    (params) => guardrailPageQueryOptions(organization.slug, params),
    (d) => d.items.length,
  );
  const remove = useMutation({
    mutationFn: (guardrail: Guardrail) => deleteGuardrail(organization.slug, guardrail.slug),
    onSuccess: async () => {
      setDeleting(null);
      await queryClient.invalidateQueries({ queryKey: guardrailsKey(organization.slug) });
    },
  });

  return (
    <Card heading={m.org_guardrails_heading()} description={m.org_guardrails_description()}>
      {editable ? (
        <div className="mb-3 flex justify-end">
          <Button variant="primary" onClick={() => setCreating(true)}>
            <PlusIcon />
            {m.org_guardrails_new()}
          </Button>
        </div>
      ) : null}
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{m.org_guardrails_column_name()}</TableHead>
            <TableHead>{m.org_guardrails_column_applies()}</TableHead>
            <TableHead>{m.org_guardrails_column_rules()}</TableHead>
            <TableHead variant="action" />
          </TableRow>
        </TableHeader>
        <TableBody>
          {page.items.length === 0 ? (
            <TableEmpty colSpan={4}>{m.org_guardrails_empty()}</TableEmpty>
          ) : (
            page.items.map((guardrail) => (
              <TableRow key={guardrail.id}>
                <TableCell>
                  <span className="inline-flex flex-wrap items-center gap-2">
                    <Link
                      to="/admin/organizations/$org/guardrails/$slug"
                      params={{ org: organization.slug, slug: guardrail.slug }}
                      className="font-medium underline-offset-2 hover:underline"
                    >
                      <bdi>{guardrail.name}</bdi>
                    </Link>
                    <Badge variant="code" dir="ltr">
                      {guardrail.slug}
                    </Badge>
                  </span>
                </TableCell>
                <TableCell className="text-label">
                  {appliesToWords[guardrail.appliesTo]()}
                </TableCell>
                <TableCell className="tabular-nums">{guardrail.permissions.length}</TableCell>
                <TableCell variant="action">
                  {mayDelete ? (
                    <DropdownMenu>
                      <DropdownMenuTrigger
                        render={
                          <IconButton
                            variant="ghost-muted"
                            size="sm"
                            aria-label={m.org_guardrails_row_menu({ name: guardrail.name })}
                            tooltip={m.common_actions()}
                          />
                        }
                      >
                        <MoreHorizontalIcon />
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem variant="danger" onClick={() => setDeleting(guardrail)}>
                          {m.common_delete()}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  ) : null}
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
      <Pagination {...pagination} />

      {creating ? (
        <NewGuardrailDialog
          organization={organization}
          onClose={() => setCreating(false)}
          onCreated={(guardrail) =>
            void navigate({
              to: '/admin/organizations/$org/guardrails/$slug',
              params: { org: organization.slug, slug: guardrail.slug },
            })
          }
        />
      ) : null}
      {deleting ? (
        <ConfirmDialog
          isOpen
          onOpenChange={(open) => !open && setDeleting(null)}
          onConfirm={() => remove.mutate(deleting)}
          title={
            <Rich
              text={m.org_guardrails_delete_title({ name: deleting.name })}
              tags={{ name: (s) => <bdi>{s}</bdi> }}
            />
          }
          description={m.org_guardrails_delete_description()}
          confirmLabel={m.common_delete()}
          isPending={remove.isPending}
          error={remove.error}
        />
      ) : null}
    </Card>
  );
}

/** Whom a guardrail binds, as a choice of three. */
export function AppliesToField({
  value,
  onChange,
  isDisabled = false,
}: {
  value: GuardrailAppliesTo;
  onChange: (value: GuardrailAppliesTo) => void;
  isDisabled?: boolean;
}) {
  return (
    <Field>
      <RadioGroup<GuardrailAppliesTo>
        aria-labelledby="guardrail-applies-label"
        value={value}
        disabled={isDisabled}
        onValueChange={onChange}
        className="gap-1.5"
      >
        <FieldLabel id="guardrail-applies-label">{m.org_guardrails_column_applies()}</FieldLabel>
        <div className="flex flex-wrap gap-4">
          {(['users', 'identities', 'all'] as const).map((option) => (
            <label key={option} className="flex items-center gap-2 text-sm">
              <RadioGroupItem value={option} />
              {appliesToWords[option]()}
            </label>
          ))}
        </div>
      </RadioGroup>
    </Field>
  );
}

function NewGuardrailDialog({
  organization,
  onClose,
  onCreated,
}: {
  organization: Organization;
  onClose: () => void;
  onCreated: (guardrail: Guardrail) => void;
}) {
  const queryClient = useQueryClient();
  const [name, setName] = useState('');
  const [slug, setSlug] = useState('');
  const [slugTouched, setSlugTouched] = useState(false);
  const [appliesTo, setAppliesTo] = useState<GuardrailAppliesTo>('all');
  const invalidSlug = isSlugInvalid(slug);
  const create = useMutation({
    mutationFn: () =>
      createGuardrail(organization.slug, {
        slug,
        name: name.trim() || slug,
        appliesTo,
        permissions: [],
      }),
    onSuccess: async (guardrail) => {
      await queryClient.invalidateQueries({ queryKey: guardrailsKey(organization.slug) });
      onClose();
      onCreated(guardrail);
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    if (!invalidSlug) create.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && !create.isPending && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.org_guardrails_new()}</DialogTitle>
          <DialogDescription>{m.org_guardrails_new_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <form id="new-guardrail" onSubmit={submit}>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="guardrail-name">{m.org_guardrails_column_name()}</FieldLabel>
                <Input
                  id="guardrail-name"
                  autoFocus
                  autoComplete="off"
                  value={name}
                  onChange={(e) => {
                    setName(e.target.value);
                    if (!slugTouched) setSlug(slugify(e.target.value));
                  }}
                />
              </Field>
              <Field>
                <FieldLabel htmlFor="guardrail-slug">{m.orgs_field_slug()}</FieldLabel>
                <Input
                  id="guardrail-slug"
                  dir="ltr"
                  isMono
                  spellCheck={false}
                  autoComplete="off"
                  value={slug}
                  isError={slug !== '' && invalidSlug}
                  onChange={(e) => {
                    setSlugTouched(true);
                    setSlug(e.target.value);
                  }}
                />
                <FieldDescription>{m.org_guardrails_slug_hint()}</FieldDescription>
              </Field>
              <AppliesToField value={appliesTo} onChange={setAppliesTo} />
              <FieldError>{create.isError ? describeError(create.error) : null}</FieldError>
            </FieldGroup>
          </form>
        </DialogBody>
        <DialogFooter>
          <Button variant="ghost" onClick={onClose} isDisabled={create.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            form="new-guardrail"
            variant="primary"
            isPending={create.isPending}
            isDisabled={invalidSlug}
          >
            {m.org_guardrails_create()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
