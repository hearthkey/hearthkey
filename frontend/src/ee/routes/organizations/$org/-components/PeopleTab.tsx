import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { UserAdmin } from '@/components/platform';
import type { AdminUser, UserStatus } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { inviteOrganizationUser, organizationPolicyQueryOptions } from '@/ee/api';
import type { Organization, OrganizationUser, OrgRole } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { orgRoleName, orgRoles, useLicensedGrowth } from '@/ee/lib/organization';
import type { OrgTabAddress } from './address';

/** The People tab's table, with the status filter beside the search. */
export interface PeopleAddress extends OrgTabAddress {
  status?: UserStatus;
  onStatus: (status: UserStatus | undefined) => void;
}

/**
 * The people of one organization: the shared people table at the
 * organization's scope. Its own people first, with the account actions its
 * admins hold over them; then the members it has from outside, whose
 * accounts are not its own, with none. Inviting makes a person the
 * organization owns, with its role, which a lapsed licence turns off.
 */
export function PeopleTab({
  organization,
  may,
  address,
}: {
  organization: Organization;
  may: (subject: string, action: string) => boolean;
  address: PeopleAddress;
}) {
  const growth = useLicensedGrowth();
  const scope = useMemo(() => ({ organization: organization.slug }), [organization.slug]);
  // Garnish: whether the organization requires a second step of everyone,
  // which marks a missing one. Who its admins are is not on these rows, so a
  // requirement for admins alone marks nobody.
  const policy = useQuery({
    ...organizationPolicyQueryOptions(organization.slug),
    enabled: may('policy', 'read'),
  }).data;
  const roles = orgRoles.map((value) => ({ value, label: orgRoleName(value) }));
  // `member`, the default, first.
  roles.sort((a, b) => (a.value === 'member' ? -1 : b.value === 'member' ? 1 : 0));

  return (
    <div className="space-y-4">
      <UserAdmin
        scope={scope}
        address={address}
        inviteRoles={roles}
        inviteRoleLabel={m.org_people_role_label()}
        invite={(input) =>
          inviteOrganizationUser(organization.slug, {
            email: input.email,
            orgRole: input.role as OrgRole,
            groups: input.groups,
            projects: [],
            sendMail: input.sendMail,
          })
        }
        may={{
          invite: may('member', 'create'),
          edit: may('member', 'edit'),
          delete: may('member', 'delete'),
        }}
        inviteRefusal={growth ? undefined : <NeedsLicense />}
        requiresMfa={(user) => user.status === 'active' && policy?.requireMfa === 'everyone'}
        isExternal={(user: AdminUser) => (user as unknown as OrganizationUser).external}
      />
    </div>
  );
}
