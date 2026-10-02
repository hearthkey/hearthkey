import { Suspense, useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Spinner } from '@/components/primitive';
import { RoleEditor, RulesEditor } from '@/components/platform';
import type { RoleView } from '@/components/platform';
import type { Role, Rule } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Role editor',
  description:
    'RoleEditor is the page a project’s or an organization’s role opens on (scope, mayEdit, mayCreate, isDuplicable, note), with Save and Discard in the header. RulesEditor is its document, as cards and as JSON in one piece of state; isForbidOnly is a guardrail’s, where every rule forbids and the effect is shown but not offered.',
};

const role: Role = {
  id: 'r1',
  slug: 'deployer',
  name: 'Deployer',
  description: 'Reads every secret in production.',
  builtIn: false,
  permissions: [
    {
      subject: 'secrets',
      action: ['describeSecret', 'readValue'],
      conditions: { environment: 'prod' },
    },
  ],
  assignedCount: 2,
  hidden: false,
  hiddenBy: null,
  scope: 'project',
  organization: null,
  createdAt: '2026-09-01T09:00:00.000Z',
  updatedAt: '2026-09-01T09:00:00.000Z',
};

/** No server here: the role answers from above while the story is shown. */
function useFakeServer() {
  useEffect(() => {
    const real = window.fetch;
    window.fetch = async (input, init) => {
      const path = new URL(
        String(typeof input === 'string' ? input : (input as Request).url),
        'http://x',
      ).pathname;
      if (path.endsWith('/roles/deployer')) return Response.json(role);
      if (path.endsWith('/memberships')) {
        return Response.json({
          memberships: [],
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

function Guardrail() {
  const [rules, setRules] = useState<Rule[]>([
    {
      subject: 'secrets',
      action: ['readValue'],
      inverted: true,
      conditions: { environment: 'prod' },
    },
  ]);
  const [view, setView] = useState('rules');
  return (
    <RulesEditor
      rules={rules}
      onChange={setRules}
      isEditable
      isForbidOnly
      environments={['dev', 'prod']}
      folderPaths={null}
      view={view}
      onView={setView}
      onJsonProblem={() => {}}
    />
  );
}

export default function RoleEditorStory() {
  useFakeServer();
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  const [view, setView] = useState<RoleView>('rules');
  return (
    <QueryClientProvider client={client}>
      <Example label="A custom role, editable">
        <Suspense fallback={<Spinner className="text-accent" />}>
          <RoleEditor
            scope="homelab"
            slug="deployer"
            environments={['dev', 'staging', 'prod']}
            folderPaths={null}
            mayEdit
            mayCreate
            view={view}
            onView={setView}
            crumbs={[]}
            onRenamed={async () => {}}
            onCreated={async () => {}}
          />
        </Suspense>
      </Example>
      <Example label="A guardrail's document: forbid only">
        <Guardrail />
      </Example>
    </QueryClientProvider>
  );
}
