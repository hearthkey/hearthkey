import type * as React from 'react';
import { cn } from '@/lib/cn';
import { m } from '@/paraglide/messages';

/**
 * Where this build's source code is published. The AGPL asks anyone who runs a
 * modified Hearthkey for other people to offer those people its source
 * (section 13), so a fork serving its own changes points this at its own
 * repository.
 */
const SOURCE_URL = 'https://github.com/hearthkey/hearthkey';

type SourceLinkProps = Omit<React.ComponentProps<'a'>, 'href' | 'children'>;

/**
 * The link to the source code, at the foot of every page: beside the server
 * version in the navigation, and under the signed-out pages. It opens in a new
 * tab, so nothing typed on the page is lost.
 */
function SourceLink({ className, ...props }: SourceLinkProps) {
  return (
    <a
      data-slot="source-link"
      href={SOURCE_URL}
      target="_blank"
      rel="noreferrer"
      className={cn(
        'rounded-sm underline-offset-2 outline-0 hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring/50',
        className,
      )}
      {...props}
    >
      {m.source_link()}
    </a>
  );
}

export { SOURCE_URL, SourceLink };
export type { SourceLinkProps };
