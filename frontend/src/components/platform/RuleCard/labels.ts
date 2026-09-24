import { m } from '@/paraglide/messages';

/**
 * What a subject and an action are called on screen. Both are keyed by the
 * slug the document uses, so the catalogue owns the words and an unknown slug
 * is shown as itself rather than translated into a guess.
 */
const subjectNames: Record<string, () => string> = {
  secrets: () => m.roles_subject_secrets(),
  'secret-folders': () => m.roles_subject_secret_folders(),
  environments: () => m.roles_subject_environments(),
  member: () => m.roles_subject_member(),
  identity: () => m.roles_subject_identity(),
  groups: () => m.roles_subject_groups(),
  role: () => m.roles_subject_role(),
  project: () => m.roles_subject_project(),
  'audit-logs': () => m.roles_subject_audit_logs(),
};

const actionNames: Record<string, () => string> = {
  describeSecret: () => m.roles_action_describe_secret(),
  readValue: () => m.roles_action_read_value(),
  read: () => m.roles_action_read(),
  create: () => m.roles_action_create(),
  edit: () => m.roles_action_edit(),
  delete: () => m.roles_action_delete(),
  'grant-privileges': () => m.roles_action_grant_privileges(),
};

export const subjectName = (subject: string) => subjectNames[subject]?.() ?? subject;

export const actionName = (action: string) => actionNames[action]?.() ?? action;

/** The label a condition field carries. */
export function conditionName(field: string): string {
  if (field === 'environment') return m.roles_condition_environment();
  if (field === 'secretPath') return m.roles_condition_secret_path();
  if (field === 'secretName') return m.roles_condition_secret_name();
  return field;
}
