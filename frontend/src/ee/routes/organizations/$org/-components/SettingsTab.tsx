import { useState } from 'react';
import type { FormEvent } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  Button,
  Field,
  FieldError,
  FieldGroup,
  FieldLabel,
  Input,
  TextArea,
} from '@/components/primitive';
import { ConfirmDialog } from '@/components/platform';
import { describeError, isSlugInvalid, meQueryOptions, organizationKey } from '@/lib/api';
import { Rich } from '@/lib/i18n';
import { m } from '@/paraglide/messages';
import {
  deleteOrganization,
  leaveOrganization,
  organizationsKey,
  updateOrganization,
} from '@/ee/api';
import type { Organization } from '@/ee/api';

/**
 * The organization's name, slug and description, saved together; leaving it;
 * and deleting it, which needs its slug typed and is refused while it still
 * owns anything. Deleting, like leaving, is a way out, so the licence never
 * turns either off.
 */
export function SettingsTab({
  organization,
  mayDelete,
  mayLeave,
}: {
  organization: Organization;
  mayDelete: boolean;
  /** Holds a membership it may give up: an owned person's home membership is not one. */
  mayLeave: boolean;
}) {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const [name, setName] = useState(organization.name);
  const [slug, setSlug] = useState(organization.slug);
  const [description, setDescription] = useState(organization.description);
  const [confirm, setConfirm] = useState<null | 'delete' | 'leave'>(null);
  const invalidSlug = isSlugInvalid(slug);
  const changed =
    name.trim() !== organization.name ||
    slug !== organization.slug ||
    description !== organization.description;

  const everywhere = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: organizationsKey }),
      queryClient.invalidateQueries({ queryKey: meQueryOptions.queryKey }),
    ]);

  const save = useMutation({
    mutationFn: () =>
      updateOrganization(organization.slug, {
        ...(name.trim() !== organization.name ? { name: name.trim() } : {}),
        ...(slug !== organization.slug ? { slug } : {}),
        ...(description !== organization.description ? { description } : {}),
      }),
    onSuccess: async (saved) => {
      queryClient.setQueryData(organizationKey(saved.slug), saved);
      await everywhere();
      if (saved.slug !== organization.slug) {
        // The slug is the address: move there before the old one refetches
        // into an organization that no longer answers by it.
        await navigate({
          to: '/admin/organizations/$org',
          params: { org: saved.slug },
          search: { tab: 'settings' },
          replace: true,
        });
        queryClient.removeQueries({ queryKey: organizationKey(organization.slug) });
      } else {
        await queryClient.invalidateQueries({ queryKey: organizationKey(organization.slug) });
      }
    },
  });
  const remove = useMutation({
    mutationFn: () => deleteOrganization(organization.slug, organization.slug),
    onSuccess: async () => {
      setConfirm(null);
      await everywhere();
      void navigate({ to: '/admin/organizations', replace: true });
    },
  });
  const leave = useMutation({
    mutationFn: () => leaveOrganization(organization.slug),
    onSuccess: async () => {
      setConfirm(null);
      await everywhere();
      void navigate({ to: '/admin/organizations', replace: true });
    },
  });

  function submit(event: FormEvent) {
    event.preventDefault();
    if (changed && name.trim() && !invalidSlug) save.mutate();
  }

  return (
    <div className="max-w-2xl space-y-6">
      <form onSubmit={submit} className="rounded-lg border border-border bg-container p-5">
        <h2 className="mb-3 text-sm font-semibold">{m.org_settings_general()}</h2>
        <FieldGroup>
          <Field>
            <FieldLabel htmlFor="org-settings-name">{m.orgs_field_name()}</FieldLabel>
            <Input
              id="org-settings-name"
              autoComplete="off"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="org-settings-slug" hint={m.org_settings_slug_hint()}>
              {m.orgs_field_slug()}
            </FieldLabel>
            <Input
              id="org-settings-slug"
              dir="ltr"
              isMono
              spellCheck={false}
              autoComplete="off"
              value={slug}
              isError={invalidSlug}
              onChange={(e) => setSlug(e.target.value)}
            />
            {invalidSlug ? <FieldError>{m.orgs_field_slug_invalid()}</FieldError> : null}
          </Field>
          <Field>
            <FieldLabel htmlFor="org-settings-description" hint={m.common_optional()}>
              {m.orgs_field_description()}
            </FieldLabel>
            <TextArea
              id="org-settings-description"
              rows={2}
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </Field>
          <FieldError>{save.isError ? describeError(save.error) : null}</FieldError>
          <div>
            <Button
              type="submit"
              variant="primary"
              isPending={save.isPending}
              isDisabled={!changed || !name.trim() || invalidSlug}
            >
              {m.common_save()}
            </Button>
          </div>
        </FieldGroup>
      </form>

      {mayLeave || mayDelete ? (
        <div className="space-y-4 rounded-lg border border-danger/30 bg-container p-5">
          <h2 className="text-sm font-semibold">{m.org_settings_danger()}</h2>
          {mayLeave ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="min-w-0 flex-1 text-sm text-accent">
                {m.org_settings_leave_description()}
              </p>
              <Button onClick={() => setConfirm('leave')}>{m.org_settings_leave()}</Button>
            </div>
          ) : null}
          {mayDelete ? (
            <div className="flex flex-wrap items-center gap-3">
              <p className="min-w-0 flex-1 text-sm text-accent">
                {m.org_settings_delete_description()}
              </p>
              <Button variant="danger" onClick={() => setConfirm('delete')}>
                {m.org_settings_delete()}
              </Button>
            </div>
          ) : null}
        </div>
      ) : null}

      <ConfirmDialog
        isOpen={confirm === 'leave'}
        onOpenChange={(open) => !open && setConfirm(null)}
        onConfirm={() => leave.mutate()}
        title={
          <Rich
            text={m.org_settings_leave_title({ name: organization.name })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.org_settings_leave_confirm()}
        confirmLabel={m.org_settings_leave()}
        isPending={leave.isPending}
        error={leave.error}
      />
      <ConfirmDialog
        isOpen={confirm === 'delete'}
        onOpenChange={(open) => !open && setConfirm(null)}
        onConfirm={() => remove.mutate()}
        title={
          <Rich
            text={m.org_settings_delete_title({ name: organization.name })}
            tags={{ name: (s) => <bdi>{s}</bdi> }}
          />
        }
        description={m.org_settings_delete_confirm()}
        confirmLabel={m.org_settings_delete()}
        confirmationValue={organization.slug}
        isPending={remove.isPending}
        error={remove.error}
      />
    </div>
  );
}
