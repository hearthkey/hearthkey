import { createFileRoute } from '@tanstack/react-router';
import { requireSession } from '@/lib/guard';
import { landingRedirect } from '@/lib/project';

// Secrets belong to a project. Anyone who kept the old address, or a link out
// of the CLI, lands on the secrets of the project they were last in.
export const Route = createFileRoute('/secrets')({
  beforeLoad: async ({ context, location }) => {
    await requireSession(location.href);
    throw await landingRedirect(context.queryClient);
  },
});
