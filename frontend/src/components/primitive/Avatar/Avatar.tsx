import * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/cn'

const avatarVariants = cva(
  'inline-flex shrink-0 items-center justify-center rounded-full bg-primary font-semibold text-primary-foreground select-none',
  {
    variants: { size: { sm: 'size-6 text-[10px]', md: 'size-8 text-xs', lg: 'size-10 text-sm' } },
    defaultVariants: { size: 'md' },
  },
)

/** Up to two initials from a name or email. */
function initialsOf(name: string): string {
  return (
    name
      .split(/[\s@._-]+/)
      .filter(Boolean)
      .slice(0, 2)
      .map((p) => p[0]!.toUpperCase())
      .join('') || '?'
  )
}

type AvatarProps = Omit<React.ComponentProps<'span'>, 'ref'> &
  VariantProps<typeof avatarVariants> & {
    name: string
    /** `photoUrl` from a `User` or `PersonRef`; initials draw when it is null or absent. */
    photoUrl?: string | null
  }

/** A person's photo when they have one, else their initials. The name is
 * always shown as text beside an avatar, so the image itself stays decorative. */
function Avatar({ name, photoUrl, size, className, ...props }: AvatarProps) {
  if (photoUrl) {
    return (
      <img
        src={photoUrl}
        alt=""
        data-slot="avatar"
        aria-hidden="true"
        className={cn(avatarVariants({ size }), 'object-cover', className)}
        {...props}
      />
    )
  }
  return (
    <span
      data-slot="avatar"
      aria-hidden="true"
      className={cn(avatarVariants({ size }), className)}
      {...props}
    >
      {initialsOf(name)}
    </span>
  )
}

export { Avatar, type AvatarProps, avatarVariants, initialsOf }
