import type { GroupSource, InstanceRole } from './enums';
import type { RoleAssignment } from './access';
import type { OrganizationRef } from './organizations';
import type { IdentityRef, UserRef, Principal } from './refs';

// Groups: sets of users and identities that join projects as one, at the
// instance level or owned by an organization.

export interface Group {
  id: string;
  name: string;
  slug: string;
  description: string;
  instanceRole: InstanceRole | null;
  canCreateProjects: boolean;
  source: GroupSource;
  memberCount: number;
  /** The organization that owns the group; null for an instance-level one. */
  organization: OrganizationRef | null;
  createdAt: string;
  updatedAt: string;
}

/**
 * One project a group reaches: through its own membership of the project, or
 * (`inherited`) through its membership of the organization that owns the
 * project, whose project roles apply there. A project reached both ways is
 * two rows, the direct one first.
 */
export interface GroupReach {
  id: string;
  slug: string;
  name: string;
  /** The full role-assignment shape the access page reads, so its own RoleChips can draw these too. */
  roles: RoleAssignment[];
  inherited: boolean;
  /** The organization an inherited row comes through; null on a direct one. */
  organization: OrganizationRef | null;
}

/** `GET /groups/{id}`: the group, and every project it reaches. */
export interface GroupDetail extends Group {
  projects: GroupReach[];
}

export interface GroupMember {
  id: string;
  user: UserRef | null;
  identity: IdentityRef | null;
  createdAt: string;
}

/** What a group's members table narrows by: a piece of a member's name. */
export interface GroupMemberFilters {
  search: string;
}

export interface CreateGroupRequest {
  name: string;
  slug: string;
  description: string;
}

export type UpdateGroupRequest = Partial<CreateGroupRequest>;

export interface AddGroupMemberRequest {
  subject: Principal;
}
