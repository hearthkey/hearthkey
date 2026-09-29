import type { GroupSource, InstanceRole } from './enums';
import type { RoleAssignment } from './access';
import type { IdentityRef, PersonRef, Principal } from './refs';

// Groups: instance-level sets of users and identities that join projects as
// one (D10).

export interface Group {
  id: string;
  name: string;
  slug: string;
  description: string;
  instanceRole: InstanceRole | null;
  canCreateProjects: boolean;
  source: GroupSource;
  memberCount: number;
  createdAt: string;
  updatedAt: string;
}

/** One project a group reaches. */
export interface GroupReach {
  id: string;
  slug: string;
  name: string;
  /** The full role-assignment shape the access page reads, so its own RoleChips can draw these too. */
  roles: RoleAssignment[];
}

/** `GET /groups/{id}`: the group, and every project it reaches. */
export interface GroupDetail extends Group {
  projects: GroupReach[];
}

export interface GroupMember {
  id: string;
  user: PersonRef | null;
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
