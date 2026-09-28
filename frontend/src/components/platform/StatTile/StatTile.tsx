import { mergeProps } from '@base-ui/react/merge-props';
import { useRender } from '@base-ui/react/use-render';
import { cva } from 'class-variance-authority';
import type { VariantProps } from 'class-variance-authority';
import type { ReactNode } from 'react';
import { cn } from '@/lib/cn';

const statTileVariants = cva('flex flex-col gap-1 rounded-lg border bg-container p-4', {
  variants: {
    tone: {
      default: 'border-border',
      warning: 'border-warning/40',
    },
    isLink: {
      true: 'transition-colors hover:border-foreground/20 hover:bg-container-hover',
    },
  },
  defaultVariants: { tone: 'default' },
});

type StatTileProps = Omit<useRender.ComponentProps<'div'>, 'children'> &
  Pick<VariantProps<typeof statTileVariants>, 'tone'> & {
    label: ReactNode;
    value: ReactNode;
    /** A line under the figure: what it is made of, or what to do about it. */
    detail?: ReactNode;
    icon?: ReactNode;
  };

/**
 * One figure on the home page: a label, the number, and a line about it.
 * `render={<Link to="…" />}` makes the whole tile that link. The warning tone
 * is a border and a colour, so the detail line must still say what is wrong.
 */
function StatTile({
  label,
  value,
  detail,
  icon,
  tone,
  render,
  className,
  ref,
  ...props
}: StatTileProps) {
  return useRender({
    defaultTagName: 'div',
    render,
    ref,
    props: {
      'data-slot': 'stat-tile',
      ...mergeProps<'div'>(props, {
        className: cn(statTileVariants({ tone, isLink: render !== undefined }), className),
        children: (
          <>
            <span className="flex items-center gap-2 text-sm text-accent [&_svg]:size-4 [&_svg]:shrink-0">
              {icon}
              <span className="truncate">{label}</span>
            </span>
            <span
              className={cn(
                'text-2xl font-semibold tracking-tight tabular-nums',
                tone === 'warning' && 'text-warning',
              )}
            >
              {value}
            </span>
            {detail ? <span className="text-xs text-accent">{detail}</span> : null}
          </>
        ),
      }),
    },
  });
}

export { StatTile, statTileVariants };
export type { StatTileProps };
