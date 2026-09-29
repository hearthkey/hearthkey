// The permission document, exactly as the server stores and serves it: a list
// of rules, each naming a subject, the actions it covers and the conditions
// under which it applies. `can()` in `lib/can.ts` evaluates it.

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
