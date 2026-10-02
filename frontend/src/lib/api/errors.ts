import { m } from '@/paraglide/messages';
import type { ErrorCode } from '../errorCodes';
import { durationOf } from '../format';
import { roleName } from '../roles';
import { ApiError } from './client';
import type { ErrorBody } from './types';

type Params = Record<string, unknown>;

const num = (v: unknown, fallback: number) => (typeof v === 'number' ? v : fallback);
const str = (v: unknown) => (typeof v === 'string' ? v : '');

/**
 * Whether an `environment_slug_in_use` refusal counts the project's
 * organization's own roles, privileges or guardrails, which no rewrite from
 * the project reaches.
 */
export const organizationNamesSlug = (p: Params) =>
  num(p.organizationRoles, 0) + num(p.organizationPrivileges, 0) + num(p.guardrails, 0) > 0;

/** The key rules no server configuration turns off; `secrets.ts` uses them too. */
export const maxKeyLength = 256;

/**
 * One sentence per backend error code. `errorCodes.ts` is the list copied from
 * the backend README, and client.test.ts asserts this table covers every entry.
 */
const byCode: Record<string, (p: Params) => string> = {
  body_too_large: (p) => m.error_body_too_large({ max: num(p.max, 0) }),
  body_empty: () => m.error_body_empty(),
  body_malformed: () => m.error_body_malformed(),
  body_not_single_object: () => m.error_body_not_single_object(),
  path_invalid: () => m.error_path_invalid(),
  key_empty: () => m.error_key_empty(),
  key_too_long: (p) => m.error_key_too_long({ max: num(p.max, maxKeyLength) }),
  key_not_text: () => m.error_key_not_text(),
  key_wildcard: () => m.error_key_wildcard(),
  key_slash: () => m.error_key_slash(),
  key_control_chars: () => m.error_key_control_chars(),
  key_shell_chars: (p) => m.error_key_shell_chars({ found: str(p.found) }),
  key_quotes: (p) => m.error_key_quotes({ found: str(p.found) }),
  key_whitespace: () => m.error_key_whitespace(),
  key_punctuation: (p) => m.error_key_punctuation({ found: str(p.found) }),
  key_colon: () => m.error_key_colon(),
  key_non_ascii: (p) => m.error_key_non_ascii({ found: str(p.found) }),
  key_structure: () => m.error_key_structure(),
  key_not_uppercase: (p) => m.error_key_not_uppercase({ found: str(p.found) }),
  key_acknowledgement_required: () => m.error_key_acknowledgement_required(),
  value_required: () => m.error_value_required(),
  value_too_large: (p) => m.error_value_too_large({ max: num(p.max, 0) }),
  value_not_utf8: () => m.error_value_not_utf8(),
  version_invalid: () => m.error_version_invalid(),
  identity_name_empty: () => m.error_identity_name_empty(),
  identity_name_too_long: (p) => m.error_identity_name_too_long({ max: num(p.max, 0) }),
  identity_name_invalid: () => m.error_identity_name_invalid(),
  first_name_empty: () => m.error_first_name_empty(),
  first_name_too_long: (p) => m.error_first_name_too_long({ max: num(p.max, 0) }),
  first_name_invalid: () => m.error_first_name_invalid(),
  last_name_empty: () => m.error_last_name_empty(),
  last_name_too_long: (p) => m.error_last_name_too_long({ max: num(p.max, 0) }),
  last_name_invalid: () => m.error_last_name_invalid(),
  display_name_too_long: (p) => m.error_display_name_too_long({ max: num(p.max, 0) }),
  display_name_invalid: () => m.error_display_name_invalid(),
  locale_invalid: () => m.error_locale_invalid(),
  slug_invalid: () => m.error_slug_invalid(),
  name_empty: () => m.error_name_empty(),
  name_too_long: (p) => m.error_name_too_long({ max: num(p.max, 0) }),
  name_invalid: () => m.error_name_invalid(),
  description_too_long: (p) => m.error_description_too_long({ max: num(p.max, 0) }),
  // The rule the server refused, counted from one for the person reading it,
  // and its reason code: there is no fixed set of reasons, so the code
  // itself is shown rather than a sentence that might be wrong.
  permissions_invalid: (p) =>
    m.error_permissions_invalid({ rule: num(p.index, 0) + 1, reason: str(p.reason) }),
  role_cannot_be_hidden: () => m.error_role_cannot_be_hidden(),
  nothing_to_change: () => m.error_nothing_to_change(),
  temporary_range_invalid: () => m.error_temporary_range_invalid(),
  field_not_supported: (p) => m.error_field_not_supported({ field: str(p.field) }),
  email_invalid: () => m.error_email_invalid(),
  password_weak: (p) => m.error_password_weak({ min: num(p.min, 8), max: num(p.max, 1024) }),
  user_code_mismatch: () => m.error_user_code_mismatch(),
  invitation_invalid: () => m.error_invitation_invalid(),
  reset_token_invalid: () => m.error_reset_token_invalid(),
  email_change_invalid: () => m.error_email_change_invalid(),
  photo_type_unsupported: () => m.error_photo_type_unsupported(),
  photo_dimensions_too_large: () => m.error_photo_dimensions_too_large(),
  photo_unreadable: () => m.error_photo_unreadable(),
  too_many_environments: (p) => m.error_too_many_environments({ max: num(p.max, 0) }),
  limit_invalid: (p) => m.error_limit_invalid({ max: num(p.max, 0) }),
  cursor_invalid: () => m.error_cursor_invalid(),
  confirmation_mismatch: () => m.error_confirmation_mismatch(),
  too_many_paths: (p) => m.error_too_many_paths({ max: num(p.max, 32) }),
  path_too_long: (p) => m.error_path_too_long({ max: num(p.max, 0) }),
  folder_too_deep: (p) => m.error_folder_too_deep({ max: num(p.max, 32) }),
  setting_invalid: () => m.error_setting_invalid(),
  // Moving a project out of its organization while principals it owns are
  // still members carries their counts; every other refusal carries none.
  principal_out_of_scope: (p) =>
    typeof p.users === 'number'
      ? m.error_principal_out_of_scope_members({
          users: num(p.users, 0),
          identities: num(p.identities, 0),
          groups: num(p.groups, 0),
        })
      : m.error_principal_out_of_scope(),
  // The challenge between the two steps of a sign-in: burnt by five wrong
  // codes, spent, or expired. One sentence for all of them, as with a dead
  // link, and it says the only way on: start again from the password.
  mfa_token_invalid: () => m.error_mfa_token_invalid(),
  // Both second-step codes carry `attemptsLeft`, so one dialog counts down
  // whichever it is offering. A step-up with no code has no challenge to
  // count against and sends no params, which is what the plural of zero says.
  mfa_code_invalid: (p) => m.error_mfa_code_invalid({ count: num(p.attemptsLeft, 0) }),
  recovery_code_invalid: (p) => m.error_recovery_code_invalid({ count: num(p.attemptsLeft, 0) }),
  passkey_registration_failed: () => m.error_passkey_registration_failed(),
  passkey_assertion_failed: () => m.error_passkey_assertion_failed(),
  unauthorized: () => m.error_unauthorized(),
  invalid_credentials: () => m.error_invalid_credentials(),
  current_password_incorrect: () => m.error_current_password_incorrect(),
  account_disabled: () => m.error_account_disabled(),
  setup_token_invalid: () => m.error_setup_token_invalid(),
  cross_site_request: () => m.error_cross_site_request(),
  user_session_required: () => m.error_user_session_required(),
  permission_denied: () => m.error_permission_denied(),
  // Raised into a dialog rather than a sentence; the sentence is what shows
  // if a call reaches a page that has no step-up dialog to open.
  step_up_required: () => m.error_step_up_required(),
  // The organization's door: every route under one of its projects answers
  // these, naming it. `RouteError` turns each into a page of its own that
  // says what to do; this is the sentence anywhere else.
  mfa_required_by_organization: (p) =>
    m.error_mfa_required_by_organization({ organization: str(p.organizationName) }),
  organization_session_expired: (p) =>
    m.error_organization_session_expired({ organization: str(p.organizationName) }),
  organization_token_expired: (p) =>
    m.error_organization_token_expired({ organization: str(p.organizationName) }),
  secret_not_found: () => m.error_secret_not_found(),
  identity_not_found: () => m.error_identity_not_found(),
  project_not_found: () => m.error_project_not_found(),
  environment_not_found: () => m.error_environment_not_found(),
  role_not_found: () => m.error_role_not_found(),
  folder_not_found: (p) => m.error_folder_not_found({ path: str(p.path) }),
  membership_not_found: () => m.error_membership_not_found(),
  privilege_not_found: () => m.error_privilege_not_found(),
  user_not_found: () => m.error_user_not_found(),
  group_not_found: () => m.error_group_not_found(),
  group_member_not_found: () => m.error_group_member_not_found(),
  login_request_not_found: () => m.error_login_request_not_found(),
  login_request_expired: () => m.error_login_request_expired(),
  session_not_found: () => m.error_session_not_found(),
  passkey_not_found: () => m.error_passkey_not_found(),
  photo_not_found: () => m.error_photo_not_found(),
  route_not_found: () => m.error_route_not_found(),
  instance_privilege_not_found: () => m.error_instance_privilege_not_found(),
  method_not_allowed: () => m.error_method_not_allowed(),
  versions_read_only: () => m.error_versions_read_only(),
  folder_exists: (p) => m.error_folder_exists({ path: str(p.path) }),
  folder_not_empty: () => m.error_folder_not_empty(),
  identity_name_taken: () => m.error_identity_name_taken(),
  membership_exists: () => m.error_membership_exists(),
  // Only a built-in can be hidden, so the slug always has a name to show.
  role_hidden: (p) => m.error_role_hidden({ role: roleName(str(p.role)) }),
  last_admin: () => m.error_last_admin(),
  membership_inherited: (p) =>
    m.error_membership_inherited({ organization: str(p.organizationName) }),
  external_members_not_allowed: (p) =>
    m.error_external_members_not_allowed({ organization: str(p.organizationName) }),
  cannot_modify_self: () => m.error_cannot_modify_self(),
  role_slug_taken: () => m.error_role_slug_taken(),
  role_slug_reserved: () => m.error_role_slug_reserved(),
  role_in_use: (p) => m.error_role_in_use({ count: num(p.count, 0) }),
  setup_complete: () => m.error_setup_complete(),
  already_decided: () => m.error_already_decided(),
  email_taken: () => m.error_email_taken(),
  mail_not_configured: () => m.error_mail_not_configured(),
  project_slug_taken: () => m.error_project_slug_taken(),
  environment_slug_taken: () => m.error_environment_slug_taken(),
  // In an organization's project its own documents count too, and a project
  // never rewrites those: the organization has to change them first.
  environment_slug_in_use: (p) =>
    organizationNamesSlug(p)
      ? m.error_environment_slug_in_use_organization({
          roles: num(p.organizationRoles, 0),
          privileges: num(p.organizationPrivileges, 0),
          guardrails: num(p.guardrails, 0),
        })
      : m.error_environment_slug_in_use({
          roles: num(p.roles, 0),
          privileges: num(p.privileges, 0),
        }),
  secret_exists: (p) => m.error_secret_exists({ path: str(p.path) }),
  folder_is_root: () => m.error_folder_is_root(),
  folder_move_into_self: () => m.error_folder_move_into_self(),
  group_slug_taken: () => m.error_group_slug_taken(),
  group_member_exists: () => m.error_group_member_exists(),
  privilege_exists: () => m.error_privilege_exists(),
  group_read_only: () => m.error_group_read_only(),
  user_status_invalid: (p) => m.error_user_status_invalid({ status: str(p.status) }),
  totp_already_enabled: () => m.error_totp_already_enabled(),
  totp_not_pending: () => m.error_totp_not_pending(),
  mfa_method_unavailable: () => m.error_mfa_method_unavailable(),
  mfa_required_by_policy: () => m.error_mfa_required_by_policy(),
  passkeys_unavailable: () => m.error_passkeys_unavailable(),
  photo_too_large: () => m.error_photo_too_large(),
  rate_limited: (p) => m.error_rate_limited({ seconds: num(p.retryAfter, 60) }),
  unavailable: (p) => m.error_unavailable({ reason: str(p.reason) }),
  internal_error: () => m.error_internal_error(),
  organization_not_found: () => m.error_organization_not_found(),
  organization_slug_taken: () => m.error_organization_slug_taken(),
  organization_not_empty: (p) =>
    m.error_organization_not_empty({
      projects: num(p.projects, 0),
      users: num(p.users, 0),
      identities: num(p.identities, 0),
      groups: num(p.groups, 0),
    }),
  // One code for every reason a principal cannot move into an organization:
  // an instance admin, a group with members from elsewhere, or access held
  // outside it, each with the counts that say what is in the way.
  principal_has_outside_access: (p) =>
    p.instanceAdmin === true
      ? m.error_principal_has_outside_access_admin()
      : num(p.members, 0) > 0
        ? m.error_principal_has_outside_access_members({ members: num(p.members, 0) })
        : m.error_principal_has_outside_access({
            memberships: num(p.memberships, 0),
            privileges: num(p.privileges, 0),
            groups: num(p.groups, 0),
          }),
  license_bound_elsewhere: () => m.error_license_bound_elsewhere(),
  license_read_only: () => m.error_license_read_only(),
  guardrail_not_found: () => m.error_guardrail_not_found(),
  guardrail_slug_taken: () => m.error_guardrail_slug_taken(),
  guardrail_allows: (p) => m.error_guardrail_allows({ rule: num(p.index, 0) + 1 }),
  license_invalid: () => m.error_license_invalid(),
  policy_exceeds_instance: (p) =>
    m.error_policy_exceeds_instance({ max: durationOf(num(p.max, 0)) }),
  license_required: () => m.error_license_required(),
  license_service_unreachable: () => m.error_license_service_unreachable(),
} satisfies Record<ErrorCode, (p: Params) => string>;

