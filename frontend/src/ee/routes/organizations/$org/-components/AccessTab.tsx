import { useMemo, useState } from 'react';
import type { ComponentType } from 'react';
import {
  keepPreviousData,
  useMutation,
  useQueries,
  useQuery,
  useQueryClient,
  useSuspenseQueries,
  useSuspenseQuery,
} from '@tanstack/react-query';
import { XIcon } from 'lucide-react';
import {
  Badge,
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
  Tabs,
  TabsList,
  TabsPanel,
  TabsTab,
} from '@/components/primitive';
import { RoleChips, RolePicker } from '@/components/platform';
import {
  adminMembershipsQueryOptions,
  assignmentSlug,
  describeError,
  membershipPageQueryOptions,
  membershipsKey,
  permissionsQueryOptions,
  rolesQueryOptions,
  sameAssignment,
  updateMembership,
} from '@/lib/api';
import type { MemberKind, Membership, OrganizationScope, Role } from '@/lib/api';
import { can } from '@/lib/can';
import { Rich } from '@/lib/i18n';
import { usePageSize } from '@/lib/pagination';
import { roleName } from '@/lib/roles';
import { m } from '@/paraglide/messages';
import { DurationField } from '@/routes/_project/access/-components/DurationField';
import { AccessExtensionContext } from '@/routes/_project/access/-components/extension';
import type { AccessExtension } from '@/routes/_project/access/-components/extension';
import { GroupsTab } from '@/routes/_project/access/-components/GroupsTab';
import { IdentitiesTab } from '@/routes/_project/access/-components/IdentitiesTab';
import { memberName, roleInput } from '@/routes/_project/access/-components/members';
import type { TabAddress } from '@/routes/_project/access/-components/members';
import { UsersTab } from '@/routes/_project/access/-components/UsersTab';
import { organizationPolicyQueryOptions } from '@/ee/api';
import type { Organization } from '@/ee/api';
import { NeedsLicense } from '@/ee/components/LicenseNotice';
import { useLicensedGrowth } from '@/ee/lib/organization';
import { EffectiveSheet } from './EffectiveSheet';

/** The Access tab's own tabs, one per kind of member, as the address names them. */
export const accessKinds = ['users', 'identities', 'groups'] as const;
export type AccessKind = (typeof accessKinds)[number];

const kinds: {
  tab: AccessKind;
  kind: MemberKind;
  subject: string;
  label: () => string;
  Tab: ComponentType<{
    project: OrganizationScope;
    lastAdmin: string | null;
    address: TabAddress;
  }>;
}[] = [
  {
    tab: 'users',
    kind: 'user',
    subject: 'member',
    label: () => m.access_tab_users(),
    Tab: UsersTab,
  },
  {
    tab: 'identities',
    kind: 'identity',
    subject: 'identity',
    label: () => m.access_tab_identities(),
    Tab: IdentitiesTab,
  },
  {
    tab: 'groups',
    kind: 'group',
    subject: 'groups',
    label: () => m.access_tab_groups(),
    Tab: GroupsTab,
  },
];

/** The Access tab's address: the kind open, and that kind's table. */
export interface AccessAddress extends TabAddress {
  kind?: AccessKind;
  onKind: (kind: AccessKind) => void;
}

/** The built-in project roles an organization can apply in its projects. */
const projectBuiltIns = ['admin', 'member', 'viewer', 'no-access'];

/**
 * The roles a membership's project roles may name: the four built-in project
 * roles, less the ones the organization hides (`admin` never is), then the
 * organization's custom roles for its projects.
 */
function projectRoleOptions(listed: Role[], hidden: string[]): Role[] {
  const builtIns = projectBuiltIns.map((slug): Role => ({
    id: null,
    slug,
    name: roleName(slug),
    description: '',
    builtIn: true,
    permissions: [],
    assignedCount: 0,
    hidden: hidden.includes(slug),
    hiddenBy: hidden.includes(slug) ? 'organization' : null,
    scope: 'project',
    organization: null,
    createdAt: '',
    updatedAt: '',
  }));
  return [...builtIns, ...listed.filter((r) => r.scope === 'project')];
}

/**
 * Who belongs to one organization, and as what: the project's access tabs at
 * the organization's scope. Each row carries its organization role, its
 * additional privileges (at the organization, or in every project it owns)
 * and the project roles it applies in every project the organization owns,
 * which the row menu edits. The last organization admin who is a person, or
 * a group with someone in it, keeps that role, as a project's last admin
 * does. Adding anything is growth, which a lapsed licence turns off;
 * removing is not.
 */
