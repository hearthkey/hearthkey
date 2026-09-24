import { useSuspenseQuery } from '@tanstack/react-query';
import { projectQueryOptions, projectRolesQueryOptions } from '@/lib/api';
import type { Membership } from '@/lib/api';
import { ChangeRolesDialog } from '../ChangeRolesDialog';
import { EffectiveAccessSheet } from '../EffectiveAccessSheet';
import { GrantDialog } from '../GrantDialog';
import { PrivilegesSheet } from '../PrivilegesSheet';
import { RemoveDialog } from '../RemoveDialog';

/** What a row's menu has open beside the table. */
export type MemberPanel = null | {
  mode: 'roles' | 'grant' | 'privileges' | 'effective' | 'remove';
  membership: Membership;
};

/** The dialog or sheet a row's menu opened, whichever kind of member the row is. */
export function MemberPanels({
  project: ref,
  panel,
  lastAdmin,
  onClose,
}: {
  project: string;
  panel: MemberPanel;
  lastAdmin: string | null;
  onClose: () => void;
}) {
  const { data: project } = useSuspenseQuery(projectQueryOptions(ref));
  const { data: roles } = useSuspenseQuery(projectRolesQueryOptions(ref));
  if (!panel) return null;
  const { membership } = panel;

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
          environments={project.environments}
          onClose={onClose}
        />
      );
    case 'effective':
      return (
        <EffectiveAccessSheet
          project={ref}
          projectName={project.name}
          membership={membership}
          roles={roles}
          environments={project.environments}
          onClose={onClose}
        />
      );
    case 'remove':
      return <RemoveDialog project={ref} membership={membership} onClose={onClose} />;
  }
}
