import * as React from 'react';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import { cn } from '@/lib/cn';

const avatarVariants = cva(
  'inline-flex shrink-0 items-center justify-center bg-primary font-semibold text-primary-foreground select-none',
  {
    variants: {
      size: { sm: 'size-6 text-[10px]', md: 'size-8 text-xs', lg: 'size-10 text-sm' },
      /** `square` is a machine identity's mark, told apart from a person's `circle` at a glance. */
      shape: { circle: 'rounded-full', square: 'rounded-md' },
    },
    defaultVariants: { size: 'md', shape: 'circle' },
  },
);

/** Up to two initials from a name or email. */
function initialsOf(name: string): string {
  return (
    name
      .split(/[\s@._-]+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]!.toUpperCase())
      .join('') || '?'
  );
}

type AvatarProps = Omit<React.ComponentProps<'span'>, 'ref'> &
  VariantProps<typeof avatarVariants> & {
    name: string;
    /** `photoUrl` from a `User` or `PersonRef`; initials draw when it is null or absent. */
    photoUrl?: string | null;
  };

/**
 * A person's photo when they have one, else their initials — or `children` (a
 * small icon) in their place, for a shape other than a person. The name is
 * always shown as text beside an avatar, so the image itself stays decorative.
 *
 * A photo that fails to load (the person removed it between this page and the
 * one that named the URL, so `GET /users/{id}/photo` answers 404) falls back
 * to the initials rather than leaving a broken image. The URL carries the
 * photo's hash, so a new photo is a new URL and shows itself again.
 */
function Avatar({ name, photoUrl, size, shape, className, children, ...props }: AvatarProps) {
  const [brokenUrl, setBrokenUrl] = React.useState<string | null>(null);
  if (photoUrl && photoUrl !== brokenUrl) {
    return (
      <img
        src={photoUrl}
        alt=""
        data-slot="avatar"
        aria-hidden="true"
        onError={() => setBrokenUrl(photoUrl)}
        className={cn(avatarVariants({ size, shape }), 'object-cover', className)}
        {...props}
      />
    );
  }
  return (
    <span
      data-slot="avatar"
      aria-hidden="true"
      className={cn(avatarVariants({ size, shape }), className)}
      {...props}
    >
      {children ?? initialsOf(name)}
    </span>
  );
}

export { Avatar, avatarVariants, initialsOf };
export type { AvatarProps };
