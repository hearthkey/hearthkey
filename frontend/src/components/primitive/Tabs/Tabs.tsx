import { Tabs as TabsPrimitive } from '@base-ui/react/tabs';
import { cn } from '@/lib/cn';

/** Related panels on one page, one visible at a time. */
function Tabs({ className, ...props }: TabsPrimitive.Root.Props) {
  return <TabsPrimitive.Root data-slot="tabs" className={cn('w-full', className)} {...props} />;
}

function TabsList({ className, children, ...props }: TabsPrimitive.List.Props) {
  return (
    <TabsPrimitive.List
      data-slot="tabs-list"
      // The indicator is positioned inside the list, so the list carries it
      // rather than every caller remembering to.
      className={cn('relative flex items-center gap-1 border-b border-border', className)}
      {...props}
    >
      {children}
      <TabsPrimitive.Indicator
        data-slot="tabs-indicator"
        className={cn(
          'absolute bottom-0 start-0 h-px w-(--active-tab-width) translate-x-(--active-tab-left) bg-primary',
          'transition-[translate,width] duration-150 ease-out rtl:-translate-x-(--active-tab-left)',
        )}
      />
    </TabsPrimitive.List>
  );
}

/** One tab. `count` is the number beside its name, as the tab strips draw it. */
function TabsTab({
  className,
  children,
  count,
  ...props
}: TabsPrimitive.Tab.Props & { count?: number }) {
  return (
    <TabsPrimitive.Tab
      data-slot="tabs-tab"
      className={cn(
        'inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-t-md border-0 bg-transparent px-3 text-sm font-medium whitespace-nowrap text-accent select-none',
        'outline-0 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 data-active:text-foreground',
        'data-disabled:pointer-events-none data-disabled:opacity-50',
        className,
      )}
      {...props}
    >
      {children}
      {count === undefined ? null : (
        <span data-slot="tabs-count" className="text-xs text-muted tabular-nums">
          {count}
        </span>
      )}
    </TabsPrimitive.Tab>
  );
}

function TabsPanel({ className, ...props }: TabsPrimitive.Panel.Props) {
  return (
    <TabsPrimitive.Panel
      data-slot="tabs-panel"
      className={cn('pt-4 outline-0', className)}
      {...props}
    />
  );
}

export { Tabs, TabsList, TabsPanel, TabsTab };
