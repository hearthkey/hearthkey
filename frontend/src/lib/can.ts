/**
 * The permission document, and a small evaluator for it.
 *
 * The document is exactly what the server stores and serves: a list of rules,
 * each naming a subject, the actions it covers and the conditions under which
 * it applies. `can()` answers the same question the server answers, with the
 * same forbid-wins rule and the same glob semantics, and is used **only to
 * hide controls a caller cannot use**. The server remains the authority: every
 * write still goes through it and can still be refused.
 */

/** One condition's test. A bare string means `$eq`. */
export type Condition =
  | string
  | {
      $eq?: string;
      $neq?: string;
      $in?: string[];
      $glob?: string;
    };

/**
 * One rule. `inverted` makes it a forbid rule. A document may name subjects
 * and actions this version does not have (a role imported from elsewhere):
 * they are kept and simply never match a question we ask.
 */
export interface Rule {
  subject: string;
  action: string | string[];
  inverted?: boolean;
  conditions?: Record<string, Condition>;
}

/** What is being acted on, as far as the caller knows it. */
export interface Resource {
  environment?: string;
  secretPath?: string;
  secretName?: string;
}

/** True, false, or "this condition cannot be read", which never widens a rule. */
type Verdict = boolean | 'unreadable';

const escapeRegExp = (s: string) => s.replace(/[.+?^${}()|[\]\\]/g, '\\$&');

/**
 * One segment of a glob against one segment of a value: `*` stands for any run
 * of characters that does not cross a separator. A segment with no `*` is an
 * ordinary comparison.
 */
function segmentMatches(pattern: string, value: string): boolean {
  if (!pattern.includes('*')) return pattern === value;
  const source = '^' + pattern.split('*').map(escapeRegExp).join('[^/]*') + '$';
  return new RegExp(source).test(value);
}

function segmentsMatch(pattern: string[], value: string[]): boolean {
  if (pattern.length === 0) return value.length === 0;
  const [head, ...rest] = pattern;
  // `**` as a whole segment stands for any number of segments, none included,
  // so /jellyfin/** covers /jellyfin as well as everything below it.
  if (head === '**') {
    for (let i = 0; i <= value.length; i++) {
      if (segmentsMatch(rest, value.slice(i))) return true;
    }
    return false;
  }
  if (value.length === 0) return false;
  return segmentMatches(head, value[0]) && segmentsMatch(rest, value.slice(1));
}

/**
 * The glob semantics of the permission document: `*` matches within one
 * segment, `**` as a whole segment matches any number of segments including
 * none. The backend's `model.MatchGlob` is the specification; this must agree
 * with it, and its table test is the same table as `can.test.ts`.
 */
export function matchGlob(pattern: string, value: string): boolean {
  return segmentsMatch(pattern.split('/'), value.split('/'));
}

function conditionHolds(condition: Condition, value: string | undefined): Verdict {
  // The caller did not ask about this field, so a rule that turns on it is not
  // about the question being asked and does not match either way.
  if (value === undefined) return false;
  if (typeof condition === 'string') return condition === value;
  if (condition === null || typeof condition !== 'object') return 'unreadable';
  const tests = Object.entries(condition);
  if (tests.length === 0) return 'unreadable';
  for (const [operator, operand] of tests) {
    switch (operator) {
      case '$eq':
        if (operand !== value) return false;
        break;
      case '$neq':
        if (operand === value) return false;
        break;
      case '$in':
        if (!Array.isArray(operand) || !operand.includes(value)) return false;
        break;
      case '$glob':
        if (typeof operand !== 'string' || !matchGlob(operand, value)) return false;
        break;
      default:
        // The server refuses unknown operators, so one here means a document
        // this build cannot read.
        return 'unreadable';
    }
  }
  return true;
}

function ruleMatches(rule: Rule, subject: string, action: string, resource: Resource): boolean {
  if (rule.subject !== subject) return false;
  const actions = Array.isArray(rule.action) ? rule.action : [rule.action];
  if (!actions.includes(action)) return false;
  const fields = resource as Record<string, string | undefined>;
  for (const [field, condition] of Object.entries(rule.conditions ?? {})) {
    const held = conditionHolds(condition, fields[field]);
    // A condition that cannot be read never widens what the document says: it
    // keeps an allow rule from matching and leaves a forbid rule matching.
    if (held === 'unreadable') {
      if (rule.inverted) continue;
      return false;
    }
    if (!held) return false;
  }
  return true;
}

/**
 * Whether the caller's own rules allow `action` on `subject`. An action is
 * allowed when at least one allow rule matches it and no forbid rule does;
 * order does not matter, within a role or across roles.
 */
export function can(
  permissions: Rule[],
  subject: string,
  action: string,
  resource: Resource = {},
): boolean {
  let allowed = false;
  for (const rule of permissions) {
    if (!ruleMatches(rule, subject, action, resource)) continue;
    if (rule.inverted) return false;
    allowed = true;
  }
  return allowed;
}
