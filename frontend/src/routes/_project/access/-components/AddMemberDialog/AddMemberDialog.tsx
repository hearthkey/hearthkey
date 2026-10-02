import { useState } from 'react';
import type { FormEvent, ReactNode } from 'react';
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
  FieldDescription,
  FieldError,
  FieldGroup,
  FieldLabel,
} from '@/components/primitive';
import { RolePicker } from '@/components/platform';
import { createMembership, describeError, membershipsKey } from '@/lib/api';
import type { AccessScope, MemberKind, Role } from '@/lib/api';
import { m } from '@/paraglide/messages';
import { DurationField } from '../DurationField';
import { useAccessExtension } from '../extension';
import { roleInput } from '../members';

/** Who is about to be added, as the picker chose them. */
export interface Candidate {
  id: string;
  name: string;
  /** Not made yet: `create` makes it, by this name, before it is added. */
  isNew?: boolean;
}

/**
 * The part of adding a member every kind shares: roles, how long for, and the
 * write. Each tab brings its own `picker` for choosing who, and `create` when
 * that picker can offer someone not made yet.
 */
export function AddMemberDialog({
  project,
  kind,
  title,
  roles,
  picker,
  create,
  onClose,
}: {
  project: AccessScope;
  kind: MemberKind;
  title: string;
  roles: Role[];
  picker: (chosen: Candidate | null, onChoose: (candidate: Candidate | null) => void) => ReactNode;
  /** Makes a new candidate and answers its id. */
  create?: (name: string) => Promise<string>;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const inOrganization = !!useAccessExtension();
  const [subject, setSubject] = useState<Candidate | null>(null);
  const [chosen, setChosen] = useState<string[]>([]);
  const [range, setRange] = useState('');

  const add = useMutation({
    mutationFn: async () => {
      let target = subject;
      if (target?.isNew && create) {
        target = { id: await create(target.name), name: target.name };
        // Made now, so a retry after the membership fails adds this one
        // rather than making another.
        setSubject(target);
      }
      return createMembership(project, {
        subject: { type: kind, id: target?.id ?? '' },
        roles: chosen.map((slug) => roleInput(slug, roles, range)),
      });
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({
        queryKey: membershipsKey(project),
      });
      onClose();
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    if (subject && chosen.length > 0) add.mutate();
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>
            {inOrganization ? m.org_access_intro() : m.access_intro()}
          </DialogDescription>
        </DialogHeader>
        <DialogBody>
          <form id="add-member" onSubmit={submit}>
            <FieldGroup>
              {picker(subject, setSubject)}

              <Field>
                <FieldLabel htmlFor="add-roles">{m.access_add_roles_label()}</FieldLabel>
                <RolePicker id="add-roles" roles={roles} value={chosen} onChange={setChosen} />
              </Field>

              <DurationField id="add-duration" value={range} onChange={setRange} />
              {!subject ? (
                <FieldDescription>{m.access_add_pick_subject()}</FieldDescription>
              ) : chosen.length === 0 ? (
                <FieldDescription>{m.access_add_pick_role()}</FieldDescription>
              ) : null}
              <FieldError>{add.isError ? describeError(add.error) : null}</FieldError>
            </FieldGroup>
          </form>
        </DialogBody>
        <DialogFooter>
          <Button onClick={onClose} isDisabled={add.isPending}>
            {m.common_cancel()}
          </Button>
          <Button
            type="submit"
            form="add-member"
            variant="primary"
            isPending={add.isPending}
            isDisabled={!subject || chosen.length === 0}
          >
            {inOrganization ? m.org_access_add_submit() : m.access_add_submit()}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
