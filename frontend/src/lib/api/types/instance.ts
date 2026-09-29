import type { HideableRole, InstancePrivilegeKind, RequireMfa } from './enums';
import type { Project } from './projects';
import type { GroupSubject, PersonRef, Subject, TemporaryGrant } from './refs';
import type { Rule } from './rules';

// Instance-wide administration (P2 §6, §8): the two-step verification
// requirement, which built-in roles are hidden everywhere, who besides an
// instance admin may create a project, and the admin's view of every project.

export interface InstanceSettings {
  requireMfa: RequireMfa;
  hiddenBuiltInRoles: HideableRole[];
  /** How many active users have no second factor yet, right now. */
  usersWithoutMfa: number;
  /** Memberships now holding each built-in slug, for the hide confirmation. */
  hiddenRoleAssignments: Partial<Record<HideableRole, number>>;
}

/** Either field alone; the server replaces hiddenBuiltInRoles whole. */
export type UpdateInstanceSettingsRequest = Partial<
  Pick<InstanceSettings, 'requireMfa' | 'hiddenBuiltInRoles'>
>;

/** Who besides an instance admin may create a project (D03, D04, P2 §8). */
export interface InstancePrivilege extends TemporaryGrant {
  id: string;
  subject: Subject<InstancePrivilegeKind>;
  user: PersonRef | null;
  group: GroupSubject | null;
  permissions: Rule[];
  /** Who granted it, when the server knows. */
  createdBy: PersonRef | null;
  createdAt: string;
}

export interface CreateInstancePrivilegeRequest {
  subject: Subject<InstancePrivilegeKind>;
  permissions: Rule[];
  temporaryRange?: string;
}

/**
 * The admin view of a project: everything `Project` has, plus who holds
 * `admin` here, which only the `?all=true` listing carries.
 */
export interface AdminProject extends Project {
  admins: PersonRef[];
}
