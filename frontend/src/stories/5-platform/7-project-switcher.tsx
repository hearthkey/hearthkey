import { useState } from 'react';
import { ChevronsUpDownIcon } from 'lucide-react';
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
  DropdownMenu,
  DropdownMenuTrigger,
} from '@/components/primitive';
import { ProjectChip, ProjectMenu } from '@/components/platform';
import type { Project, ProjectColor } from '@/lib/api';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Project switcher',
  description:
    'The project crumb is the switcher: chip, name, chevron. The search field has focus when the menu opens and filters by name or slug; each row shows the role there and the current project is checked. A project whose organization requires two-step verification of a session that signed in without it is disabled and says so. "New project" is absent when the caller may not create one. When the projects belong to more than one organization they are headed by organization, organizations by name and the instance-level ones last under "No organization".',
};

const acme = { id: 'o1', slug: 'acme', name: 'Acme' };
const globex = { id: 'o2', slug: 'globex', name: 'شركة غلوبكس' };

const project = (
  id: string,
  name: string,
  slug: string,
  color: ProjectColor,
  roles: string[],
  mfaRequired = false,
  organization: Project['organization'] = mfaRequired ? acme : null,
): Project => ({
  id,
  name,
  slug,
  color,
  roles,
  description: '',
  organization,
  mfaRequiredBy: mfaRequired ? 'organization' : null,
  mfaRequired,
  secretOverwrite: 'warn',
  defaultEnvironments: [],
  environments: [],
  viaGroups: [],
  isMember: true,
  deletedAt: null,
  createdAt: '2026-09-07T10:00:00.000Z',
  updatedAt: '2026-09-07T10:00:00.000Z',
});

const projects = [
  project('p1', 'Homelab', 'homelab', 'orange', ['admin']),
  project('p2', 'Billing service', 'billing-service', 'teal', ['admin']),
  project('p3', 'Platform', 'platform', 'violet', ['member']),
  project('p4', 'مشروع الشبكة', 'network', 'lime', ['viewer']),
  project('p5', 'Payments vault', 'payments-vault', 'pink', ['member'], true),
];

/** The same projects spread over two organizations and the instance. */
const grouped = [
  project('p1', 'Homelab', 'homelab', 'orange', ['admin']),
  project('p2', 'Billing service', 'billing-service', 'teal', ['admin'], false, acme),
  project('p3', 'Platform', 'platform', 'violet', ['member'], false, globex),
  project('p4', 'مشروع الشبكة', 'network', 'lime', ['viewer'], false, globex),
  project('p5', 'Payments vault', 'payments-vault', 'pink', ['member'], true, acme),
];

function Switcher({ canCreate, list = projects }: { canCreate: boolean; list?: Project[] }) {
  const [current, setCurrent] = useState(list[0]);
  return (
    <Breadcrumb>
      <BreadcrumbList>
        <BreadcrumbItem>
          <DropdownMenu>
            <DropdownMenuTrigger className="flex min-w-0 cursor-pointer items-center gap-1.5 rounded px-1 py-0.5 text-foreground outline-0 transition-colors hover:bg-foreground/5 focus-visible:ring-2 focus-visible:ring-ring/50">
              <ProjectChip color={current.color} />
              <bdi className="truncate">{current.name}</bdi>
              <ChevronsUpDownIcon className="size-3.5 shrink-0 text-accent" />
            </DropdownMenuTrigger>
            <ProjectMenu
              current={current}
              projects={list}
              canCreate={canCreate}
              onChoose={(choice) => {
                if (typeof choice !== 'string') setCurrent(choice);
              }}
            />
          </DropdownMenu>
        </BreadcrumbItem>
        <BreadcrumbSeparator />
        <BreadcrumbItem>
          <BreadcrumbPage>Secrets</BreadcrumbPage>
        </BreadcrumbItem>
      </BreadcrumbList>
    </Breadcrumb>
  );
}

export default function ProjectSwitcherStory() {
  return (
    <Stack>
      <Example label="In the breadcrumb" note="choosing a project changes the crumb.">
        <Switcher canCreate />
      </Example>
      <Example label="Without permission to create projects">
        <Switcher canCreate={false} />
      </Example>
      <Example
        label="Across organizations"
        note="headed by organization, by name, the instance-level ones last."
      >
        <Switcher canCreate list={grouped} />
      </Example>
    </Stack>
  );
}
