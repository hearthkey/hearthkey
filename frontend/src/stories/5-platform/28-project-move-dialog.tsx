import { useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Button } from '@/components/primitive';
import { ProjectMoveDialog } from '@/components/platform';
import type { Membership, OrganizationRef, Role } from '@/lib/api';
import { Example, Row } from '../gallery/helpers';

export const story = {
  name: 'Project move dialog',
  description:
    'The confirmation a project’s settings and an organization’s Projects tab share for moving a project in, out or across. Moving out lists the members the organization owns, which it removes first, and names members from outside who hold a role the organization defines, holding the move until their roles change. Nothing is moved here: the move itself waits forever.',
};

const acme: OrganizationRef = { id: 'o1', slug: 'acme', name: 'Acme' };
const globex: OrganizationRef = { id: 'o2', slug: 'globex', name: 'Globex' };

const assignment = (role: string, custom?: string) => ({
  id: `ra-${role}`,
  role: custom ? 'custom' : role,
  customRoleId: custom ? `cr-${custom}` : null,
  customRoleSlug: custom ?? null,
  isTemporary: false,
  temporaryMode: '',
  temporaryRange: '',
  temporaryAccessStartTime: null,
  temporaryAccessEndTime: null,
  expired: false,
});

const member = (
  id: string,
  name: string,
  external: boolean,
  roles: ReturnType<typeof assignment>[],
): Membership => ({
  id,
  subject: { type: 'user', id: `u-${id}` },
  user: { id: `u-${id}`, email: `${id}@example.com`, name, photoUrl: null, status: 'active' },
  identity: null,
  group: null,
  roles,
  privilegeCount: 0,
  viaGroups: [],
  createdAt: '2026-09-01T09:00:00.000Z',
  scope: 'project',
  organization: null,
  inherited: false,
  external,
  projectRoles: [],
});

const deployer: Role = {
  id: 'cr-deployer',
  slug: 'deployer',
  name: 'Deployer',
  description: '',
  builtIn: false,
  permissions: [],
  assignedCount: 1,
  hidden: false,
  hiddenBy: null,
  scope: 'project',
  organization: acme,
  createdAt: '2026-09-01T09:00:00.000Z',
  updatedAt: '2026-09-01T09:00:00.000Z',
};

const users: Record<string, Membership[]> = {
  homelab: [
    member('olive', 'Olive Owned', false, [assignment('member')]),
    member('ezra', 'Ezra External', true, [assignment('admin')]),
  ],
  'acme-web': [member('ines', 'Ines Outside', true, [assignment('custom', 'deployer')])],
};

const page = (rows: unknown[], plural: string) =>
  Response.json({ [plural]: rows, nextCursor: null, prevCursor: null, offset: 0, totalCount: 0 });

/** No server here: the member and role lists answer from the rows above; a move never returns. */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const url = new URL(
        String(typeof input === 'string' ? input : (input as Request).url),
        'http://x',
      );
      const project = /\/projects\/([^/]+)/.exec(url.pathname)?.[1] ?? '';
      if (url.pathname.endsWith('/memberships')) {
        const rows = url.searchParams.get('type') === 'user' ? (users[project] ?? []) : [];
        return page(rows, 'memberships');
      }
      if (url.pathname.endsWith('/roles')) return page([deployer], 'roles');
      if (init?.method === 'PATCH' || init?.method === 'DELETE') return new Promise(() => {});
      return real(input, init);
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

type Case = {
  slug: string;
  name: string;
  from: OrganizationRef | null;
  to: OrganizationRef | null;
};

const cases: { label: string; move: Case }[] = [
  { label: 'In', move: { slug: 'homelab', name: 'Homelab', from: null, to: acme } },
  {
    label: 'Out, removing owned members',
    move: { slug: 'homelab', name: 'Homelab', from: acme, to: null },
  },
  { label: 'Across', move: { slug: 'homelab', name: 'Homelab', from: acme, to: globex } },
  {
    label: 'Out, held by the organization’s role',
    move: { slug: 'acme-web', name: 'Acme Web', from: acme, to: null },
  },
];

export default function ProjectMoveDialogStory() {
  useFakeServer();
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  const [open, setOpen] = useState<Case | null>(null);
  return (
    <QueryClientProvider client={client}>
      <Example label="Open one">
        <Row>
          {cases.map((c) => (
            <Button key={c.label} onClick={() => setOpen(c.move)}>
              {c.label}
            </Button>
          ))}
        </Row>
      </Example>
      {open ? (
        <ProjectMoveDialog
          project={{ slug: open.slug, name: open.name, organization: open.from }}
          to={open.to}
          onClose={() => setOpen(null)}
        />
      ) : null}
    </QueryClientProvider>
  );
}
