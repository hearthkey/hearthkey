import { useState } from 'react';
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router';
import { ProjectCard } from '@/components/platform';
import type { Project } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Project card',
  description:
    'A project as a card that opens its secrets, on /projects and the home page: name, slug, your roles, its environments and, when access comes through a group, which one. A project whose organization requires two-step verification of a session that signed in without it is dimmed, opens nothing and points at the account.',
};

const env = (slug: string, name: string) => ({
  id: slug,
  slug,
  name,
  position: 0,
  createdAt: '2026-09-01T09:00:00Z',
  updatedAt: '2026-09-01T09:00:00Z',
});

const projects: Project[] = [
  {
    id: 'p1',
    name: 'Homelab',
    slug: 'homelab',
    color: 'orange',
    description: 'Media server, backups and the home automation hub.',
    environments: [env('dev', 'Development'), env('staging', 'Staging'), env('prod', 'Production')],
    roles: ['admin'],
    viaGroups: [],
    secretOverwrite: 'warn',
    defaultEnvironments: [],
    organization: null,
    mfaRequiredBy: null,
    mfaRequired: false,
    isMember: true,
    deletedAt: null,
    createdAt: '2026-09-01T09:00:00Z',
    updatedAt: '2026-09-01T09:00:00Z',
  },
  {
    id: 'p2',
    name: 'Billing service',
    slug: 'billing-service',
    color: 'teal',
    description: '',
    environments: [env('prod', 'Production')],
    roles: ['viewer'],
    viaGroups: ['finance'],
    secretOverwrite: 'warn',
    defaultEnvironments: [],
    organization: null,
    mfaRequiredBy: null,
    mfaRequired: false,
    isMember: false,
    deletedAt: null,
    createdAt: '2026-08-14T09:00:00Z',
    updatedAt: '2026-08-14T09:00:00Z',
  },
  {
    id: 'p3',
    name: 'Payments vault',
    slug: 'payments-vault',
    color: 'pink',
    description: 'Card processor keys.',
    environments: [env('prod', 'Production')],
    roles: ['member'],
    viaGroups: [],
    secretOverwrite: 'warn',
    defaultEnvironments: [],
    organization: { id: 'o1', slug: 'acme', name: 'Acme' },
    mfaRequiredBy: 'organization',
    mfaRequired: true,
    isMember: true,
    deletedAt: null,
    createdAt: '2026-07-02T09:00:00Z',
    updatedAt: '2026-07-02T09:00:00Z',
  },
];

// The card is a router link, and the gallery has no router of its own.
function Cards() {
  return (
    <div className="grid max-w-3xl gap-4 sm:grid-cols-2">
      {projects.map((p) => (
        <ProjectCard key={p.id} project={p} onClick={(e) => e.preventDefault()} />
      ))}
    </div>
  );
}

export default function ProjectCardStory() {
  const [router] = useState(() =>
    createRouter({
      routeTree: createRootRoute({ component: Cards }),
      history: createMemoryHistory(),
    }),
  );
  return (
    <Example label="Direct access, and access through a group">
      <RouterProvider router={router} />
    </Example>
  );
}
