import { RoleChips } from '@/components/platform';
import type { ProjectRole, RoleAssignment } from '@/lib/api';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Role chips',
  description:
    'The roles one membership holds. A temporary grant says how long is left, an expired one is struck through and dated, and a role the project no longer offers carries a hidden mark.',
};

const at = (minutes: number) => new Date(Date.now() + minutes * 60_000).toISOString();

const role = (over: Partial<RoleAssignment> & { id: string; role: string }): RoleAssignment => ({
  customRoleId: null,
  customRoleSlug: null,
  isTemporary: false,
  temporaryMode: null,
  temporaryRange: null,
  temporaryAccessStartTime: null,
  temporaryAccessEndTime: null,
  expired: false,
  ...over,
});

const projectRole = (over: Partial<ProjectRole> & { slug: string; name: string }): ProjectRole => ({
  id: null,
  description: '',
  builtIn: true,
  permissions: [],
  assignedCount: 0,
  hidden: false,
  hiddenBy: null,
  createdAt: '',
  updatedAt: '',
  ...over,
});

const roles: ProjectRole[] = [
  projectRole({ slug: 'admin', name: 'Admin' }),
  projectRole({ slug: 'member', name: 'Developer' }),
  projectRole({ slug: 'viewer', name: 'Viewer', hidden: true, hiddenBy: 'instance' }),
  projectRole({ slug: 'jellyfin-operator', name: 'Jellyfin operator', builtIn: false }),
];

export default function RoleChipsStory() {
  return (
    <Example label="One row's roles">
      <Stack>
        <RoleChips roles={roles} assignments={[role({ id: '1', role: 'admin' })]} />
        <RoleChips
          roles={roles}
          assignments={[
            role({ id: '2', role: 'member' }),
            role({
              id: '3',
              role: 'custom',
              customRoleSlug: 'jellyfin-operator',
              isTemporary: true,
              temporaryRange: '4h',
              temporaryAccessEndTime: at(192),
            }),
          ]}
        />
        <RoleChips roles={roles} assignments={[role({ id: '4', role: 'viewer' })]} />
        <RoleChips
          roles={roles}
          assignments={[
            role({
              id: '5',
              role: 'member',
              isTemporary: true,
              temporaryRange: '7d',
              temporaryAccessEndTime: at(-4320),
              expired: true,
            }),
          ]}
        />
        <RoleChips roles={roles} assignments={[]} />
      </Stack>
    </Example>
  );
}
