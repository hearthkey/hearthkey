// The closed sets of words the server uses in more than one shape. A shape
// names its field with one of these rather than spelling the union again, so
// a new value is one edit here.

/** Where a person's account stands. Only `active` may sign in. */
export type UserStatus = 'invited' | 'active' | 'disabled';

/** Instance-wide standing: `admin` sees the Administration section. A user an
 * organization owns has none, which the shapes say with null. */
export type InstanceRole = 'admin' | 'member';

/** The three kinds of principal a project membership can belong to. */
export type MemberKind = 'user' | 'identity' | 'group';

/** Who can sign in and act: a person or a machine identity. A group is a set of them. */
export type PrincipalType = Exclude<MemberKind, 'group'>;

/** Who may hold an instance privilege: a user, or a group whose users inherit it. */
export type InstancePrivilegeKind = Exclude<MemberKind, 'identity'>;

/** What adding a secret whose key is already there does in a project. */
export type SecretOverwrite = 'error' | 'warn' | 'overwrite';

/** A project's colour, one of ten the server stores by name; the chip draws it. */
export type ProjectColor =
  'red' | 'orange' | 'amber' | 'lime' | 'green' | 'teal' | 'sky' | 'blue' | 'violet' | 'pink';

/** The instance's two-step verification policy. */
export type RequireMfa = 'off' | 'admins' | 'everyone';

/** The three built-in roles a hide switch applies to; Admin has none. */
export type HideableRole = 'member' | 'viewer' | 'no-access';

/** Which level hid a built-in role. `instance` and `organization` are ceilings a project cannot lift. */
export type HiddenBy = 'instance' | 'organization' | 'project';

/** Where a membership attaches: to the project itself, or to its organization. */
export type MembershipScope = 'project' | 'organization';

/** Where a group comes from. One a directory owns is read-only here. */
export type GroupSource = 'local' | 'oidc' | 'scim' | 'ldap';

/**
 * How the account may finish signing in: a passkey, a code from an
 * authenticator, or one of the ten recovery codes. The server names them in
 * the order it prefers, strongest first, and never names one the
 * account has not got.
 */
export type MfaMethod = 'passkey' | 'totp' | 'recovery';

/** Whether a session belongs to a browser or to the CLI. */
export type SessionKind = 'browser' | 'cli';

/** Where a browser login the CLI started stands. */
export type CliLoginStatus = 'pending' | 'approved' | 'denied';
