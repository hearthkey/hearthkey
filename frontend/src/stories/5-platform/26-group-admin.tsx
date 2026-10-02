import { Suspense, useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { GroupDetail, GroupList } from '@/components/platform';
import type { Group, GroupDetail as GroupDetailShape, GroupMember } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Group admin',
  description:
    'The two panes the instance’s groups page and an organization’s Groups tab share: GroupList (link draws each row, createRefusal disables New with the reason under it, heading picks h1 or h2) and GroupDetail (members paged and searched, what it reaches, may turning edits off; ownsHeader names the group in the header). With scope, the group has no instance role row. A project reached through the organization that owns it is marked Through it.',
};

const group: Group = {
  id: 'g1',
  name: 'Platform',
  slug: 'platform',
  description: 'The people who run the cluster.',
  instanceRole: null,
  canCreateProjects: false,
  source: 'local',
  memberCount: 2,
  organization: null,
  createdAt: '2026-09-01T09:00:00.000Z',
  updatedAt: '2026-09-01T09:00:00.000Z',
};

const viewer = {
  id: 'ra1',
  role: 'viewer',
  customRoleId: null,
  customRoleSlug: null,
  isTemporary: false,
  temporaryMode: '',
  temporaryRange: '',
  temporaryAccessStartTime: null,
  temporaryAccessEndTime: null,
  expired: false,
} as const;

// One project reached directly, and one through the organization that owns it.
const detail: GroupDetailShape = {
  ...group,
  projects: [
    {
      id: 'p1',
      slug: 'homelab',
      name: 'Homelab',
      roles: [viewer],
      inherited: false,
      organization: null,
    },
    {
      id: 'p2',
      slug: 'acme-api',
      name: 'Acme API',
      roles: [{ ...viewer, id: 'ra2' }],
      inherited: true,
      organization: { id: 'o1', slug: 'acme', name: 'Acme' },
    },
  ],
};

const members: GroupMember[] = [
  {
    id: 'user:u1',
    user: {
      id: 'u1',
      email: 'ada@example.com',
      name: 'Ada Lovelace',
      photoUrl: null,
      status: 'active',
    },
    identity: null,
    createdAt: '2026-09-01T09:00:00.000Z',
  },
  {
    id: 'identity:i1',
    user: null,
    identity: { id: 'i1', name: 'ci-runner' },
    createdAt: '2026-09-01T09:00:00.000Z',
  },
];

const page = (rows: unknown[], plural: string) =>
  Response.json({
    [plural]: rows,
    nextCursor: null,
    prevCursor: null,
    offset: 0,
    totalCount: rows.length,
  });

/** No server here: the group routes answer from the rows above while the story is shown. */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const path = new URL(
        String(typeof input === 'string' ? input : (input as Request).url),
        'http://x',
      ).pathname;
      if (path.endsWith('/members')) return page(members, 'members');
      if (path.endsWith('/groups/g1')) return Response.json(detail);
      if (path.endsWith('/groups')) return page([group], 'groups');
      if (path.endsWith('/identities')) return page([], 'identities');
      return real(input, init);
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

function Demo({ organization }: { organization: boolean }) {
  const [search, setSearch] = useState<string | undefined>();
  const scope = organization ? { organization: 'acme' } : undefined;
  return (
    <Suspense fallback={<Spinner className="text-accent" />}>
      <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
        <GroupList
          scope={scope}
          heading="h2"
          link={(_group, className, children) => (
            <a href="#group-admin" data-status="active" className={className}>
              {children}
            </a>
          )}
          onCreated={() => {}}
          createRefusal={
            organization ? (
              <span className="text-sm text-accent">Needs an enterprise licence</span>
            ) : undefined
          }
        />
        <div className="min-w-0 flex-1">
          <GroupDetail
            scope={scope}
            id="g1"
            ownsHeader={false}
            address={{ search, onSearch: setSearch, onCursor: () => {} }}
            onRenamed={() => {}}
            onDeleted={() => {}}
          />
        </div>
      </div>
    </Suspense>
  );
}

export default function GroupAdminStory() {
  useFakeServer();
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  return (
    <QueryClientProvider client={client}>
      <Example label="The instance">
        <Demo organization={false} />
      </Example>
      <Example label="An organization whose licence has lapsed">
        <Demo organization />
      </Example>
    </QueryClientProvider>
  );
}
