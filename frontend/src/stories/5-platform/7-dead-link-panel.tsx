import { Button } from '@/components/primitive';
import { DeadLinkPanel, Ember } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Dead link panel',
  description:
    'The one message an invitation or password-reset link shows once it stops working: never which of the three reasons, never whether the account exists. The caller supplies the button, usually a link back to sign in.',
};

export default function DeadLinkPanelStory() {
  return (
    <Example label="Used, replaced or expired" className="p-0">
      <div className="flex min-h-[24rem] flex-col bg-page">
        <header className="px-6 py-4">
          <span className="flex items-center gap-2 font-semibold tracking-tight">
            <Ember />
            Hearthkey
          </span>
        </header>
        <main className="mx-auto w-full max-w-5xl flex-1 px-6 pb-8">
          <DeadLinkPanel>
            <Button variant="outline" size="lg" isFullWidth>
              Go to sign in
            </Button>
          </DeadLinkPanel>
        </main>
      </div>
    </Example>
  );
}
