import { useMemo, useState } from 'react'
import { Link, Outlet, createFileRoute, useNavigate } from '@tanstack/react-router'
import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { PlusIcon } from 'lucide-react'
import { Button, FieldError, Spinner } from '@/components/primitive'
import { GroupFormDialog } from '@/components/platform'
import { createGroup, describeError, groupsQueryOptions, type Group } from '@/lib/api'
import { requireInstanceAdmin } from '@/lib/guard'
import { useLeadingCrumb } from '@/lib/header'
import { m } from '@/paraglide/messages'

/**
 * The two-pane shell (M4.3): a list of groups with their member counts at the
 * left, and the selected group's page as the outlet. Managing groups is a
 * flat instance-admin permission (D10) with nothing finer to hide with
 * `can()`, so the route guard is the whole story.
 */
export const Route = createFileRoute('/admin/groups')({
  beforeLoad: ({ location }) => requireInstanceAdmin(location.href),
  loader: ({ context }) => context.queryClient.ensureQueryData(groupsQueryOptions),
  pendingComponent: () => <Spinner className="text-accent" />,
  errorComponent: ({ error }) => <FieldError>{describeError(error)}</FieldError>,
  component: AdminGroupsLayout,
})

function AdminGroupsLayout() {
  const { data: groups } = useSuspenseQuery(groupsQueryOptions)
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [creating, setCreating] = useState(false)
  // Bumped each time "New" opens, so the dialog remounts with blank fields
  // rather than keeping what was last typed or last created.
  const [session, setSession] = useState(0)

  useLeadingCrumb(useMemo(() => ({ label: m.groups_title() }), []))

  const create = useMutation({
    mutationFn: createGroup,
    onSuccess: async (group: Group) => {
      setCreating(false)
      await queryClient.invalidateQueries({ queryKey: ['groups'] })
      void navigate({ to: '/admin/groups/$slug', params: { slug: group.slug } })
    },
  })

  return (
    <div className="flex flex-col gap-4 lg:flex-row lg:items-start">
      <aside className="w-full shrink-0 rounded-lg border border-border bg-container lg:w-64">
        <div className="flex items-center gap-2 border-b border-border px-3 py-2.5">
          <h1 className="flex-1 text-sm font-semibold">{m.groups_title()}</h1>
          <Button
            size="sm"
            onClick={() => {
              setSession((n) => n + 1)
              setCreating(true)
            }}
          >
            <PlusIcon />
            {m.groups_new()}
          </Button>
        </div>
        {groups.length === 0 ? (
          <p className="px-3 py-4 text-sm text-accent">{m.groups_empty()}</p>
        ) : (
          <nav aria-label={m.groups_title()} className="p-1.5">
            {groups.map((g) => (
              <Link
                key={g.id}
                to="/admin/groups/$slug"
                params={{ slug: g.slug }}
                className="flex items-center gap-2 rounded-md px-2.5 py-1.5 text-sm text-foreground hover:bg-foreground/5 data-[status=active]:bg-foreground/10 data-[status=active]:font-medium"
              >
                <bdi className="min-w-0 flex-1 truncate">{g.name}</bdi>
                <span className="text-xs text-accent">{g.memberCount}</span>
              </Link>
            ))}
          </nav>
        )}
      </aside>
      <div className="min-w-0 flex-1">
        <Outlet />
      </div>
      <GroupFormDialog
        key={session}
        isOpen={creating}
        onOpenChange={setCreating}
        isPending={create.isPending}
        error={create.error}
        onSubmit={(values) => create.mutate(values)}
      />
    </div>
  )
}
