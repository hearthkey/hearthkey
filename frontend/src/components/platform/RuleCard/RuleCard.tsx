import { useId } from 'react';
import type { ReactNode } from 'react';
import { AlertTriangleIcon, BanIcon, CheckIcon, Trash2Icon } from 'lucide-react';
import {
  Badge,
  Checkbox,
  Field,
  FieldError,
  FieldLabel,
  IconButton,
  Input,
  SegmentedControl,
  SegmentedControlItem,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import { matchGlob } from '@/lib/can';
import type { Rule } from '@/lib/api';
import { cn } from '@/lib/cn';
import { Rich } from '@/lib/i18n';
import {
  actionsOf,
  grantsPrivileges,
  isKnownSubject,
  readText,
  readValues,
  subjectSpec,
  subjects,
  withAction,
  withCondition,
  withInverted,
  withSubject,
  writeText,
  writeValues,
} from '@/lib/permissions';
import { m } from '@/paraglide/messages';
import { actionName, conditionName, subjectName } from './labels';

export interface RuleCardProps {
  rule: Rule;
  /** Where it sits in the document, from zero. Shown counted from one. */
  index: number;
  /** The project's environment slugs, offered by the environment condition. */
  environments: string[];
  /** Every folder path in the project, for a path glob's live check; null while unknown. */
  folderPaths?: string[] | null;
  isReadOnly?: boolean;
  /** A guardrail's rule: always a forbid, so the effect is shown and not offered. */
  isForbidOnly?: boolean;
  /** What the server said about this rule, if it said anything. */
  error?: string | null;
  onChange?: (rule: Rule) => void;
  onRemove?: () => void;
}

/**
 * One rule of a permission document, as a card. Allow or forbid, a subject,
 * the actions it covers and the conditions that narrow it.
 *
 * A forbid card is told apart by more than its colour: the border is dashed,
 * the chosen segment carries a crossed-out circle, and the line underneath
 * says what forbidding means. A rule whose subject this build does not know
 * is shown as it was written and is never edited, so an imported document
 * round-trips unchanged.
 */
function RuleCard({
  rule,
  index,
  environments,
  folderPaths = null,
  isReadOnly = false,
  isForbidOnly = false,
  error = null,
  onChange,
  onRemove,
}: RuleCardProps) {
  const isForbid = !!rule.inverted;
  const spec = subjectSpec(rule.subject);
  const held = actionsOf(rule);
  const change = (next: Rule) => onChange?.(next);
  const subjectId = useId();

  if (!spec || !isKnownSubject(rule.subject)) {
    return (
      <Shell index={index} isForbid={isForbid} isUnknown error={error}>
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">{m.roles_unknown_subject()}</Badge>
          <Badge variant="code" dir="ltr">
            {rule.subject}
          </Badge>
        </div>
        <pre
          dir="ltr"
          className="overflow-x-auto rounded-md bg-foreground/5 p-3 font-mono text-[13px] leading-relaxed"
        >
          {JSON.stringify(rule, null, 2)}
        </pre>
        <p className="text-xs leading-snug text-accent">{m.roles_unknown_subject_hint()}</p>
      </Shell>
    );
  }

  return (
    <Shell index={index} isForbid={isForbid} error={error}>
      <div className="flex flex-wrap items-center gap-3">
        <SegmentedControl
          value={isForbid ? 'forbid' : 'allow'}
          readOnly={isReadOnly || isForbidOnly}
          onValueChange={(v) => change(withInverted(rule, v === 'forbid'))}
          aria-label={m.roles_rule_effect()}
        >
          <SegmentedControlItem value="allow" tone="success">
            <CheckIcon />
            {m.roles_effect_allow()}
          </SegmentedControlItem>
          <SegmentedControlItem value="forbid" tone="danger">
            <BanIcon />
            {m.roles_effect_forbid()}
          </SegmentedControlItem>
        </SegmentedControl>
        <Select
          value={rule.subject}
          onValueChange={(v) => change(withSubject(rule, v ?? rule.subject))}
        >
          <SelectTrigger
            id={subjectId}
            size="sm"
            isDisabled={isReadOnly}
            aria-label={m.roles_rule_subject()}
            className="w-40"
          >
            <SelectValue>{(value: string) => subjectName(value)}</SelectValue>
          </SelectTrigger>
          <SelectContent>
            {subjects.map((s) => (
              <SelectItem key={s.subject} value={s.subject}>
                {subjectName(s.subject)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {isReadOnly ? null : (
          <IconButton
            variant="ghost-muted"
            size="sm"
            className="ms-auto"
            aria-label={m.roles_rule_remove({ number: index + 1 })}
            tooltip={m.common_remove()}
            onClick={onRemove}
          >
            <Trash2Icon />
          </IconButton>
        )}
      </div>

      <div role="group" aria-label={m.roles_rule_actions()} className="flex flex-wrap gap-2">
        {spec.actions.map((action) => (
          <Checkbox
            key={action}
            variant="chip"
            size="sm"
            checked={held.includes(action)}
            isDisabled={isReadOnly}
            onCheckedChange={(on) => change(withAction(rule, action, on))}
          >
            {actionName(action)}
          </Checkbox>
        ))}
      </div>
      {held.length === 0 && !isReadOnly ? (
        <FieldError>{m.roles_rule_no_action()}</FieldError>
      ) : null}

      {spec.conditions.length > 0 ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {spec.conditions.map((field) =>
            field === 'environment' ? (
              <EnvironmentCondition
                key={field}
                rule={rule}
                environments={environments}
                isReadOnly={isReadOnly}
                onChange={change}
              />
            ) : (
              <PatternCondition
                key={field}
                rule={rule}
                field={field}
                folderPaths={field === 'secretPath' ? folderPaths : null}
                isReadOnly={isReadOnly}
                onChange={change}
              />
            ),
          )}
        </div>
      ) : null}

      {isForbid ? (
        <p className="flex items-start gap-2 text-xs leading-snug text-accent">
          <BanIcon aria-hidden className="mt-px size-3.5 shrink-0" />
          {m.roles_forbid_hint()}
        </p>
      ) : null}

      {grantsPrivileges(rule) ? (
        <div
          role="alert"
          className="flex items-start gap-2 rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm leading-snug text-warning"
        >
          <AlertTriangleIcon aria-hidden className="mt-0.5 size-4 shrink-0" />
          <span>{m.roles_grant_warning()}</span>
        </div>
      ) : null}
    </Shell>
  );
}

/**
 * A whole document, read-only: the list a built-in role expands into, and
 * what an editor shows to someone who may look but not change.
 */
function RoleCards({
  permissions,
  environments,
  folderPaths = null,
}: {
  permissions: Rule[];
  environments: string[];
  folderPaths?: string[] | null;
}) {
  if (permissions.length === 0) {
    return <p className="text-sm text-accent">{m.roles_no_rules()}</p>;
  }
  return (
    <ul aria-label={m.roles_tab_rules()} className="flex flex-col gap-3">
      {permissions.map((rule, index) => (
        <RuleCard
          key={index}
          rule={rule}
          index={index}
          environments={environments}
          folderPaths={folderPaths}
          isReadOnly
        />
      ))}
    </ul>
  );
}

function Shell({
  index,
  isForbid,
  isUnknown,
  error,
  children,
}: {
  index: number;
  isForbid: boolean;
  isUnknown?: boolean;
  error: string | null;
  children: ReactNode;
}) {
  return (
    <li
      data-slot="rule-card"
      data-effect={isForbid ? 'forbid' : 'allow'}
      data-index={index}
      className={cn(
        'flex flex-col gap-4 rounded-lg border bg-container p-4',
        isForbid ? 'border-2 border-dashed border-danger/40' : 'border-border',
        isUnknown && 'border-dashed border-border bg-transparent',
      )}
    >
      {children}
      <FieldError>{error}</FieldError>
    </li>
  );
}

function EnvironmentCondition({
  rule,
  environments,
  isReadOnly,
  onChange,
}: {
  rule: Rule;
  environments: string[];
  isReadOnly: boolean;
  onChange: (rule: Rule) => void;
}) {
  const read = readValues(rule.conditions?.environment);
  const label = conditionName('environment');
  const id = useId();
  if (read.kind !== 'values') return <Unsupported label={label} />;
  // A slug the project no longer has is still offered, so that opening a role
  // and saving it does not silently drop what the document says.
  const options = [...new Set([...environments, ...read.values])];
  return (
    <Field>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <Select
        multiple
        value={read.values}
        onValueChange={(v) => onChange(withCondition(rule, 'environment', writeValues(v)))}
      >
        <SelectTrigger id={id} size="sm" isDisabled={isReadOnly}>
          <SelectValue placeholder={m.roles_condition_any()}>
            {(chosen: string[]) =>
              chosen.length === 0 ? null : (
                <span className="flex flex-wrap items-center gap-1">
                  {chosen.map((slug) => (
                    <Badge key={slug} variant="code" dir="ltr">
                      {slug}
                    </Badge>
                  ))}
                </span>
              )
            }
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {options.map((slug) => (
            <SelectItem key={slug} value={slug}>
              <span dir="ltr">{slug}</span>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

function PatternCondition({
  rule,
  field,
  folderPaths,
  isReadOnly,
  onChange,
}: {
  rule: Rule;
  field: string;
  folderPaths: string[] | null;
  isReadOnly: boolean;
  onChange: (rule: Rule) => void;
}) {
  const read = readText(rule.conditions?.[field]);
  const label = conditionName(field);
  const id = useId();
  if (read.kind !== 'text') return <Unsupported label={label} />;
  return (
    <Field>
      <FieldLabel htmlFor={id} hint={read.isGlob ? m.roles_condition_glob() : undefined}>
        {label}
      </FieldLabel>
      <Input
        id={id}
        size="sm"
        isMono
        dir="ltr"
        spellCheck={false}
        autoComplete="off"
        disabled={isReadOnly}
        value={read.text}
        placeholder={m.roles_condition_any()}
        onChange={(e) => onChange(withCondition(rule, field, writeText(e.target.value)))}
      />
      {read.isGlob && folderPaths ? <GlobMatches glob={read.text} paths={folderPaths} /> : null}
    </Field>
  );
}

/** What the glob being typed matches in this project, right now. */
function GlobMatches({ glob, paths }: { glob: string; paths: string[] }) {
  const matched = paths.filter((path) => matchGlob(glob, path));
  if (matched.length === 0) {
    return <p className="text-xs leading-snug text-accent">{m.roles_glob_matches_none()}</p>;
  }
  return (
    <p className="text-xs leading-snug text-success">
      <Rich
        text={m.roles_glob_matches({ count: matched.length, paths: matched.join(', ') })}
        tags={{ paths: (inner) => <span dir="ltr">{inner}</span> }}
      />
    </p>
  );
}

function Unsupported({ label }: { label: string }) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <p className="text-xs leading-snug text-accent">{m.roles_condition_unsupported()}</p>
    </Field>
  );
}

export { RoleCards, RuleCard };
