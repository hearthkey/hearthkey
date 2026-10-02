import { useState } from 'react';
import { EffectiveAccess } from '@/components/platform';
import type { MatchedRule, PermissionCheck, Role, Rule } from '@/lib/api';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Effective access',
  description:
    "The permissions:check call as a question and an answer, naming where each rule comes from: directly, through a group, through the project's organization (alone or with one of its groups), or one of the organization's forbid-only guardrails. In the first, Viewer allows reading everywhere, the Jellyfin operator's third rule forbids reading a *_ROOT_* name, and forbid wins. In the second, the project belongs to Acme: Viewer comes through Acme's group platform and Acme's prod-human-only guardrail forbids the read.",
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

const denied: PermissionCheck = {
  allowed: false,
  reason: 'forbidden',
  matched: [held[0], held[3]],
};

/** The same principal in a project Acme owns. */
const inAcme: MatchedRule[] = [
  { ...held[0], via: 'organization:acme group:platform' },
  { ...held[1], via: 'organization:acme' },
];

const guarded: PermissionCheck = {
  allowed: false,
  reason: 'forbidden',
  matched: [
    inAcme[0],
    {
      effect: 'forbid',
      source: 'guardrail',
      slug: 'prod-human-only',
      via: 'guardrail:acme/prod-human-only',
      ruleIndex: 0,
      rule: {
        subject: 'secrets',
        inverted: true,
        action: ['readValue'],
        conditions: { environment: 'prod' },
      },
    },
  ],
};

export default function EffectiveAccessStory() {
  return (
    <>
      <Checked label="Sam Whitfield, in Homelab" rules={held} result={denied} />
      <Checked label="Sam Whitfield, in an Acme project" rules={inAcme} result={guarded} />
    </>
  );
}

function Checked({
  label,
  rules,
  result,
}: {
  label: string;
  rules: MatchedRule[];
  result: PermissionCheck;
}) {
  const [answer, setAnswer] = useState<PermissionCheck | null>(null);
  const [pending, setPending] = useState(false);
  return (
    <Example label={label} note="type an address and press Check">
      <div className="max-w-lg">
        <EffectiveAccess
          environments={[
            { slug: 'dev', name: 'Development' },
            { slug: 'staging', name: 'Staging' },
            { slug: 'prod', name: 'Production' },
          ]}
          roles={roles}
          rules={rules}
          counts={{ roles: 2, privileges: 1 }}
          isPending={pending}
          answer={answer}
          onCheck={() => {
            setPending(true);
            setAnswer(null);
            setTimeout(() => {
              setPending(false);
              setAnswer(result);
            }, 400);
          }}
        />
      </div>
    </Example>
  );
}
