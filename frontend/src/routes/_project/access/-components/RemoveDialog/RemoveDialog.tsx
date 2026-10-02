import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ConfirmDialog } from '@/components/platform';
import { deleteMembership, membershipsKey } from '@/lib/api';
import type { AccessScope, Membership } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { useAccessExtension } from '../extension';
import { memberName } from '../members';

export function RemoveDialog({
  project,
  membership,
  onClose,
}: {
  project: AccessScope;
  membership: Membership;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const inOrganization = !!useAccessExtension();
  const remove = useMutation({
    mutationFn: () => deleteMembership(project, membership.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: membershipsKey(project),
      });
      onClose();
    },
  });
  return (
    <ConfirmDialog
      isOpen
      onOpenChange={(open) => !open && onClose()}
      onConfirm={() => remove.mutate()}
      title={
        <Rich
          text={(inOrganization ? m.org_access_remove_title : m.access_remove_title)({
            name: memberName(membership),
          })}
          tags={{ name: (inner) => inner }}
        />
      }
      description={m.access_remove_description()}
      confirmLabel={m.access_menu_remove()}
      isPending={remove.isPending}
      error={remove.error}
    />
  );
}
