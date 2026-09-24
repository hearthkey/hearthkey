import * as React from 'react';
import { cn } from '@/lib/cn';

/** Splits a key into its path and its last segment: jellyfin/DB_PASSWORD → ["jellyfin/", "DB_PASSWORD"]. */
function splitKey(key: string): [string, string] {
  const i = key.lastIndexOf('/');
  return i < 0 ? ['', key] : [key.slice(0, i + 1), key.slice(i + 1)];
}

type KeyNameProps = React.ComponentProps<'span'> & { name: string };

/**
 * A secret key with its path in muted type and its last segment in full weight.
 * A key is data: it reads left to right whatever the page around it does.
 */
function KeyName({ name, className, ...props }: KeyNameProps) {
  const [path, last] = splitKey(name);
  return (
    <span
      data-slot="key-name"
      dir="ltr"
      className={cn('font-mono text-[14px] break-all', className)}
      {...props}
    >
      {path ? <span className="text-muted">{path}</span> : null}
      <span className="font-medium">{last}</span>
    </span>
  );
}

export { KeyName, splitKey };
export type { KeyNameProps };
