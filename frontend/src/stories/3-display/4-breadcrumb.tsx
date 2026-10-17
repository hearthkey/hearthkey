import { Fragment, useState } from 'react';
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/primitive';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Breadcrumb',
  description:
    'The path in the top bar. A link is a button (or, with render, a router Link); the last item is the page. The secrets page turns its prefix filter into these.',
};

export default function BreadcrumbStory() {
  const [prefix, setPrefix] = useState('jellyfin/media/');
  const segments = prefix.split('/').filter(Boolean);
  return (
    <>
      <Example label="A path with clickable steps" note="click a step to cut the prefix there.">
        <Breadcrumb>
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbLink onClick={() => setPrefix('')}>Secrets</BreadcrumbLink>
            </BreadcrumbItem>
            {segments.map((seg, i) => (
              <Fragment key={i}>
                <BreadcrumbSeparator />
                <BreadcrumbItem>
                  {i === segments.length - 1 ? (
                    <BreadcrumbPage>{seg}/</BreadcrumbPage>
                  ) : (
                    <BreadcrumbLink
                      onClick={() => setPrefix(segments.slice(0, i + 1).join('/') + '/')}
                    >
                      {seg}/
                    </BreadcrumbLink>
                  )}
                </BreadcrumbItem>
              </Fragment>
            ))}
          </BreadcrumbList>
        </Breadcrumb>
        <p className="mt-3 font-mono text-xs text-accent">prefix = {JSON.stringify(prefix)}</p>
      </Example>
      <Example label="A single page">
        <Breadcrumb>
          <BreadcrumbList>
            <BreadcrumbItem>
              <BreadcrumbPage>Identities</BreadcrumbPage>
            </BreadcrumbItem>
          </BreadcrumbList>
        </Breadcrumb>
      </Example>
    </>
  );
}
