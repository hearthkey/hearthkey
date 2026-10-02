import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { XIcon } from 'lucide-react';
import {
  Button,
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  Field,
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/primitive';
import { RoleChips } from '../../RoleChips';
import { RolePicker } from '../../RolePicker';
import {
  assignmentSlug,
  describeError,
  membershipsKey,
  sameAssignment,
  updateMembershipRoles,
} from '@/lib/api';
import type { AccessScope, Membership, Role } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { useAccessExtension } from '../extension';
import { memberName, roleInput } from '../members';

export function ChangeRolesDialog({
  project,
  membership,
  roles,
  isLastAdmin,
  onClose,
}: {
  project: AccessScope;
  membership: Membership;
  roles: Role[];
  isLastAdmin: boolean;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const inOrganization = !!useAccessExtension();
  const permanent = membership.roles.filter((role) => !role.isTemporary);
  const temporary = membership.roles.filter((role) => role.isTemporary);
  const [chosen, setChosen] = useState(permanent.map(assignmentSlug));
  const [dropped, setDropped] = useState<string[]>([]);

  const save = useMutation({
    mutationFn: () =>
      updateMembershipRoles(project, membership.id, [
        ...chosen.map((slug) => roleInput(slug, roles, '')),
        // A temporary grant is left exactly as it was granted unless it is
        // taken away here; the set is replaced whole, so it has to be resent.
        ...temporary
          .filter((role) => !dropped.includes(role.id))
          .map((role) => sameAssignment(role)),
      ]),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: membershipsKey(project),
      });
      onClose();
    },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.access_change_roles_title({ name: memberName(membership) })}
              tags={{ name: (inner) => inner }}
            />
          </DialogTitle>
          <DialogDescription>{m.access_change_roles_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="change-roles">{m.access_add_roles_label()}</FieldLabel>
              <RolePicker
                id="change-roles"
                roles={roles}
                value={chosen}
                onChange={setChosen}
                held={permanent.map(assignmentSlug)}
                locked={isLastAdmin ? ['admin'] : []}
              />
              {isLastAdmin ? (
                <FieldDescription>
                  {inOrganization ? m.org_access_last_admin_note() : m.access_last_admin_note()}
                </FieldDescription>
              ) : null}
            </Field>
            {temporary.length > 0 ? (
              <Field>
                <FieldLabel>{m.access_change_roles_temporary()}</FieldLabel>
                <div className="flex flex-wrap gap-2">
                  {temporary
                    .filter((role) => !dropped.includes(role.id))
                    .map((role) => (
                      <Button
                        key={role.id}
                        size="sm"
                        aria-label={m.access_change_roles_drop({
                          role: assignmentSlug(role),
                        })}
                        onClick={() => setDropped([...dropped, role.id])}
                      >
                        <RoleChips assignments={[role]} roles={roles} />
                        <XIcon />
                      </Button>
                    ))}
                </div>
                <FieldDescription>{m.access_change_roles_temporary_note()}</FieldDescription>
              </Field>
            ) : null}
            <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
          </FieldGroup>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={save.isPending}>
            {m.common_cancel()}
          </Button>
          <Button variant="primary" isPending={save.isPending} onClick={() => save.mutate()}>
            {m.common_save()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
