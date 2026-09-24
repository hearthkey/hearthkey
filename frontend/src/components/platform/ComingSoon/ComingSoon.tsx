import { PageHeader } from '../PageHeader';
import { m } from '@/paraglide/messages';

/**
 * A page the navigation already reaches and nothing has built yet. Each one is
 * removed by the task that builds its page; nothing else should use it.
 */
export function ComingSoon({ title }: { title: string }) {
  return (
    <section className="space-y-4">
      <PageHeader title={title} description={m.common_coming_soon()} />
    </section>
  );
}
