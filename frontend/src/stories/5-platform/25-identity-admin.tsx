import { Suspense, useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { IdentityAdmin } from '@/components/platform';
import type { Identity } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Identity admin',
  description:
    'The identities table the identities page and an organization’s Identities tab share. scope sends every call to the organization; mayCreate shows New identity and createRefusal disables it with the reason beside it; may turns rename, rotate and delete off; owners (instance scope) asks where a new one belongs, the instance and each organization that allows it, and an organization’s identity on the instance’s list carries its name. A new or rotated secret is shown once.',
};

const identities: Identity[] = [
  {
    id: 'i1',
    name: 'jellyfin',
    clientId: '3f2c7a90-1b44-4c1e-9f0a-2d6b8e1c5a77',
    lastLoginAt: new Date(Date.now() - 7_200_000).toISOString(),
    organization: null,
    createdBy: null,
    createdAt: '2026-09-01T09:00:00.000Z',
    updatedAt: '2026-09-01T09:00:00.000Z',
  },
  {
    id: 'i2',
    name: 'ci-runner',
    clientId: '9a1e4b22-7c3d-4f6a-8b5e-0c2d4f6a8b1e',
    lastLoginAt: null,
    organization: { id: 'o1', slug: 'acme', name: 'Acme' },
    createdBy: null,
    createdAt: '2026-09-01T09:00:00.000Z',
    updatedAt: '2026-09-01T09:00:00.000Z',
  },
];

/** No server here: the identity routes answer from the rows above while the story is shown. */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const url = new URL(
        String(typeof input === 'string' ? input : (input as Request).url),
        'http://x',
      );
      if (!url.pathname.includes('/identities')) return real(input, init);
      await new Promise((done) => setTimeout(done, 300));
      if (init?.method === 'POST') {
        return Response.json({ ...identities[0]!, name: 'new', clientSecret: 'hks_example' });
      }
      return Response.json({
        identities,
        nextCursor: null,
        prevCursor: null,
        offset: 0,
        totalCount: identities.length,
      });
    };
    return () => {
      window.fetch = real;
    };
  }, []);
}

const acme = { id: 'o1', slug: 'acme', name: 'Acme' };

function Demo({ refused }: { refused: boolean }) {
  const [search, setSearch] = useState<string | undefined>();
  return (
    <Suspense fallback={<Spinner className="text-accent" />}>
      <div className="space-y-4">
        <IdentityAdmin
          scope={refused ? { organization: 'acme' } : undefined}
          address={{ search, onSearch: setSearch, onCursor: () => {} }}
          mayCreate
          owners={refused ? undefined : [null, acme]}
          createRefusal={
            refused ? (
              <span className="text-sm text-accent">Needs an enterprise licence</span>
            ) : undefined
          }
        />
      </div>
    </Suspense>
  );
}

export default function IdentityAdminStory() {
  useFakeServer();
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  return (
    <QueryClientProvider client={client}>
      <Example label="The instance">
        <Demo refused={false} />
      </Example>
      <Example label="An organization whose licence has lapsed">
        <Demo refused />
      </Example>
    </QueryClientProvider>
  );
}
