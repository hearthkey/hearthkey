import { createFileRoute } from '@tanstack/react-router';
import { requireSession } from '@/lib/guard';
import { landingRedirect } from '@/lib/project';

// The app opens in a project: the one last opened in this browser, else the
// only one there is, else the list.
export const Route = createFileRoute('/')({
  beforeLoad: async ({ context, location }) => {
    await requireSession(location.href);
    throw await landingRedirect(context.queryClient);
  },
});
