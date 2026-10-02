import type { OrganizationStanding, Rule } from '@/lib/api';
import { organizationAbility } from '@/ee/lib/organization';
import { orgTabs } from './address';
import type { OrgTab } from './address';

/** A tab the caller sees, and whether its contents need a membership they do not hold. */
export interface ShownTab {
  tab: OrgTab;
  needsJoin: boolean;
}

/**
 * The tabs the caller sees, in order, each to whoever may read it. An
 * instance admin who has not joined sees the projects, people, identities and
 * groups, which they manage without a membership, and the access, roles and
 * policy tabs with a way to join, since those need one. The audit tab stays
 * hidden until the audit log exists and someone holds `audit-logs: read`.
 */
export function shownTabs(
  permissions: Rule[],
  isInstanceAdmin: boolean,
  isMember: boolean,
  standing: OrganizationStanding | undefined,
): ShownTab[] {
  const { may, holds } = organizationAbility(permissions, isInstanceAdmin);
  const joinable = isInstanceAdmin && !isMember;
  const grants = ['member', 'identity', 'groups'].some((s) => holds(s, 'grant-privileges'));
  const reads: Record<OrgTab, boolean | 'join'> = {
    projects: may('organization', 'read'),
    people: may('member', 'read'),
    identities: may('identity', 'read') || !!standing?.canCreateIdentities,
    groups: may('groups', 'read'),
    access: grants || (joinable && 'join'),
    roles: holds('role', 'read') || (joinable && 'join'),
    policy: holds('policy', 'read') || (joinable && 'join'),
    audit: holds('audit-logs', 'read'),
    settings: may('organization', 'edit'),
  };
  return orgTabs
    .filter((tab) => reads[tab] !== false)
    .map((tab) => ({ tab, needsJoin: reads[tab] === 'join' }));
}

/** The tab the address names when the caller sees it, else the first one shown. */
export const openTabOf = (shown: ShownTab[], tab: OrgTab | undefined): OrgTab | undefined =>
  tab && shown.some((t) => t.tab === tab) ? tab : shown[0]?.tab;