export function AccessTab({
  organization,
  address,
}: {
  organization: Organization;
  address: AccessAddress;
}) {
  const scope = useMemo(() => ({ organization: organization.slug }), [organization.slug]);
  const growth = useLicensedGrowth();
  const { data: permissions } = useSuspenseQuery(permissionsQueryOptions(scope));
  const { data: listed } = useSuspenseQuery(rolesQueryOptions(scope));
  // Garnish: which built-in project roles the organization hides.
  const policy = useQuery(organizationPolicyQueryOptions(organization.slug)).data;
  const options = useMemo(
    () => projectRoleOptions(listed, policy?.hiddenRoles ?? []),
    [listed, policy],
  );
  const shown = kinds.filter((k) => can(permissions.permissions, k.subject, 'read'));
  // A role the organization lacks narrows nothing.
  const role = listed.some((r) => r.slug === address.role) ? address.role : undefined;
  const open = shown.find((k) => k.tab === address.kind) ?? shown[0];
  const size = usePageSize();
  const totals = useQueries({
    queries: shown.map((k) => ({
      ...membershipPageQueryOptions(scope, k.kind, {
        search: '',
        role: '',
        limit: size,
        cursor: null,
      }),
      placeholderData: keepPreviousData,
    })),
  });
  const admins = useSuspenseQueries({
    queries: shown
      .filter((k) => k.kind !== 'identity')
      .map((k) => adminMembershipsQueryOptions(scope, k.kind)),
  });
  // The organization keeps one standing admin held by a person or by a group
  // with someone in it; the server refuses to drop the last with last_admin.
  const lastAdmin = useMemo(() => {
    const direct = admins
      .flatMap((list) => list.data)
      .filter(
        (member) =>
          member.subject.type !== 'identity' &&
          (member.subject.type !== 'group' || (member.group?.memberCount ?? 0) > 0) &&
          member.roles.some(
            (role) => assignmentSlug(role) === 'admin' && !role.isTemporary && !role.expired,
          ),
      );
    return direct.length === 1 ? direct[0]!.id : null;
  }, [admins]);

  const extension: AccessExtension = useMemo(
    () => ({
      organization: { id: organization.id, slug: organization.slug, name: organization.name },
      columns: [
        {
          key: 'project-roles',
          header: m.org_access_column_project_roles(),
          cell: (membership) =>
            membership.projectRoles.length > 0 ? (
              <RoleChips assignments={membership.projectRoles} roles={options} />
            ) : (
              <span className="text-muted">{m.access_nothing()}</span>
            ),
        },
      ],
      menu: [
        {
          key: 'project-roles',
          label: m.org_access_menu_project_roles(),
          render: (membership, onClose) => (
            <ProjectRolesDialog
              scope={scope}
              membership={membership}
              roles={options}
              mayAdd={growth}
              onClose={onClose}
            />
          ),
        },
      ],
      panels: {
        effective: (membership, onClose) => (
          <EffectiveSheet scope={scope} membership={membership} onClose={onClose} />
        ),
      },
      growthRefusal: growth ? undefined : <NeedsLicense />,
    }),
    [organization, options, scope, growth],
  );

  if (!open) return <p className="text-sm text-accent">{m.org_nothing_shown()}</p>;

  return (
    <AccessExtensionContext.Provider value={extension}>
      <Tabs value={open.tab} onValueChange={(value) => address.onKind(value as AccessKind)}>
        <TabsList>
          {shown.map((k, index) => (
            <TabsTab key={k.tab} value={k.tab} count={totals[index]?.data?.totalCount}>
              {k.label()}
            </TabsTab>
          ))}
        </TabsList>
        {shown.map(({ tab, Tab }) => (
          <TabsPanel key={tab} value={tab}>
            {tab === open.tab ? (
              <Tab project={scope} lastAdmin={lastAdmin} address={{ ...address, role }} />
            ) : null}
          </TabsPanel>
        ))}
      </Tabs>
    </AccessExtensionContext.Provider>
  );
}

/**
 * A membership's project roles: the roles it holds in every project the
 * organization owns, as if held there directly. New ones can be given for a
 * while; ones given for a while are kept as they were granted unless taken
 * away here. While the licence is not in force, roles can only be taken away.
 */
function ProjectRolesDialog({
  scope,
  membership,
  roles,
  mayAdd,
  onClose,
}: {
  scope: OrganizationScope;
  membership: Membership;
  roles: Role[];
  mayAdd: boolean;
  onClose: () => void;
}) {
  const queryClient = useQueryClient();
  const permanent = membership.projectRoles.filter((role) => !role.isTemporary);
  const temporary = membership.projectRoles.filter((role) => role.isTemporary);
  const held = permanent.map(assignmentSlug);
  const [chosen, setChosen] = useState(held);
  const [dropped, setDropped] = useState<string[]>([]);
  const [range, setRange] = useState('');
  // Without a licence in force, only what is held is offered: taking a role
  // away is a reduction, adding one is not.
  const offered = mayAdd ? roles : roles.filter((role) => held.includes(role.slug));

  const save = useMutation({
    mutationFn: () =>
      updateMembership(scope, membership.id, {
        projectRoles: [
          ...chosen.map((slug) => roleInput(slug, roles, held.includes(slug) ? '' : range)),
          ...temporary
            .filter((role) => !dropped.includes(role.id))
            .map((role) => sameAssignment(role)),
        ],
      }),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: membershipsKey(scope) });
      onClose();
    },
  });

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            <Rich
              text={m.org_access_project_roles_title({ name: memberName(membership) })}
              tags={{ name: (inner) => <bdi>{inner}</bdi> }}
            />
          </DialogTitle>
          <DialogDescription>{m.org_access_project_roles_description()}</DialogDescription>
        </DialogHeader>
        <DialogBody>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="org-project-roles">
                {m.org_access_column_project_roles()}
              </FieldLabel>
              <RolePicker
                id="org-project-roles"
                roles={offered}
                value={chosen}
                onChange={setChosen}
                held={held}
              />
              {!mayAdd ? <NeedsLicense /> : null}
            </Field>
            {mayAdd ? (
              <DurationField id="org-project-roles-duration" value={range} onChange={setRange} />
            ) : null}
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
                        aria-label={m.access_change_roles_drop({ role: assignmentSlug(role) })}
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
            {membership.external ? (
              <p className="text-sm text-accent">
                <Badge variant="outline">{m.admin_users_external()}</Badge>{' '}
                {m.org_access_external_note()}
              </p>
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
