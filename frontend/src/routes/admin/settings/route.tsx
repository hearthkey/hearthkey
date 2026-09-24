import type { ReactNode } from 'react';
import { useState } from 'react';
import { createFileRoute } from '@tanstack/react-router';
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query';
import { Badge, RadioGroup, RadioGroupItem, Switch } from '@/components/primitive';
import { ConfirmDialog, PageHeader } from '@/components/platform';
import {
  describeError,
  instanceSettingsQueryOptions,
  statusQueryOptions,
  updateInstanceSettings,
} from '@/lib/api';
import type { HideableRole, RequireMfa } from '@/lib/api';
import { requireInstanceAdmin } from '@/lib/guard';
import { useHeader } from '@/lib/header';
import type { Crumb } from '@/lib/header';
import { Rich } from '@/lib/i18n';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';

export const Route = createFileRoute('/admin/settings')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loader: ({ context }) =>
    Promise.all([
      context.queryClient.ensureQueryData(instanceSettingsQueryOptions),
      context.queryClient.ensureQueryData(statusQueryOptions),
    ]),
  component: AdminSettingsPage,
});

const crumbs: Crumb[] = [{ label: m.shell_nav_instance_settings() }];

function AdminSettingsPage() {
  useHeader(crumbs);
  return (
    <section className="max-w-2xl space-y-6">
      <PageHeader title={m.admin_settings_title()} description={m.admin_settings_intro()} />
      <TwoStepCard />
      <RolesCard />
      <ServerCard />
    </section>
  );
}

/** What the row under the currently selected requirement says, and what a
 * confirmation before switching to it says: the same sentence either way. */
function mfaDescription(value: RequireMfa, usersWithoutMfa: number): string {
  if (value === 'off') return m.admin_settings_mfa_off_description();
  if (value === 'admins')
    return m.admin_settings_mfa_admins_description({ count: usersWithoutMfa });
  return m.admin_settings_mfa_everyone_description({ count: usersWithoutMfa });
}

function TwoStepCard() {
  const queryClient = useQueryClient();
  const { data: settings } = useSuspenseQuery(instanceSettingsQueryOptions);
  const [pending, setPending] = useState<RequireMfa | null>(null);

  const update = useMutation({
    mutationFn: (requireMfa: RequireMfa) => updateInstanceSettings({ requireMfa }),
    onSuccess: (updated) => {
      queryClient.setQueryData(instanceSettingsQueryOptions.queryKey, updated);
      setPending(null);
    },
  });

  const options: { value: RequireMfa; title: string }[] = [
    { value: 'off', title: m.admin_settings_mfa_off_title() },
    { value: 'admins', title: m.admin_settings_mfa_admins_title() },
    { value: 'everyone', title: m.admin_settings_mfa_everyone_title() },
  ];

  return (
    <div className="rounded-lg border border-border bg-container p-5">
      <h2 className="mb-3 text-sm font-semibold">{m.admin_settings_mfa_heading()}</h2>
      <RadioGroup<RequireMfa>
        value={pending ?? settings.requireMfa}
        onValueChange={(value) => {
          if (value !== settings.requireMfa) setPending(value);
        }}
      >
        {options.map((option) => (
          <label key={option.value} className="flex items-start gap-3 text-sm">
            <RadioGroupItem value={option.value} />
            <span>
              <span className="font-medium text-foreground">{option.title}</span>
              {option.value === settings.requireMfa ? (
                <span className="block text-accent">
                  {mfaDescription(option.value, settings.usersWithoutMfa)}
                </span>
              ) : null}
            </span>
          </label>
        ))}
      </RadioGroup>

      <ConfirmDialog
        isOpen={pending !== null}
        onOpenChange={(open) => !open && setPending(null)}
        onConfirm={() => {
          if (pending) update.mutate(pending);
        }}
        title={m.admin_settings_mfa_confirm_title()}
        description={pending ? mfaDescription(pending, settings.usersWithoutMfa) : null}
        confirmLabel={m.admin_settings_mfa_confirm_confirm()}
        variant="primary"
        isPending={update.isPending}
        error={update.error ? describeError(update.error) : null}
      />
    </div>
  );
}

const hideableRoles: HideableRole[] = ['member', 'viewer', 'no-access'];

