import { createContext, useContext } from 'react';
import type { ReactNode } from 'react';
import { isOrganizationScope } from '@/lib/api';
import type { AccessScope, Membership, OrganizationRef, Role } from '@/lib/api';

/** A column a scope adds to every tab's table, after Roles. */
export interface AccessColumn {
  key: string;
  header: ReactNode;
  cell: (membership: Membership) => ReactNode;
}

/** An entry a scope adds to a row's menu, and the panel it opens. */
export interface AccessMenuItem {
  key: string;
  label: string;
  render: (membership: Membership, onClose: () => void) => ReactNode;
}

/**
 * What an organization adds to the access tabs when they list its own
 * memberships rather than a project's: the organization in place of the
 * project, the project roles column and its editor, the privileges and the
 * explainer it answers differently, and the reason adding is off while
 * organizations are turned off. The tabs read it from context, so a project's
 * access page, which provides none, is unchanged.
 */
export interface AccessExtension {
  organization: OrganizationRef;
  columns: AccessColumn[];
  menu: AccessMenuItem[];
  panels: Partial<
    Record<'privileges' | 'effective', (membership: Membership, onClose: () => void) => ReactNode>
  >;
  /** Beside Add when adding is off (organizations turned off): why. Grant temporarily goes too. */
  growthRefusal?: ReactNode;
}

export const AccessExtensionContext = createContext<AccessExtension | null>(null);

export const useAccessExtension = () => useContext(AccessExtensionContext);

/**
 * The roles a membership in this scope holds directly: a project's every
 * role; an organization's own three, since the custom roles it lists are for
 * its projects (a membership's project roles).
 */
export const membershipRoles = (scope: AccessScope, roles: Role[]): Role[] =>
  isOrganizationScope(scope) ? roles.filter((r) => r.builtIn && r.scope === 'organization') : roles;
