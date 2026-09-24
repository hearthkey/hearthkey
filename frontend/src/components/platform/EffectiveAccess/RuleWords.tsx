import { Fragment } from 'react';
import type { ReactNode } from 'react';
import type { Condition, Rule } from '@/lib/can';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

// A rule in words, as the effective-access sheet reads one out: what it is
// about, what it covers, and where it applies.

const subjects: Record<string, () => string> = {
  secrets: () => m.access_subject_secrets(),
  'secret-folders': () => m.access_subject_secret_folders(),
  environments: () => m.access_subject_environments(),
  member: () => m.access_subject_member(),
  identity: () => m.access_subject_identity(),
  groups: () => m.access_subject_groups(),
  role: () => m.access_subject_role(),
  project: () => m.access_subject_project(),
  'audit-logs': () => m.access_subject_audit_logs(),
};

const actions: Record<string, () => string> = {
  describeSecret: () => m.access_action_describe_secret(),
  readValue: () => m.access_action_read_value(),
  read: () => m.access_action_read(),
  create: () => m.access_action_create(),
  edit: () => m.access_action_edit(),
  delete: () => m.access_action_delete(),
  'grant-privileges': () => m.access_action_grant_privileges(),
};

/** A subject or action this version does not know keeps the name it arrived with. */
export const subjectWords = (subject: string) => subjects[subject]?.() ?? subject;
export const actionWords = (action: string) => actions[action]?.() ?? action;

const code = (inner: string) => (
  <code dir="ltr" className="font-mono text-[13px]">
    {inner}
  </code>
);

function conditionWords(field: string, condition: Condition): ReactNode {
  const object = typeof condition === 'object' && condition !== null ? condition : null;
  const glob = object?.$glob !== undefined;
  const raw =
    typeof condition === 'string'
      ? condition
      : (object?.$eq ?? object?.$neq ?? object?.$glob ?? object?.$in?.join(', '));
  // An operator this version cannot read never becomes a sentence that claims
  // to know what the rule covers.
  if (raw === undefined) return m.access_rule_unreadable();
  const value = object?.$neq !== undefined ? m.access_rule_not({ value: raw }) : raw;
  if (field === 'environment') {
    return <Rich text={m.access_rule_environment({ environments: value })} tags={{ code }} />;
  }
  if (field === 'secretPath') {
    const text = glob
      ? m.access_rule_path({ path: value })
      : m.access_rule_path_is({ path: value });
    return <Rich text={text} tags={{ code }} />;
  }
  if (field === 'secretName') {
    const text = glob
      ? m.access_rule_name({ pattern: value })
      : m.access_rule_name_is({ name: value });
    return <Rich text={text} tags={{ code }} />;
  }
  return <Rich text={m.access_rule_other({ field, value })} tags={{ code }} />;
}

/** "secrets · describe, read value · everywhere" */
function RuleWords({ rule }: { rule: Rule }) {
  const list = Array.isArray(rule.action) ? rule.action : [rule.action];
  const conditions = Object.entries(rule.conditions ?? {});
  const parts: ReactNode[] = [
    subjectWords(rule.subject),
    list.map(actionWords).join(', '),
    ...(conditions.length === 0
      ? [m.access_rule_everywhere()]
      : conditions.map(([field, condition]) => conditionWords(field, condition))),
  ];
  return (
    <>
      {parts.map((part, index) => (
        <Fragment key={index}>
          {index > 0 ? <span className="text-muted"> · </span> : null}
          {part}
        </Fragment>
      ))}
    </>
  );
}

export { RuleWords };
