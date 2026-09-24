import type { LucideIcon, LucideProps } from 'lucide-react';
import { cn } from '@/lib/cn';

type IconProps = LucideProps & {
  /** The lucide drawing to render, passed as the component itself. */
  icon: LucideIcon;
  /**
   * `true` for an icon that means forward, back, next, expand or "leads to":
   * it is mirrored in a right-to-left document, because its meaning is a
   * direction. An icon that depicts an object — a key, a lock, a copy sheet,
   * a log-out door — keeps its drawing and takes no `mirrors`.
   */
  mirrors?: boolean;
};

/**
 * An icon, with the one question that has no logical CSS answer attached to
 * it: does this drawing point somewhere? Transforms have no logical form, so
 * mirroring is an explicit `rtl:` variant rather than something direction
 * does by itself.
 */
function Icon({ icon: Drawing, mirrors, className, ...props }: IconProps) {
  return (
    <Drawing
      data-slot="icon"
      data-mirrors={mirrors ? '' : undefined}
      className={cn(mirrors && 'rtl:-scale-x-100', className)}
      {...props}
    />
  );
}

export { Icon };
export type { IconProps };
