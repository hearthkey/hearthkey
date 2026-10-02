import { useState } from 'react';
import type { FormEvent } from 'react';
import { CheckIcon, XIcon } from 'lucide-react';
import {
  Badge,
  Button,
  Field,
  FieldError,
  FieldLabel,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import { assignmentSlug, describeError } from '@/lib/api';
import type {
  MatchedRule,
  Membership,
  PermissionCheck,
  PermissionCheckRequest,
  Privilege,
  Role,
} from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { roleDisplayName } from '../RoleChips';
import { RuleWords, actionWords } from './RuleWords';

/**
 * Everything the principal's rules say, gathered the way the server gathers
 * them: the roles held directly, the roles held through each group, then the
 * additional privileges. Expired grants are left out, as the resolution query
 * leaves them out. A row the project's organization grants holds its roles
 * through that organization, and a group may reach the project the same way;
 * the organization's guardrails are the server's to add, so only a checked
 * answer shows them.
 */
export function heldRules(
  membership: Membership,
  roles: Role[],
  privileges: Privilege[],
): MatchedRule[] {
  const out: MatchedRule[] = [];
  const fromRole = (slug: string, via: string) => {
    const role = roles.find((r) => r.slug === slug);
    for (const [ruleIndex, rule] of (role?.permissions ?? []).entries()) {
      out.push({
        effect: rule.inverted ? 'forbid' : 'allow',
        source: 'role',
        slug,
        via,
        ruleIndex,
        rule,
      });
    }
  };
  const own =
    membership.inherited && membership.organization
      ? `organization:${membership.organization.slug}`
      : 'direct';
  for (const assignment of membership.roles) {
    if (!assignment.expired) fromRole(assignmentSlug(assignment), own);
  }
  for (const group of membership.viaGroups) {
    const via = group.organization
      ? `organization:${group.organization.slug} group:${group.slug}`
      : `group:${group.slug}`;
    for (const slug of group.roles) fromRole(slug, via);
  }
  for (const privilege of privileges) {
    if (privilege.expired) continue;
    for (const [ruleIndex, rule] of privilege.permissions.entries()) {
      out.push({
        effect: rule.inverted ? 'forbid' : 'allow',
        source: 'privilege',
        slug: privilege.slug,
        via: own,
        ruleIndex,
        rule,
      });
    }
  }
  return out;
}

/** The actions an address can be checked for: the ones `secrets` takes. */
const secretActions = ['describeSecret', 'readValue', 'create', 'edit', 'delete'];

/** An address splits into the folder it is in and the key itself. */
export function splitAddress(address: string): { secretPath?: string; secretName?: string } {
  const trimmed = address.trim();
  if (!trimmed) return {};
  const cut = trimmed.lastIndexOf('/');
  if (cut < 0) return { secretPath: '/', secretName: trimmed };
  const path = trimmed.slice(0, cut) || '/';
  const name = trimmed.slice(cut + 1);
  return name ? { secretPath: path, secretName: name } : { secretPath: path };
}

type EffectiveAccessProps = {
  environments: { slug: string; name: string }[];
  roles: Role[];
  /** Everything that applies, for the counts and the full list. */
  rules: MatchedRule[];
  counts: { roles: number; privileges: number };
  onCheck: (query: Omit<PermissionCheckRequest, 'subject'>) => void;
  answer?: PermissionCheck | null;
  isPending?: boolean;
  error?: unknown;
};

/**
 * The `permissions:check` call, as a question and an answer. It names the role,
 * how the principal holds it and which rule decided, so the answer to "why" is
 * always something that can be edited.
 */
function EffectiveAccess({
  environments,
  roles,
  rules,
  counts,
  onCheck,
  answer,
  isPending,
  error,
}: EffectiveAccessProps) {
  const [environment, setEnvironment] = useState(environments[0]?.slug ?? '');
  const [address, setAddress] = useState('');
  const [action, setAction] = useState('readValue');
  const [showAll, setShowAll] = useState(false);

  function submit(event: FormEvent) {
    event.preventDefault();
    onCheck({ on: 'secrets', action, environment, ...splitAddress(address) });
  }

  return (
    <div className="space-y-5">
      <form onSubmit={submit} className="space-y-3">
        <div className="flex flex-wrap items-end gap-2">
          <Field className="w-32">
            <FieldLabel htmlFor="effective-environment">
              {m.access_effective_environment()}
            </FieldLabel>
            <Select
              items={environments.map((e) => ({ value: e.slug, label: e.slug }))}
              value={environment}
              onValueChange={(value) => setEnvironment(value as string)}
            >
              <SelectTrigger id="effective-environment">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {environments.map((e) => (
                  <SelectItem key={e.slug} value={e.slug}>
                    <bdi dir="ltr">{e.slug}</bdi>
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Field className="min-w-52 flex-1">
            <FieldLabel htmlFor="effective-address">{m.access_effective_address()}</FieldLabel>
            <Input
              id="effective-address"
              isMono
              dir="ltr"
              spellCheck={false}
              autoComplete="off"
              placeholder={m.access_effective_address_hint()}
              value={address}
              onChange={(event) => setAddress(event.target.value)}
            />
          </Field>
        </div>
        <div className="flex flex-wrap items-end gap-2">
          <Field className="min-w-40 flex-1">
            <FieldLabel htmlFor="effective-action">{m.access_effective_action()}</FieldLabel>
            <Select
              items={secretActions.map((value) => ({ value, label: actionWords(value) }))}
              value={action}
              onValueChange={(value) => setAction(value as string)}
            >
              <SelectTrigger id="effective-action">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {secretActions.map((value) => (
                  <SelectItem key={value} value={value}>
                    {actionWords(value)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <Button type="submit" isPending={isPending}>
            {m.access_effective_check()}
          </Button>
        </div>
        <FieldError>{error ? describeError(error) : null}</FieldError>
      </form>

      {answer ? (
        <div className="space-y-3">
          <p
            role="status"
            className={`flex items-center gap-2 text-[15px] font-semibold ${
              answer.allowed ? 'text-success' : 'text-danger'
            }`}
          >
            {answer.allowed ? <CheckIcon className="size-4" /> : <XIcon className="size-4" />}
            {answer.allowed ? m.access_effective_allowed() : m.access_effective_denied()}
            <span className="font-normal text-accent">
              {answer.reason === 'forbidden'
                ? m.access_effective_reason_forbidden()
                : answer.reason === 'allowed'
                  ? m.access_effective_reason_allowed()
                  : m.access_effective_reason_no_rule()}
            </span>
          </p>
          {answer.matched.length === 0 ? (
            <p className="text-sm text-accent">{m.access_effective_no_match()}</p>
          ) : (
            <ul className="space-y-2">
              {answer.matched.map((matched, index) => (
                <MatchedRuleRow key={index} matched={matched} roles={roles} />
              ))}
            </ul>
          )}
        </div>
      ) : null}

      <section className="space-y-2 border-t border-border pt-4">
        <h3 className="text-sm font-medium">{m.access_effective_everything()}</h3>
        <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-accent">
          <Count label={m.access_effective_counts_roles()} value={counts.roles} />
          <Count label={m.access_effective_counts_privileges()} value={counts.privileges} />
          <Count label={m.access_effective_counts_rules()} value={rules.length} />
          <Button variant="ghost" size="xs" onClick={() => setShowAll(!showAll)}>
            {showAll ? m.access_effective_hide_all() : m.access_effective_show_all()}
          </Button>
        </p>
        {showAll ? (
          <ul className="space-y-2">
            {rules.map((rule, index) => (
              <MatchedRuleRow key={index} matched={rule} roles={roles} />
            ))}
          </ul>
        ) : null}
      </section>
    </div>
  );
}

function Count({ label, value }: { label: string; value: number }) {
  return (
    <span className="inline-flex items-center gap-1">
      {label}
      <span className="font-medium text-foreground tabular-nums">{value}</span>
    </span>
  );
}

/** Where a matched rule comes from, read out of the server's `via`. */
type Via =
  | { kind: 'direct' }
  | { kind: 'group'; group: string }
  | { kind: 'organization'; organization: string; group: string | null }
  | { kind: 'guardrail'; organization: string };

/**
 * `direct`, `group:<slug>`, `organization:<slug>`, `organization:<slug>
 * group:<slug>`, or `guardrail:<organization>/<slug>`. Anything else is shown
 * as direct rather than guessed at.
 */
function readVia(via: string): Via {
  const guardrail = /^guardrail:([^/]+)\//.exec(via);
  if (guardrail) return { kind: 'guardrail', organization: guardrail[1] };
  const organization = /^organization:(\S+)(?: group:(\S+))?$/.exec(via);
  if (organization) {
    return { kind: 'organization', organization: organization[1], group: organization[2] ?? null };
  }
  if (via.startsWith('group:')) return { kind: 'group', group: via.slice('group:'.length) };
  return { kind: 'direct' };
}

const ltr = (inner: string) => <span dir="ltr">{inner}</span>;

function ViaWords({ via }: { via: Via }) {
  switch (via.kind) {
    case 'group':
      return <Rich text={m.access_effective_via_group({ slug: via.group })} tags={{ name: ltr }} />;
    case 'organization':
      return via.group ? (
        <Rich
          text={m.access_effective_via_organization_group({
            organization: via.organization,
            slug: via.group,
          })}
          tags={{ org: ltr, name: ltr }}
        />
      ) : (
        <Rich
          text={m.access_effective_via_organization({ organization: via.organization })}
          tags={{ name: ltr }}
        />
      );
    case 'guardrail':
      return (
        <Rich
          text={m.access_effective_via_guardrail({ organization: via.organization })}
          tags={{ name: ltr }}
        />
      );
    case 'direct':
      return m.access_effective_via_direct();
  }
}

/**
 * One rule, with what it is in (a role, an additional privilege, or one of
 * the organization's guardrails) and how the principal comes to hold it.
 */
/** One rule that matched, what it does, and where the principal holds it. */
export function MatchedRuleRow({ matched, roles }: { matched: MatchedRule; roles: Role[] }) {
  const via = readVia(matched.via);
  return (
    <li className="flex gap-2">
      <Badge variant={matched.effect === 'allow' ? 'success' : 'danger'} className="mt-0.5">
        {matched.effect === 'allow' ? m.access_effective_allow() : m.access_effective_forbid()}
      </Badge>
      <div className="min-w-0 text-sm">
        <div className="flex flex-wrap items-center gap-x-2">
          <bdi className="font-medium">
            {matched.source === 'role' ? roleDisplayName(matched.slug, roles) : matched.slug}
          </bdi>
          <span className="text-accent">
            {matched.source === 'privilege' ? (
              <span>{m.access_effective_source_privilege()} </span>
            ) : matched.source === 'guardrail' ? (
              <span>{m.access_effective_source_guardrail()} </span>
            ) : null}
            <span>
              <ViaWords via={via} />
            </span>
            <span className="text-muted"> · </span>
            <span>{m.access_effective_rule_index({ index: matched.ruleIndex + 1 })}</span>
          </span>
        </div>
        <div className="text-accent">
          <RuleWords rule={matched.rule} />
        </div>
      </div>
    </li>
  );
}

export { EffectiveAccess };
export type { EffectiveAccessProps };
