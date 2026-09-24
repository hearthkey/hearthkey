/**
 * The vocabulary of a permission document: which subjects exist, which actions
 * each one takes, and which conditions may narrow it.
 *
 * `can.ts` evaluates a document; this file is what an editor needs to *write*
 * one. The table is the design's, not the server's: a document may name
 * subjects and actions this build has never heard of (a role imported from
 * elsewhere), and those are kept exactly as they arrived rather than edited.
 */
import type { Condition, Rule } from './can';

/** The condition fields a rule may carry, in the order they are shown. */
export type ConditionField = 'environment' | 'secretPath' | 'secretName';

export interface SubjectSpec {
  subject: string;
  /** Every action the subject takes, in the order the editor lists them. */
  actions: readonly string[];
  /** The conditions that narrow it; an empty list means the rule is all-or-nothing. */
  conditions: readonly ConditionField[];
}

/** Giving someone this is giving them the project. */
export const grantPrivileges = 'grant-privileges';

const crud = ['read', 'create', 'edit', 'delete'] as const;
const membership = [...crud, grantPrivileges] as const;

/** Every subject Hearthkey evaluates, in the order the editor offers them. */
export const subjects: readonly SubjectSpec[] = [
  {
    subject: 'secrets',
    actions: ['describeSecret', 'readValue', 'create', 'edit', 'delete'],
    conditions: ['environment', 'secretPath', 'secretName'],
  },
  { subject: 'secret-folders', actions: crud, conditions: ['environment', 'secretPath'] },
  { subject: 'environments', actions: crud, conditions: [] },
  { subject: 'member', actions: membership, conditions: [] },
  { subject: 'identity', actions: membership, conditions: [] },
  { subject: 'groups', actions: membership, conditions: [] },
  { subject: 'role', actions: crud, conditions: [] },
  { subject: 'project', actions: ['edit', 'delete'], conditions: [] },
  { subject: 'audit-logs', actions: ['read'], conditions: [] },
];

export const subjectSpec = (subject: string): SubjectSpec | undefined =>
  subjects.find((s) => s.subject === subject);

/** Whether this build knows what the subject means. Unknown ones are kept, never edited. */
export const isKnownSubject = (subject: string) => subjectSpec(subject) !== undefined;

/** A rule's actions, whether the document wrote one or a list. */
export const actionsOf = (rule: Rule): string[] =>
  Array.isArray(rule.action) ? rule.action : [rule.action];

/** Whether a rule hands out the power to grant access. A forbid rule does not. */
export const grantsPrivileges = (rule: Rule) =>
  !rule.inverted && actionsOf(rule).includes(grantPrivileges);

/** The rule an "Add rule" starts from: an allow on secrets, nothing ticked yet. */
export const newRule = (): Rule => ({ subject: 'secrets', action: [] });

/**
 * How a condition reads in a card. `unsupported` is a shape the cards cannot
 * express ( `$neq`, an `$in` of environments the project does not have, a glob
 * where a set is expected): the card shows it and sends the reader to the JSON
 * tab rather than quietly rewriting what the document says.
 */
export type ReadableCondition =
  | { kind: 'values'; values: string[] }
  | { kind: 'text'; text: string; isGlob: boolean }
  | { kind: 'unsupported' };

const operators = (condition: Condition): [string, unknown][] =>
  typeof condition === 'string' ? [['$eq', condition]] : Object.entries(condition ?? {});

/** A condition as a set of exact values: a bare string, `$eq`, or `$in`. */
export function readValues(condition: Condition | undefined): ReadableCondition {
  if (condition === undefined) return { kind: 'values', values: [] };
  const tests = operators(condition);
  if (tests.length !== 1) return { kind: 'unsupported' };
  const [operator, operand] = tests[0];
  if (operator === '$eq' && typeof operand === 'string')
    return { kind: 'values', values: [operand] };
  if (operator === '$in' && Array.isArray(operand) && operand.every((v) => typeof v === 'string')) {
    return { kind: 'values', values: operand as string[] };
  }
  return { kind: 'unsupported' };
}

/** A condition as one pattern: a bare string or `$eq` is exact, `$glob` is a glob. */
export function readText(condition: Condition | undefined): ReadableCondition {
  if (condition === undefined) return { kind: 'text', text: '', isGlob: false };
  const tests = operators(condition);
  if (tests.length !== 1) return { kind: 'unsupported' };
  const [operator, operand] = tests[0];
  if (typeof operand !== 'string') return { kind: 'unsupported' };
  if (operator === '$eq') return { kind: 'text', text: operand, isGlob: false };
  if (operator === '$glob') return { kind: 'text', text: operand, isGlob: true };
  return { kind: 'unsupported' };
}

/** A set of values back into a condition. One value is a bare string, as D09 writes it. */
export function writeValues(values: string[]): Condition | undefined {
  if (values.length === 0) return undefined;
  if (values.length === 1) return values[0];
  return { $in: values };
}

/** A pattern back into a condition: a `*` anywhere makes it a glob. */
export function writeText(text: string): Condition | undefined {
  if (text === '') return undefined;
  return text.includes('*') ? { $glob: text } : text;
}

/** A rule with one condition field set, or removed when the condition is empty. */
export function withCondition(rule: Rule, field: string, condition: Condition | undefined): Rule {
  const conditions = { ...rule.conditions };
  if (condition === undefined) delete conditions[field];
  else conditions[field] = condition;
  if (Object.keys(conditions).length === 0) {
    const next = { ...rule };
    delete next.conditions;
    return next;
  }
  return { ...rule, conditions };
}

/** A rule with one action ticked or unticked, keeping the subject's own order. */
export function withAction(rule: Rule, action: string, isOn: boolean): Rule {
  const held = new Set(actionsOf(rule));
  if (isOn) held.add(action);
  else held.delete(action);
  const order = subjectSpec(rule.subject)?.actions ?? [];
  const known = order.filter((a) => held.has(a));
  const rest = [...held].filter((a) => !order.includes(a));
  return { ...rule, action: [...known, ...rest] };
}

/**
 * A rule pointed at another subject. Actions and conditions the new subject
 * does not have are dropped, because keeping them would say something the
 * server would refuse and the card could not show.
 */
export function withSubject(rule: Rule, subject: string): Rule {
  const spec = subjectSpec(subject);
  const action = actionsOf(rule).filter((a) => spec?.actions.includes(a));
  let next: Rule = { ...rule, subject, action };
  for (const field of Object.keys(rule.conditions ?? {})) {
    if (!spec?.conditions.includes(field as ConditionField))
      next = withCondition(next, field, undefined);
  }
  return next;
}

/** A rule as allow or forbid. `inverted` is left out entirely when it is false. */
export function withInverted(rule: Rule, isInverted: boolean): Rule {
  if (!isInverted) {
    const next = { ...rule };
    delete next.inverted;
    return next;
  }
  return { ...rule, inverted: true };
}

/** The document as the JSON tab shows it. */
export const formatDocument = (rules: Rule[]) => JSON.stringify(rules, null, 2);

/** What a typed document is, before it is trusted: a list of rules, or a reason it is not. */
export type ParsedDocument =
  { ok: true; rules: Rule[] } | { ok: false; reason: 'malformed' | 'not_a_list' };

export function parseDocument(text: string): ParsedDocument {
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    return { ok: false, reason: 'malformed' };
  }
  if (!Array.isArray(value) || value.some((r) => typeof r !== 'object' || r === null)) {
    return { ok: false, reason: 'not_a_list' };
  }
  return { ok: true, rules: value as Rule[] };
}
