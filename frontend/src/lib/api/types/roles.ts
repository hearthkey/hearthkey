import type { HiddenBy, MemberKind, MembershipScope } from './enums';
import type { OrganizationRef } from './organizations';
import type { Rule } from './rules';

// Roles in one project: the four built-ins the server ships as Go values and
// the custom roles that are rows. A role is a name and a permission document;
// the document is always read and written whole.

export interface Role {
  /** Null on a built-in role: it is not a row. */
  id: string | null;
  slug: string;
  name: string;
  description: string;
  builtIn: boolean;
  permissions: Rule[];
  /** How many memberships hold it. */
  assignedCount: number;
  /** Built-ins only, and never `admin`: a hidden role is offered in no picker. */
  hidden: boolean;
  /** Which level hid it. `instance` and `organization` are ceilings a project cannot lift. */
  hiddenBy: HiddenBy | null;
  /**
   * `organization` only for an organization's own built-in roles (`admin`,
   * `member`, `no-access`); every project role, an organization's custom ones
   * included, is `project`. `organization` tells those apart.
   */
  scope: MembershipScope;
  /** The organization that defines a custom role; null for the project's own and the built-ins. */
  organization: OrganizationRef | null;
  createdAt: string;
  updatedAt: string;
}

/** What the roles table narrows by: a piece of the name or slug. */
export interface RoleFilters {
  search: string;
}

/** What a custom role is created and updated with. A built-in accepts none of it. */
export interface RoleRequest {
  slug: string;
  name: string;
  description: string;
  permissions: Rule[];
}

/**
 * Who holds one role, for the editor's "Assigned to" tab. Not an answer of
 * its own: the roles area derives it from the project's memberships.
 */
export interface RoleAssignee {
  /** The membership the assignment sits on. */
  id: string;
  kind: MemberKind;
  name: string;
  /** Set only while the assignment is temporary. */
  endsAt: string | null;
  expired: boolean;
}
