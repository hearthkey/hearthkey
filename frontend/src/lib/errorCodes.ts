/**
 * Every error code the backend can return, copied from its README code table.
 * `describeError` in api/errors.ts must have a message for each one, which client.test.ts
 * asserts: adding a code to the backend fails the frontend's tests until its
 * sentence exists, which is the right amount of friction.
 */
export const errorCodes = [
  // 400
  'body_too_large',
  'body_empty',
  'body_malformed',
  'body_not_single_object',
  'path_invalid',
  'key_empty',
  'key_too_long',
  'key_not_text',
  'key_wildcard',
  'key_control_chars',
  'key_shell_chars',
  'key_quotes',
  'key_whitespace',
  'key_punctuation',
  'key_colon',
  'key_non_ascii',
  'key_structure',
  'key_not_uppercase',
  'key_acknowledgement_required',
  'value_required',
  'value_too_large',
  'value_not_utf8',
  'version_invalid',
  'identity_name_empty',
  'identity_name_too_long',
  'identity_name_invalid',
  'first_name_empty',
  'first_name_too_long',
  'first_name_invalid',
  'last_name_empty',
  'last_name_too_long',
  'last_name_invalid',
  'display_name_too_long',
  'display_name_invalid',
  'locale_invalid',
  'pattern_invalid',
  'nothing_to_change',
  'email_invalid',
  'password_weak',
  'user_code_mismatch',
  'invitation_invalid',
  'reset_token_invalid',
  'email_change_invalid',
  'photo_type_unsupported',
  'photo_dimensions_too_large',
  'photo_unreadable',
  // 401
  'unauthorized',
  'invalid_credentials',
  'current_password_incorrect',
  // 403
  'cross_site_request',
  'user_session_required',
  'identity_cannot_write',
  'permission_denied',
  // 404
  'secret_not_found',
  'identity_not_found',
  'project_not_found',
  'environment_not_found',
  'folder_not_found',
  'login_request_not_found',
  'login_request_expired',
  'session_not_found',
  'photo_not_found',
  'route_not_found',
  // 405
  'method_not_allowed',
  'versions_read_only',
  // 409
  'identity_name_taken',
  'setup_complete',
  'already_decided',
  'email_taken',
  'mail_not_configured',
  // 413
  'photo_too_large',
  // 429
  'rate_limited',
  // 503
  'unavailable',
  // 500
  'internal_error',
] as const

export type ErrorCode = (typeof errorCodes)[number]
