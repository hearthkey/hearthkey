import { useMemo } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  Sheet,
  SheetBody,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/primitive';
import { EffectiveAccess, heldRules } from '../../EffectiveAccess';
import { PrincipalLabel } from '../../PrincipalLabel';
import { checkPermission, privilegesQueryOptions } from '@/lib/api';
import type { AccessScope, Membership, PermissionCheckRequest, Role } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import { memberName } from '../members';

export function EffectiveAccessSheet({
  project,
  projectName,
  membership,
  roles,
  environments,
  onClose,
}: {
  project: AccessScope;
  projectName: string;
  membership: Membership;
  roles: Role[];
  environments: { slug: string; name: string }[];
  onClose: () => void;
}) {
  const privileges = useQuery(privilegesQueryOptions(project, membership.id));
  const check = useMutation({
    mutationFn: (query: Omit<PermissionCheckRequest, 'subject'>) =>
      checkPermission(project, { ...query, subject: membership.subject }),
  });
  const rules = useMemo(
    () => heldRules(membership, roles, privileges.data ?? []),
    [membership, roles, privileges.data],
  );

  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent initialFocus="panel">
        <SheetHeader>
          <SheetTitle>
            <PrincipalLabel
              kind={membership.subject.type}
              name={memberName(membership)}
              photoUrl={membership.user?.photoUrl}
              status={membership.user?.status}
            />
          </SheetTitle>
          <SheetDescription>
            <Rich
              text={m.access_effective_description({ project: projectName })}
              tags={{ name: (inner) => inner }}
            />
          </SheetDescription>
        </SheetHeader>
        <SheetBody>
          <EffectiveAccess
            environments={environments}
            roles={roles}
            rules={rules}
            counts={{
              roles:
                membership.roles.length +
                membership.viaGroups.reduce((total, group) => total + group.roles.length, 0),
              privileges: membership.privilegeCount,
            }}
            onCheck={(query) => check.mutate(query)}
            answer={check.data ?? null}
            isPending={check.isPending}
            error={check.error}
          />
        </SheetBody>
      </SheetContent>
    </Sheet>
  );
}
