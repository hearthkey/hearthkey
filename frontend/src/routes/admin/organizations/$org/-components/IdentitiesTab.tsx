import { useMemo } from 'react';
import { IdentityAdmin, OrganizationsOffReason } from '@/components/platform';
import type { OrganizationStanding, Organization } from '@/lib/api';
import { useOrganizationsEnabled } from '@/lib/organization';
import type { OrgTabAddress } from './address';

/**
 * The machine identities one organization owns: the shared identities table
 * at its scope. Its admins see and manage every one; someone who holds its
 * `identity: create` sees and manages the ones they made, which is all the
 * server lists for them. Making one is growth, which is off while
 * organizations are turned off; renaming, rotating and deleting are not.
 */
export function IdentitiesTab({
  organization,
  standing,
  may,
  address,
}: {
  organization: Organization;
  standing: OrganizationStanding | undefined;
  may: (subject: string, action: string) => boolean;
  address: OrgTabAddress;
}) {
  const growth = useOrganizationsEnabled();
  const scope = useMemo(() => ({ organization: organization.slug }), [organization.slug]);
  const creator = !!standing?.canCreateIdentities;
  return (
    <div className="space-y-4">
      <IdentityAdmin
        scope={scope}
        address={address}
        mayCreate={may('identity', 'create') || creator}
        createRefusal={growth ? undefined : <OrganizationsOffReason />}
        may={{
          edit: may('identity', 'edit') || creator,
          delete: may('identity', 'delete') || creator,
        }}
      />
    </div>
  );
}
