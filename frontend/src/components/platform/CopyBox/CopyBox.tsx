import * as React from 'react';
import { CopyTextButton } from '@/components/primitive';
import { cn } from '@/lib/cn';

type CopyBoxProps = React.ComponentProps<'div'> & { label: React.ReactNode; value: string };

/** A value meant to be copied: monospace, selected in one click, with a copy button beside it. */
function CopyBox({ label, value, className, ...props }: CopyBoxProps) {
  return (
    <div data-slot="copy-box" className={cn('space-y-1', className)} {...props}>
      <div className="text-sm font-medium">{label}</div>
      <div className="flex items-start gap-2">
        <code
          dir="ltr"
          onClick={(e) => {
            const range = document.createRange();
            range.selectNodeContents(e.currentTarget);
            window.getSelection()?.removeAllRanges();
            window.getSelection()?.addRange(range);
          }}
          className="block min-w-0 flex-1 rounded-md border border-border bg-container px-3 py-2 font-mono text-[14px] break-all select-all"
        >
          {value}
        </code>
        <CopyTextButton value={value} size="md" />
      </div>
    </div>
  );
}

export { CopyBox };
export type { CopyBoxProps };
