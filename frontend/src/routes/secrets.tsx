import { createFileRoute } from '@tanstack/react-router';
import { requireSession } from '@/lib/guard';
import { landingRedirect } from '@/lib/project';

// Secrets belong to an environment of a project now. Anyone who kept the old
// address, or a link out of the CLI, lands in the project they were last in.
export const Route = createFileRoute('/secrets')({
  beforeLoad: async ({ context, location }) => {
    await requireSession(location.href);
    throw await landingRedirect(context.queryClient);
  },
});
