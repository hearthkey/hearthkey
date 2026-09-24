import { useState } from 'react';
import { EnvTab, EnvTabs } from '@/components/platform';
import { Example, Stack } from '../gallery/helpers';

export const story = {
  name: 'Environment tabs',
  description:
    'One tab per environment, in the order the project gives them. Each tab is a link to that environment’s own address, so it opens in a new window and comes back with Back; in the application the router marks the current one data-status="active", and here isActive stands in for it. The strip scrolls rather than wraps, and an environment name is user data: it is shown as entered and isolated, so a name in Arabic keeps its own direction inside an English page.',
};

const environments = [
  { slug: 'dev', name: 'Development' },
  { slug: 'staging', name: 'Staging' },
  { slug: 'prod', name: 'Production' },
];

const many = [
  ...environments,
  { slug: 'qa', name: 'QA' },
  { slug: 'sandbox', name: 'Sandbox' },
  { slug: 'preview', name: 'Preview' },
  { slug: 'canary', name: 'Canary' },
  { slug: 'eu', name: 'بيئة الإنتاج' },
];

function Strip({ list }: { list: { slug: string; name: string }[] }) {
  const [current, setCurrent] = useState(list[2]!.slug);
  return (
    <EnvTabs>
      {list.map((env) => (
        <EnvTab
          key={env.slug}
          isActive={env.slug === current}
          render={
            <a
              href={`#/platform/env-tabs`}
              onClick={(e) => {
                e.preventDefault();
                setCurrent(env.slug);
              }}
            />
          }
        >
          <bdi>{env.name}</bdi>
        </EnvTab>
      ))}
    </EnvTabs>
  );
}

export default function EnvTabsStory() {
  return (
    <Stack>
      <Example label="A project's three environments" note="the third one is the page you are on.">
        <Strip list={environments} />
      </Example>
      <Example label="More than fit" note="the strip scrolls; nothing reflows the row it sits in.">
        <Strip list={many} />
      </Example>
    </Stack>
  );
}
