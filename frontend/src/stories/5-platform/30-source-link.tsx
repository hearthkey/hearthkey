import { SourceLink } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Source link',
  description:
    'The link to the source code at the foot of every page, which the AGPL asks a modified copy to offer its users. It takes the colour and size of the text around it and opens the repository in a new tab.',
};

export default function SourceLinkStory() {
  return (
    <>
      <Example label="In the navigation" note="Beside the server version, as the shell draws it.">
        <div className="flex w-56 items-center justify-between gap-3 border-t border-border bg-container px-4 py-3 text-xs text-accent">
          <span className="inline-flex items-center gap-2">
            <span className="inline-block size-1.5 rounded-full bg-success" />
            server v0.1.0
          </span>
          <SourceLink />
        </div>
      </Example>
      <Example label="Signed out" note="Under the sign-in, setup and single-use link pages.">
        <div className="text-xs text-accent">
          <SourceLink />
        </div>
      </Example>
    </>
  );
}
