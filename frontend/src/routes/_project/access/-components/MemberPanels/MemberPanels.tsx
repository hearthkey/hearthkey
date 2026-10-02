import { useQuery, useSuspenseQuery } from '@tanstack/react-query';
import { isOrganizationScope, projectQueryOptions, rolesQueryOptions } from '@/lib/api';
import type { AccessScope, Membership } from '@/lib/api';
import { ChangeRolesDialog } from '../ChangeRolesDialog';
import { EffectiveAccessSheet } from '../EffectiveAccessSheet';
import { GrantDialog } from '../GrantDialog';
import { PrivilegesSheet } from '../PrivilegesSheet';
import { RemoveDialog } from '../RemoveDialog';
import { membershipRoles, useAccessExtension } from '../extension';

/** What a row's menu has open beside the table. */
export type MemberPanel =
  | null
  | {
      mode: 'roles' | 'grant' | 'privileges' | 'effective' | 'remove';
      membership: Membership;
    }
  | {
      /** One the scope adds to the menu (`AccessExtension.menu`), by its key. */
      mode: 'extension';
      key: string;
      membership: Membership;
    };

/** The dialog or sheet a row's menu opened, whichever kind of member the row is. */
export function MemberPanels({
  project: ref,
  panel,
  lastAdmin,
  onClose,
}: {
  project: AccessScope;
  panel: MemberPanel;
  lastAdmin: string | null;
  onClose: () => void;
}) {
  const extension = useAccessExtension();
  // A project's environments and name, which its layout has already read; an
  // organization has neither of its own.
  const project = useQuery({
    ...projectQueryOptions(isOrganizationScope(ref) ? '' : ref),
    enabled: !isOrganizationScope(ref),
  }).data;
  const environments = project?.environments ?? [];
  const { data: all } = useSuspenseQuery(rolesQueryOptions(ref));
  const roles = membershipRoles(ref, all);
  if (!panel) return null;
  const { membership } = panel;
  const own =
    panel.mode === 'privileges' || panel.mode === 'effective'
      ? extension?.panels[panel.mode]
      : undefined;
  if (own) return own(membership, onClose);

  switch (panel.mode) {
    case 'roles':
      return (
        <ChangeRolesDialog
          project={ref}
          membership={membership}
          roles={roles}
          isLastAdmin={membership.id === lastAdmin}
          onClose={onClose}
        />
      );
    case 'grant':
      return <GrantDialog project={ref} membership={membership} roles={roles} onClose={onClose} />;
    case 'privileges':
      return (
        <PrivilegesSheet
          project={ref}
          membership={membership}
          environments={environments}
          onClose={onClose}
        />
      );
    case 'effective':
      return (
        <EffectiveAccessSheet
          project={ref}
          projectName={project?.name ?? extension?.organization.name ?? ''}
          membership={membership}
          roles={roles}
          environments={environments}
          onClose={onClose}
        />
      );
    case 'remove':
      return <RemoveDialog project={ref} membership={membership} onClose={onClose} />;
    case 'extension':
      return (
        extension?.menu.find((item) => item.key === panel.key)?.render(membership, onClose) ?? null
      );
  }
}
