import { useState } from 'react';
import { RuleCard } from '@/components/platform';
import type { Rule } from '@/lib/can';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Rule card',
  description:
    'One rule of a permission document. A forbid rule is told apart by a dashed double border, a crossed-out circle on the chosen segment and the line underneath, so it never depends on the colour alone. A path glob lists the folders it matches as it is typed. A subject Hearthkey does not know is shown exactly as it was written and never edited.',
};

const environments = ['dev', 'staging', 'prod'];
const folderPaths = ['/', '/jellyfin', '/jellyfin/db', '/jellyfin/plugins', '/billing'];

const initial: Rule[] = [
  {
    subject: 'secrets',
    action: ['describeSecret', 'readValue'],
    conditions: {
      environment: { $in: ['dev', 'staging'] },
      secretPath: { $glob: '/jellyfin/**' },
    },
  },
  { subject: 'secrets', inverted: true, action: ['readValue'] },
  { subject: 'member', action: ['read', 'grant-privileges'] },
];

const unknown: Rule = {
  subject: 'certificate-authorities',
  action: ['read', 'sign'],
  conditions: { caId: 'ca-1' },
};

export default function RuleCardStory() {
  const [rules, setRules] = useState(initial);
  const replace = (index: number, rule: Rule) =>
    setRules((all) => all.map((r, i) => (i === index ? rule : r)));

  return (
    <>
      <Example label="Editable" note="The three cards the mockup draws, live.">
        <ul className="flex flex-col gap-3">
          {rules.map((rule, index) => (
            <RuleCard
              key={index}
              rule={rule}
              index={index}
              environments={environments}
              folderPaths={folderPaths}
              onChange={(next) => replace(index, next)}
              onRemove={() => setRules((all) => all.filter((_, i) => i !== index))}
            />
          ))}
        </ul>
      </Example>
      <Example label="Read-only" note="A built-in role opens in the same card, not editable.">
        <ul className="flex flex-col gap-3">
          <RuleCard
            rule={initial[0]}
            index={0}
            environments={environments}
            folderPaths={folderPaths}
            isReadOnly
          />
        </ul>
      </Example>
      <Example
        label="From somewhere else"
        note="An unknown subject, and a rule the server refused."
      >
        <ul className="flex flex-col gap-3">
          <RuleCard rule={unknown} index={0} environments={environments} />
          <RuleCard
            rule={{ subject: 'secrets', action: ['readValue'] }}
            index={1}
            environments={environments}
            error="Rule 2 is not valid (unknown_operator)."
          />
        </ul>
      </Example>
    </>
  );
}
