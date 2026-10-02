import { useState } from 'react';
import { RolePicker } from '@/components/platform';
import type { Role } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Role picker',
  description:
    'Which roles to give. Several can be chosen, because a membership is the union of its roles; they are typed for and shown as chips, so a project with many custom roles still fits. A hidden role is offered only when the membership already holds it, so it can be kept or taken away but not added, and a locked one cannot be turned off at all.',
};

const projectRole = (over: Partial<Role> & { slug: string; name: string }): Role => ({
  id: null,
  description: '',
  builtIn: true,
  permissions: [],
  assignedCount: 0,
  hidden: false,
  hiddenBy: null,
  scope: 'project',
  organization: null,
  createdAt: '',
  updatedAt: '',
  ...over,
});

const roles: Role[] = [
  projectRole({ slug: 'admin', name: 'Admin' }),
  projectRole({ slug: 'member', name: 'Developer' }),
  projectRole({ slug: 'viewer', name: 'Viewer', hidden: true, hiddenBy: 'project' }),
  projectRole({ slug: 'no-access', name: 'No access' }),
  projectRole({ slug: 'jellyfin-operator', name: 'Jellyfin operator', builtIn: false }),
  projectRole({ slug: 'backup-reader', name: 'Backup reader', builtIn: false }),
  projectRole({ slug: 'ci-deployer', name: 'CI deployer', builtIn: false }),
  projectRole({ slug: 'dns-editor', name: 'DNS editor', builtIn: false }),
  projectRole({ slug: 'home-assistant', name: 'Home Assistant', builtIn: false }),
];

export default function RolePickerStory() {
  const [fresh, setFresh] = useState<string[]>(['member']);
  const [held, setHeld] = useState<string[]>(['viewer', 'jellyfin-operator']);
  const [lastAdmin, setLastAdmin] = useState<string[]>(['admin']);
  return (
    <div className="space-y-6">
      <Example label="Adding someone" note="the hidden Viewer is not offered">
        <RolePicker roles={roles} value={fresh} onChange={setFresh} />
      </Example>
      <Example label="Changing a membership that holds a hidden role">
        <RolePicker roles={roles} value={held} onChange={setHeld} held={['viewer']} />
      </Example>
      <Example label="The last administrator" note="Admin cannot be turned off here">
        <RolePicker roles={roles} value={lastAdmin} onChange={setLastAdmin} locked={['admin']} />
      </Example>
    </div>
  );
}
