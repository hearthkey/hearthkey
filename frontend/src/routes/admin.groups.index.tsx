import { createFileRoute } from '@tanstack/react-router';
import { useSuspenseQuery } from '@tanstack/react-query';
import { groupsQueryOptions } from '@/lib/api';
import { m } from '@/paraglide/messages';

/** Nothing is selected yet: the list pane (the parent layout) is the whole story here. */
export const Route = createFileRoute('/admin/groups/')({
  component: GroupsIndexPage,
});

function GroupsIndexPage() {
  const { data: groups } = useSuspenseQuery(groupsQueryOptions);
  return (
    <div className="flex min-h-60 items-center justify-center rounded-lg border border-dashed border-border p-8 text-center text-sm text-accent">
      {groups.length === 0 ? m.groups_empty() : m.groups_no_selection()}
    </div>
  );
}