function RolesCard() {
  const queryClient = useQueryClient();
  const { data: settings } = useSuspenseQuery(instanceSettingsQueryOptions);
  const [pendingHide, setPendingHide] = useState<HideableRole | null>(null);

  const update = useMutation({
    mutationFn: (hiddenBuiltInRoles: HideableRole[]) =>
      updateInstanceSettings({ hiddenBuiltInRoles }),
    onSuccess: (updated) => {
      queryClient.setQueryData(instanceSettingsQueryOptions.queryKey, updated);
      setPendingHide(null);
    },
  });

  function toggle(role: HideableRole, nextShown: boolean) {
    if (!nextShown) {
      setPendingHide(role);
      return;
    }
    update.mutate(settings.hiddenBuiltInRoles.filter((r) => r !== role));
  }

  return (
    <div className="rounded-lg border border-border bg-container p-5">
      <h2 className="text-sm font-semibold">{m.admin_settings_roles_heading()}</h2>
      <p className="mt-1 mb-3 text-sm text-accent">{m.admin_settings_roles_intro()}</p>
      <div className="divide-y divide-border">
        <RoleRow name={roleName('admin')} note={m.admin_settings_roles_admin_note()} shown />
        {hideableRoles.map((role) => {
          const hidden = settings.hiddenBuiltInRoles.includes(role);
          const heldBy = settings.hiddenRoleAssignments[role] ?? 0;
          return (
            <RoleRow
              key={role}
              name={roleName(role)}
              note={heldBy > 0 ? m.admin_settings_roles_held_by({ count: heldBy }) : null}
              shown={!hidden}
              onToggle={(next) => toggle(role, next)}
            />
          );
        })}
      </div>

      <ConfirmDialog
        isOpen={pendingHide !== null}
        onOpenChange={(open) => !open && setPendingHide(null)}
        onConfirm={() => {
          if (pendingHide) update.mutate([...settings.hiddenBuiltInRoles, pendingHide]);
        }}
        title={
          pendingHide ? (
            <Rich
              text={m.admin_settings_hide_confirm_title({ role: roleName(pendingHide) })}
              tags={{ role: (s) => s }}
            />
          ) : null
        }
        description={
          pendingHide
            ? m.admin_settings_hide_confirm_description({
                count: settings.hiddenRoleAssignments[pendingHide] ?? 0,
              })
            : null
        }
        confirmLabel={m.common_hide()}
        variant="primary"
        isPending={update.isPending}
        error={update.error ? describeError(update.error) : null}
      />
    </div>
  );
}

function RoleRow({
  name,
  note,
  shown,
  onToggle,
}: {
  name: string;
  note: ReactNode;
  shown: boolean;
  onToggle?: (nextShown: boolean) => void;
}) {
  return (
    <div className="flex items-center gap-3 py-2.5">
      <div className="min-w-0 flex-1">
        <p className="font-medium text-foreground">{name}</p>
        {note ? <p className="text-sm text-accent">{note}</p> : null}
      </div>
      <span className="text-sm text-accent">
        {shown ? m.admin_settings_roles_shown() : m.admin_settings_roles_hidden()}
      </span>
      {onToggle ? <Switch checked={shown} onCheckedChange={onToggle} aria-label={name} /> : null}
    </div>
  );
}

function ServerCard() {
  const { data: facts } = useSuspenseQuery(statusQueryOptions);
  return (
    <div className="rounded-lg border border-border bg-container p-5">
      <h2 className="mb-3 text-sm font-semibold">{m.admin_settings_server_heading()}</h2>
      <dl className="grid grid-cols-[auto_1fr] items-start gap-x-6 gap-y-3 text-sm">
        <dt className="pt-0.5 text-accent">{m.admin_settings_public_url_label()}</dt>
        <dd>
          {facts.publicUrl ? (
            <code dir="ltr" className="font-mono text-[13px]">
              {facts.publicUrl}
            </code>
          ) : (
            <span className="text-muted">{m.admin_settings_public_url_unset()}</span>
          )}
        </dd>
        <dt className="pt-0.5 text-accent">{m.admin_settings_mail_label()}</dt>
        <dd className="space-y-1">
          <Badge variant={facts.mailConfigured ? 'success' : 'warning'}>
            {facts.mailConfigured
              ? m.admin_settings_mail_configured()
              : m.admin_settings_mail_not_configured()}
          </Badge>
          {!facts.mailConfigured ? (
            <p className="text-xs text-accent">
              <Rich
                text={m.admin_settings_mail_hint()}
                tags={{ code: (s) => <code dir="ltr">{s}</code> }}
              />
            </p>
          ) : null}
        </dd>
        <dt className="pt-0.5 text-accent">{m.admin_settings_passkeys_label()}</dt>
        <dd className="space-y-1">
          <Badge variant={facts.passkeysAvailable ? 'success' : 'warning'}>
            {facts.passkeysAvailable
              ? m.admin_settings_passkeys_available()
              : m.admin_settings_passkeys_unavailable()}
          </Badge>
          {!facts.passkeysAvailable ? (
            <p className="text-xs text-accent">{m.admin_settings_passkeys_hint()}</p>
          ) : null}
        </dd>
      </dl>
    </div>
  );
}
