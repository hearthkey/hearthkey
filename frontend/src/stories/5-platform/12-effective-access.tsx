import { useState } from 'react';
import { EffectiveAccess } from '@/components/platform';
import type { MatchedRule, PermissionAnswer, ProjectRole } from '@/lib/api';
import type { Rule } from '@/lib/can';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Effective access',
  description:
    "The permissions:check call as a question and an answer. This is D09's own example: Viewer allows reading everywhere, the Jellyfin operator's third rule forbids reading a *_ROOT_* name, and forbid wins.",
};

const viewerRules: Rule[] = [{ subject: 'secrets', action: ['describeSecret', 'readValue'] }];

const operatorRules: Rule[] = [
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue'],
    conditions: { environment: { $in: ['dev', 'staging'] }, secretPath: { $glob: '/jellyfin/**' } },
  },
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue', 'create', 'edit'],
    conditions: { environment: 'dev' },
  },
  {
    subject: 'secrets',
    inverted: true,
    action: ['readValue'],
    conditions: { secretName: { $glob: '*_ROOT_*' } },
  },
  { subject: 'secret-folders', action: ['read', 'create'] },
];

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
  projectRole({ slug: 'viewer', name: 'Viewer', permissions: viewerRules }),
  projectRole({
    slug: 'jellyfin-operator',
    name: 'Jellyfin operator',
    builtIn: false,
    permissions: operatorRules,
  }),
];

const held: MatchedRule[] = [
  ...viewerRules.map((rule, ruleIndex) => ({
    effect: 'allow' as const,
    source: 'role' as const,
    slug: 'viewer',
    via: 'group:platform',
    ruleIndex,
    rule,
  })),
  ...operatorRules.map((rule, ruleIndex) => ({
    effect: rule.inverted ? ('forbid' as const) : ('allow' as const),
    source: 'role' as const,
    slug: 'jellyfin-operator',
    via: 'direct',
    ruleIndex,
    rule,
  })),
  {
    effect: 'allow' as const,
    source: 'privilege' as const,
    slug: 'shared-tz',
    via: 'direct',
    ruleIndex: 0,
    rule: {
      subject: 'secrets',
      action: ['describeSecret', 'readValue'],
      conditions: { secretPath: '/shared', secretName: 'TZ' },
    },
  },
];

const denied: PermissionAnswer = {
  allowed: false,
  reason: 'forbidden',
  matched: [held[0], held[3]],
};

export default function EffectiveAccessStory() {
  const [answer, setAnswer] = useState<PermissionAnswer | null>(null);
  const [pending, setPending] = useState(false);
  return (
    <Example label="Sam Whitfield, in Homelab" note="type an address and press Check">
      <div className="max-w-lg">
        <EffectiveAccess
          environments={[
            { slug: 'dev', name: 'Development' },
            { slug: 'staging', name: 'Staging' },
            { slug: 'prod', name: 'Production' },
          ]}
          roles={roles}
          rules={held}
          counts={{ roles: 2, privileges: 1 }}
          isPending={pending}
          answer={answer}
          onCheck={() => {
            setPending(true);
            setAnswer(null);
            setTimeout(() => {
              setPending(false);
              setAnswer(denied);
            }, 400);
          }}
        />
      </div>
    </Example>
  );
}
