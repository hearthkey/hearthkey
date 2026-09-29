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
  ProjectRole,
} from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { roleDisplayName } from '../RoleChips';
import { RuleWords, actionWords } from './RuleWords';

/**
 * Everything the principal's rules say, gathered the way the server gathers
 * them: the roles held directly, the roles held through each group, then the
 * additional privileges. Expired grants are left out, as the resolution query
 * leaves them out.
 */
export function heldRules(
  membership: Membership,
  roles: ProjectRole[],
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
  for (const assignment of membership.roles) {
    if (!assignment.expired) fromRole(assignmentSlug(assignment), 'direct');
  }
  for (const group of membership.viaGroups) {
    for (const slug of group.roles) fromRole(slug, `group:${group.slug}`);
  }
  for (const privilege of privileges) {
    if (privilege.expired) continue;
    for (const [ruleIndex, rule] of privilege.permissions.entries()) {
      out.push({
        effect: rule.inverted ? 'forbid' : 'allow',
        source: 'privilege',
        slug: privilege.slug,
        via: 'direct',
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
  roles: ProjectRole[];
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
                <RuleRow key={index} matched={matched} roles={roles} />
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
              <RuleRow key={index} matched={rule} roles={roles} />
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

/** One rule, with the role it is in and how the principal holds that role. */
function RuleRow({ matched, roles }: { matched: MatchedRule; roles: ProjectRole[] }) {
  const group = matched.via.startsWith('group:') ? matched.via.slice('group:'.length) : null;
  return (
    <li className="flex gap-2">
      <Badge variant={matched.effect === 'allow' ? 'success' : 'danger'} className="mt-0.5">
        {matched.effect === 'allow' ? m.access_effective_allow() : m.access_effective_forbid()}
      </Badge>
      <div className="min-w-0 text-sm">
        <div className="flex flex-wrap items-center gap-x-2">
          <bdi className="font-medium">
            {matched.source === 'privilege' ? matched.slug : roleDisplayName(matched.slug, roles)}
          </bdi>
          <span className="text-accent">
            {matched.source === 'privilege' ? (
              <span>{m.access_effective_source_privilege()}</span>
            ) : null}
            <span>
              {group ? (
                <Rich
                  text={m.access_effective_via_group({ slug: group })}
                  tags={{ name: (inner) => <span dir="ltr">{inner}</span> }}
                />
              ) : (
                m.access_effective_via_direct()
              )}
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
