import { Suspense, useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { UserAdmin, instanceInviteRoles } from '@/components/platform';
import type { UserAdminAddress } from '@/components/platform';
import type { AdminUser, UserStatus } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'User admin',
  description:
    'The people table the instance users page and an organization’s People tab share. Without scope it lists every account with its instance role and, where organizations are turned on or own someone, an Organization column naming the owner; with scope it lists the organization’s own people, then (isExternal) its members from outside under a heading, with no account actions. may turns actions off; inviteRefusal disables Invite and says why.',
};

const person = (
  id: string,
  name: string,
  email: string,
  status: UserStatus = 'active',
  over: Partial<AdminUser> = {},
): AdminUser & { external: boolean } => ({
  id,
  email,
  firstName: name.split(' ')[0] ?? '',
  lastName: name.split(' ')[1] ?? '',
  displayName: '',
  name,
  photoUrl: null,
  status,
  instanceRole: 'member',
  organization: null,
  canCreateProjects: false,
  canCreateIdentities: false,
  mfa: { totp: status === 'active', passkeys: 0 },
  groups: [],
  inviteExpiresAt: status === 'invited' ? new Date(Date.now() + 86_400_000).toISOString() : null,
  lastLoginAt: status === 'active' ? new Date(Date.now() - 3_600_000).toISOString() : null,
  createdAt: '2026-09-01T09:00:00.000Z',
  updatedAt: '2026-09-01T09:00:00.000Z',
  external: false,
  ...over,
});

const instancePeople = [
  person('u1', 'Ada Lovelace', 'ada@example.com', 'active', { instanceRole: 'admin' }),
  person('u2', 'Grace Hopper', 'grace@example.com'),
  person('u3', '', 'new@example.com', 'invited'),
  person('u4', 'Wile Coyote', 'wile@acme.example', 'active', {
    instanceRole: null,
    organization: { id: 'org1', slug: 'acme', name: 'Acme' },
  }),
];

const organizationPeople = [
  person('o1', 'Wile Coyote', 'wile@acme.example', 'active', {
    groups: [{ id: 'g1', slug: 'ops', name: 'Ops' }],
  }),
  person('o2', 'Road Runner', 'road@acme.example', 'disabled'),
  { ...person('o3', 'Eve External', 'eve@contractor.example'), external: true },
];

/**
 * The gallery has no server: while this story is on screen it answers the
 * people and group lists from the rows above, the way the server pages them,
 * and the status, with organizations on.
 */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const url = new URL(
        String(typeof input === 'string' ? input : (input as Request).url),
        'http://x',
      );
      const scoped = url.pathname.startsWith('/api/v1/organizations/');
      // Organizations on, so the instance's list has its Organization column.
      if (url.pathname === '/api/v1/status') {
        return Response.json({ features: { organizations: true } });
      }
      if (url.pathname.endsWith('/users')) {
        const status = url.searchParams.get('status');
        const rows = (scoped ? organizationPeople : instancePeople).filter(
          (u) => !status || u.status === status,
        );
        const limit = Number(url.searchParams.get('limit') ?? 100);
        return Response.json({
          users: rows.slice(0, limit),
          nextCursor: null,
          prevCursor: null,
          offset: 0,
          totalCount: rows.length,
        });
      }
      if (url.pathname.endsWith('/groups') || url.pathname.endsWith('/projects')) {
        return Response.json({
          groups: [],
          projects: [],
          nextCursor: null,
          prevCursor: null,
          offset: 0,
          totalCount: 0,
        });
      }
      return real(input, init);
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

function useAddress(): UserAdminAddress {
  const [search, setSearch] = useState<string | undefined>();
  const [status, setStatus] = useState<UserStatus | undefined>();
  return {
    search,
    status,
    onSearch: setSearch,
    onStatus: setStatus,
    onCursor: () => {},
  };
}

function Demo({ organization }: { organization: boolean }) {
  const address = useAddress();
  return (
    <Suspense fallback={<Spinner className="text-accent" />}>
      <div className="space-y-4">
        <UserAdmin
          scope={organization ? { organization: 'acme' } : undefined}
          address={address}
          inviteRoles={
            organization
              ? [
                  { value: 'member', label: 'Member' },
                  { value: 'admin', label: 'Admin' },
                  { value: 'no-access', label: 'No access' },
                ]
              : instanceInviteRoles()
          }
          inviteRoleLabel={organization ? 'Organization role' : 'Instance role'}
          invite={async () => {
            await new Promise((done) => setTimeout(done, 600));
            return {
              link: 'https://hearthkey.example/invite/hki_example',
              linkExpiresAt: new Date(Date.now() + 7 * 86_400_000).toISOString(),
              mailSent: false,
            };
          }}
          may={{ invite: true, edit: true, delete: true }}
          isExternal={(user) => (user as AdminUser & { external: boolean }).external}
        />
      </div>
    </Suspense>
  );
}

export default function UserAdminStory() {
  useFakeServer();
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  return (
    <QueryClientProvider client={client}>
      <Example label="The instance">
        <Demo organization={false} />
      </Example>
      <Example label="An organization, with a member from outside">
        <Demo organization />
      </Example>
    </QueryClientProvider>
  );
}
