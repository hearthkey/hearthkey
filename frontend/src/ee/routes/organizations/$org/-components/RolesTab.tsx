import { useMemo } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import type { Organization } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import { RolesTab as SharedRolesTab } from '@/routes/_project/access/-components/RolesTab';
import type { OrgTabAddress } from './address';

/**
 * An organization's roles: its three built-ins, which decide what its
 * members may do in the organization, then the custom roles it defines for
 * its projects, which its members' project roles name. The project's roles
 * tab at the organization's scope, each role opening in the role editor.
 */
export function RolesTab({
  organization,
  address,
}: {
  organization: Organization;
  address: OrgTabAddress;
}) {
  const navigate = useNavigate();
  const growth = useLicensedGrowth();
  const scope = useMemo(() => ({ organization: organization.slug }), [organization.slug]);
  return (
    <SharedRolesTab
      project={scope}
      address={{ ...address, onRole: () => {} }}
      renderLink={(role, className, children) => (
        <Link
          to="/admin/organizations/$org/roles/$slug"
          params={{ org: organization.slug, slug: role.slug }}
          className={className}
        >
          {children}
        </Link>
      )}
      onOpen={(role) =>
        void navigate({
          to: '/admin/organizations/$org/roles/$slug',
          params: { org: organization.slug, slug: role.slug },
        })
      }
      createRefusal={growth ? undefined : <NeedsLicense />}
    />
  );
}