/**
 * The one place a failure becomes words. The server's own English never
 * reaches the screen: an unknown code shows the generic sentence with the code
 * in brackets, so a half-translated screen is impossible and the gap is
 * visible to whoever reports it.
 */
export function describeError(error: unknown): string {
  if (error instanceof ApiError) return describeCode(error.code, error.params);
  if (error instanceof TypeError) return m.error_unreachable();
  return m.error_generic();
}

/** The sentence for one code and its params: an error, or a warning the server reported. */
export function describeCode(code: string, params: Params = {}): string {
  const render = byCode[code];
  return render ? render(params) : m.error_unknown_code({ code });
}

/**
 * The findings a `key_acknowledgement_required` answer asks the user to
 * acknowledge, or null for any other error. The server writes nothing until
 * the request is repeated with `acknowledgeWarnings: true`.
 */
export function flaggedWarnings(error: unknown): ErrorBody[] | null {
  if (!(error instanceof ApiError) || error.code !== 'key_acknowledgement_required') return null;
  const raw = error.params.warnings;
  return Array.isArray(raw)
    ? raw.filter((w): w is ErrorBody => typeof w === 'object' && w !== null && 'code' in w)
    : [];
}

/** For the coverage test: the codes this table words. */
export const describedCodes = () => Object.keys(byCode);
