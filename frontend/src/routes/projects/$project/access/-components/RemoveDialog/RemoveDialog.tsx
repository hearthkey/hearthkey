import { useMutation, useQueryClient } from '@tanstack/react-query';
import { ConfirmDialog } from '@/components/platform';
import { deleteMembership, membershipsQueryOptions } from '@/lib/api';
import type { Membership } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { memberName } from '../members';

export function RemoveDialog({
  project,
  membership,
  onClose,
}: {
  project: string;
  membership: Membership;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const remove = useMutation({
    mutationFn: () => deleteMembership(project, membership.id),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: membershipsQueryOptions(project, membership.subject.type).queryKey,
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
          text={m.access_remove_title({ name: memberName(membership) })}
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
