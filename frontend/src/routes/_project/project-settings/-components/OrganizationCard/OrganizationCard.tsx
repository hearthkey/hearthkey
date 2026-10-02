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
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import { PrincipalLabel } from '@/components/platform';
import {
  deleteMembership,
  describeError,
  meQueryOptions,
  membershipsKey,
  membershipsQueryOptions,
  projectKey,
  updateProject,
} from '@/lib/api';
import type { Membership, OrganizationRef, OrganizationStanding, Project } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';

/** The select's value for "no organization": an id is never empty. */
const none = '';

/**
 * Where the caller may move this project. Out of its organization needs that
 * organization's `organization: edit`, which only its admin role carries;
 * into one needs that organization's `project: create`, which the standing
 * resolves. The page's own guard already needs `project: edit` here. A
 * project goes from one organization to another by way of none, so both
 * halves must be allowed for that.
 */
function destinations(project: Project, standings: OrganizationStanding[]) {
  const current = project.organization;
  const mayLeave =
    current === null || standings.some((o) => o.id === current.id && o.roles.includes('admin'));
  if (!mayLeave) return [];
  const into = standings.filter((o) => o.canCreateProjects && o.id !== current?.id);
  return current === null ? into : [null, ...into];
}

/**
 * The organization that owns the project, and for whoever may move it a
 * picker that does. A move acts at once, behind its own confirmation, rather
 * than with the page's Save: it changes who reaches the project and what
 * policy binds it, and moving out may first remove members.
 */
export function OrganizationCard({ project }: { project: Project }) {
  // Garnish: without the caller's standings the field only reads.
  const standings = useQuery(meQueryOptions).data?.organizations ?? [];
  const targets = destinations(project, standings);
  const [target, setTarget] = useState<OrganizationRef | null | undefined>(undefined);
  const current = project.organization;
  const label = (org: OrganizationRef | null) => org?.name ?? m.project_settings_org_none();

  const options = [current, ...targets];
  return (
    <div className="space-y-4 rounded-lg border border-border bg-container p-4">
      <h2 className="text-[15px] font-semibold">{m.project_settings_org_title()}</h2>
      <Field>
        <FieldLabel htmlFor="settings-organization">{m.project_settings_org_label()}</FieldLabel>
        {targets.length > 0 ? (
          <Select
            items={options.map((org) => ({ value: org?.id ?? none, label: label(org) }))}
            value={current?.id ?? none}
            onValueChange={(value) => {
              const chosen = options.find((org) => (org?.id ?? none) === value);
              if (chosen !== undefined && (chosen?.id ?? none) !== (current?.id ?? none)) {
                setTarget(chosen);
              }
            }}
          >
            <SelectTrigger id="settings-organization" className="max-w-sm">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {options.map((org) => (
                <SelectItem key={org?.id ?? none} value={org?.id ?? none}>
                  <bdi>{label(org)}</bdi>
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : (
          <p id="settings-organization" className="text-sm">
            <bdi>{label(current)}</bdi>
          </p>
        )}
        <FieldDescription>{m.project_settings_org_description()}</FieldDescription>
      </Field>
      {target !== undefined ? (
        <MoveDialog project={project} to={target} onClose={() => setTarget(undefined)} />
      ) : null}
    </div>
  );
}

const memberName = (row: Membership) =>
  row.user?.name ?? row.identity?.name ?? row.group?.name ?? '';

/**
 * The confirmation for one move. Moving out (or across, whose first half is
 * out) is refused while principals the organization owns are direct
 * members, so their memberships are listed here and removed first, in the
 * same step, before the project is moved. Rows the organization grants
 * (`inherited`) simply end with the move, and members from outside it
 * (`external`) stay. When the member lists cannot be read the move is
 * attempted anyway and the server's refusal, with its counts, is shown.
 */
function MoveDialog({
  project,
  to,
  onClose,
}: {
  project: Project;
  to: OrganizationRef | null;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const from = project.organization;
  const leaving = from !== null;
  const lists = useQueries({
    queries: (['user', 'identity', 'group'] as const).map((kind) => ({
      ...membershipsQueryOptions(project.slug, kind),
      enabled: leaving,
    })),
  });
  const checking = leaving && lists.some((q) => q.isPending && !q.isError);
  const owned = lists.flatMap((q) => q.data ?? []).filter((r) => !r.inherited && !r.external);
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
    onSuccess: onClose,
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
        <FieldError>
          {move.isError ? (
            <>
              {halfway ? <Rich text={m.project_settings_move_halfway(names)} tags={tags} /> : null}{' '}
              {describeError(move.error)}
            </>
          ) : null}
        </FieldError>
        <AlertDialogFooter>
          <AlertDialogCancel isDisabled={move.isPending}>{m.common_cancel()}</AlertDialogCancel>
          <AlertDialogAction
            variant="primary"
            isDisabled={checking}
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
