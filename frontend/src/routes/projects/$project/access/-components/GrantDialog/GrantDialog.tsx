import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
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
  FieldError,
  FieldGroup,
  FieldLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import {
  describeError,
  membershipsQueryOptions,
  sameAssignment,
  updateMembershipRoles,
} from '@/lib/api';
import type { Membership, ProjectRole } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { DurationField } from '../DurationField';
import { roleInput } from '../members';

export function GrantDialog({
  project,
  membership,
  roles,
  onClose,
}: {
  project: string;
  membership: Membership;
  roles: ProjectRole[];
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const offered = roles.filter((role) => !role.hidden);
  const [slug, setSlug] = useState(offered[0]?.slug ?? '');
  const [range, setRange] = useState('4h');

  const grant = useMutation({
    mutationFn: () =>
      updateMembershipRoles(project, membership.id, [
        ...membership.roles.map((role) => sameAssignment(role)),
        roleInput(slug, roles, range),
      ]),
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: membershipsQueryOptions(project, membership.subject.type).queryKey,
      });
      onClose();
    },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{m.access_grant_title()}</DialogTitle>
          <DialogDescription>{m.access_grant_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="grant-role">{m.access_grant_role_label()}</FieldLabel>
              <Select
                items={offered.map((role) => ({ value: role.slug, label: role.name }))}
                value={slug}
                onValueChange={(value) => setSlug(value as string)}
              >
                <SelectTrigger id="grant-role">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {offered.map((role) => (
                    <SelectItem key={role.slug} value={role.slug}>
                      <bdi>{role.name}</bdi>
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <DurationField
              id="grant-duration"
              value={range}
              onChange={setRange}
              withoutEnd={false}
            />
            <FieldError>{grant.isError ? describeError(grant.error) : null}</FieldError>
          </FieldGroup>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={grant.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            variant="primary"
            isPending={grant.isPending}
            isDisabled={!slug || !range}
            onClick={() => grant.mutate()}
          >
            {m.access_grant_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
