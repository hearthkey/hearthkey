import { useState } from 'react';
import { useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  FieldError,
} from '@/components/primitive';
import { PrincipalLabel } from '../PrincipalLabel';
import {
  ApiError,
  deleteMembership,
  describeError,
  membershipsKey,
  membershipsQueryOptions,
  projectKey,
  rolesQueryOptions,
  updateProject,
} from '@/lib/api';
import type { Membership, OrganizationRef } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { isOrganizationCustomRole } from '@/lib/roles';
import { m } from '@/paraglide/messages';

export interface ProjectMoveDialogProps {
  /** The project, as far as a move needs it: its slug, its name and where it is now. */
  project: { slug: string; name: string; organization: OrganizationRef | null };
  /** Where it goes: an organization, or null for the instance. */
  to: OrganizationRef | null;
  onClose: () => void;
  /** After a move, besides the project's own keys, which are refreshed here. */
  onMoved?: () => Promise<unknown>;
}

const memberName = (row: Membership) =>
  row.user?.name ?? row.identity?.name ?? row.group?.name ?? '';

/**
 * The confirmation for one move of a project, in, out or across, shared by a
 * project's settings and an organization's Projects tab. Moving out (or
 * across, whose first half is out) is refused while principals the
 * organization owns are direct members, so their memberships are listed here
 * and removed first, in the same step, before the project is moved. Rows the
 * organization grants (`inherited`) simply end with the move, and members
 * from outside it (`external`) stay — unless one holds a role the
 * organization defines, which cannot outlive the move: those are named and
 * the move waits until their roles change. When the member lists cannot be
 * read (a caller who is no member of the project) the move is attempted
 * anyway and the server's refusal, with its counts, is shown.
 */
export function ProjectMoveDialog({ project, to, onClose, onMoved }: ProjectMoveDialogProps) {
  const queryClient = useQueryClient();
  const from = project.organization;
  const leaving = from !== null;
  const lists = useQueries({
    queries: (['user', 'identity', 'group'] as const).map((kind) => ({
      ...membershipsQueryOptions(project.slug, kind),
      enabled: leaving,
      retry: false,
    })),
  });
  const roles = useQuery({ ...rolesQueryOptions(project.slug), enabled: leaving, retry: false });
  const checking =
    leaving &&
    (lists.some((q) => q.isPending && !q.isError) || (roles.isPending && !roles.isError));
  const direct = lists.flatMap((q) => q.data ?? []).filter((r) => !r.inherited);
  const owned = direct.filter((r) => !r.external);
  const organizationRoleIds = new Set(
    (roles.data ?? []).filter(isOrganizationCustomRole).map((r) => r.id),
  );
  // Members who stay but hold the organization's own roles: the server
  // refuses the move (`role_in_use`) while any do.
  const holders = direct.filter(
    (r) =>
      r.external && r.roles.some((a) => a.customRoleId && organizationRoleIds.has(a.customRoleId)),
  );
  const [halfway, setHalfway] = useState(false);

  const move = useMutation({
    mutationFn: async () => {
      for (const row of owned) await deleteMembership(project.slug, row.id);
      if (from !== null) {
        await updateProject(project.slug, { organizationId: null });
        if (to !== null) setHalfway(true);
      }
      if (to !== null) await updateProject(project.slug, { organizationId: to.id });
    },
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({ queryKey: projectKey(project.slug) }),
        queryClient.invalidateQueries({ queryKey: membershipsKey(project.slug) }),
        queryClient.invalidateQueries({ queryKey: ['projects'] }),
      ]),
    onSuccess: async () => {
      await onMoved?.();
      onClose();
    },
  });

  const names = { name: project.name, from: from?.name ?? '', to: to?.name ?? '' };
  const tags = { name: (s: string) => s, from: (s: string) => s, to: (s: string) => s };
  const title =
    from === null
      ? m.project_settings_move_in_title(names)
      : to === null
        ? m.project_settings_move_out_title(names)
        : m.project_settings_move_across_title(names);
  const body =
    from === null
      ? m.project_settings_move_in_body()
      : to === null
        ? m.project_settings_move_out_body()
        : m.project_settings_move_across_body();
  const failure = move.error;

  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open && !move.isPending) onClose();
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            <Rich text={title} tags={tags} />
          </AlertDialogTitle>
          <AlertDialogDescription>{body}</AlertDialogDescription>
        </AlertDialogHeader>
        {owned.length > 0 ? (
          <div className="space-y-2 text-sm">
            <p>
              <Rich
                text={m.project_settings_move_owned({ count: owned.length, from: names.from })}
                tags={tags}
              />
            </p>
            <ul aria-label={m.project_settings_move_owned_list()} className="space-y-1.5">
              {owned.map((row) => (
                <li key={row.id}>
                  <PrincipalLabel
                    kind={row.subject.type}
                    name={memberName(row)}
                    photoUrl={row.user?.photoUrl}
                  />
                </li>
              ))}
            </ul>
          </div>
        ) : null}
        {holders.length > 0 ? (
          <div className="space-y-2 text-sm">
            <p>
              <Rich
                text={m.project_settings_move_role_holders({
                  count: holders.length,
                  from: names.from,
                })}
                tags={tags}
              />
            </p>
            <ul aria-label={m.project_settings_move_role_holders_list()} className="space-y-1.5">
              {holders.map((row) => (
                <li key={row.id}>
                  <PrincipalLabel
                    kind={row.subject.type}
                    name={memberName(row)}
                    photoUrl={row.user?.photoUrl}
                  />
                </li>
              ))}
            </ul>
          </div>
        ) : null}
        <FieldError>
          {move.isError ? (
            <>
              {halfway ? <Rich text={m.project_settings_move_halfway(names)} tags={tags} /> : null}{' '}
              {failure instanceof ApiError && failure.code === 'role_in_use'
                ? m.project_settings_move_role_in_use({
                    count: Number(failure.params.count ?? 0),
                    from: names.from,
                  })
                : describeError(failure)}
            </>
          ) : null}
        </FieldError>
        <AlertDialogFooter>
          <AlertDialogCancel isDisabled={move.isPending}>{m.common_cancel()}</AlertDialogCancel>
          <AlertDialogAction
            variant="primary"
            isDisabled={checking || holders.length > 0}
            isPending={move.isPending}
            onClick={(e) => {
              e.preventDefault(); // closed once the move is done
              setHalfway(false);
              move.mutate();
            }}
          >
            {owned.length > 0
              ? m.project_settings_move_remove_confirm({ count: owned.length })
              : m.project_settings_move_confirm()}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
