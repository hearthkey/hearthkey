import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  Field,
  FieldDescription,
  FieldLabel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/primitive';
import { ProjectMoveDialog } from '@/components/platform';
import { meQueryOptions } from '@/lib/api';
import type { Me, OrganizationRef, Project } from '@/lib/api';
import { m } from '@/paraglide/messages';

/** The select's value for "no organization": an id is never empty. */
const none = '';

/**
 * Where the caller may move this project. Out of its organization needs that
 * organization's `organization: edit`, which only its admin role carries;
 * into one needs that organization's `project: create`, which the standing
 * resolves. The page's own guard already needs `project: edit` here. A
 * project goes from one organization to another by way of none, so both
 * halves must be allowed for that. Someone the organization owns never moves
 * a project out of it: they could not follow it, and the move would begin
 * by removing their own membership.
 */
function destinations(project: Project, me: Me | undefined) {
  const current = project.organization;
  const standings = me?.organizations ?? [];
  if (current !== null && me?.organization?.id === current.id) return [];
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
  const targets = destinations(project, useQuery(meQueryOptions).data);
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
        <ProjectMoveDialog project={project} to={target} onClose={() => setTarget(undefined)} />
      ) : null}
    </div>
  );
}
