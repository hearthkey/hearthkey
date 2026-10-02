import { useMemo } from 'react';
import { Link } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { GroupDetail, GroupList } from '@/components/platform';
import { groupBySlug, groupListQueryOptions } from '@/lib/api';
import { m } from '@/paraglide/messages';
import type { Organization } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import type { OrgTabAddress } from './address';

/** The Groups tab's address: the open group, beside its members table's own. */
export interface GroupsAddress extends OrgTabAddress {
  /** The open group's slug; absent for none. */
  group?: string;
  onGroup: (slug: string | undefined, replace?: boolean) => void;
}

/**
 * The groups one organization owns: the instance's two panes, at its scope.
 * Its groups hold its own people and identities, and members from outside it
 * while it allows them. Making a group is growth, which a lapsed licence
 * turns off; changing and deleting one are not.
 */
export function GroupsTab({
  organization,
  may,
  address,
}: {
  organization: Organization;
  may: (subject: string, action: string) => boolean;
  address: GroupsAddress;
}) {
  const growth = useLicensedGrowth();
  const scope = useMemo(() => ({ organization: organization.slug }), [organization.slug]);
  const { data: groups } = useSuspenseQuery(groupListQueryOptions(scope));
  const open = address.group ? groupBySlug(groups, address.group) : undefined;

  return (
    <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
      <GroupList
        scope={scope}
        heading="h2"
        link={(group, className, children) => (
          <Link
            to="/admin/organizations/$org"
            params={{ org: organization.slug }}
            search={{ tab: 'groups', group: group.slug }}
            className={className}
          >
            {children}
          </Link>
        )}
        onCreated={(group) => address.onGroup(group.slug)}
        mayCreate={may('groups', 'create')}
        createRefusal={growth ? undefined : <NeedsLicense />}
      />
      <div className="min-w-0 flex-1">
        {open ? (
          <GroupDetail
            key={open.id}
            scope={scope}
            id={open.id}
            address={address}
            ownsHeader={false}
            may={{ edit: may('groups', 'edit'), delete: may('groups', 'delete') }}
            onRenamed={(slug) => address.onGroup(slug, true)}
            onDeleted={() => address.onGroup(undefined, true)}
          />
        ) : (
          <div className="flex min-h-60 items-center justify-center rounded-lg border border-dashed border-border p-8 text-center text-sm text-accent">
            {groups.length === 0 ? m.groups_empty() : m.groups_no_selection()}
          </div>
        )}
      </div>
    </div>
  );
}
