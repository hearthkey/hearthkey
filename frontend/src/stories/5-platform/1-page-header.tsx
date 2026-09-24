import { PlusIcon } from 'lucide-react';
import { Button, Input } from '@/components/primitive';
import { PageHeader } from '@/components/platform';
import { Example } from '../gallery/helpers';

export const story = {
  name: 'Page header',
  description:
    'What a page opens with: a title and a sentence or two, with room at the right. Under it comes the controls row, whose primary action sits at the top right of the table.',
};

export default function PageHeaderStory() {
  return (
    <Example label="Secrets" note="the summary, then the controls row.">
      <div className="space-y-5">
        <PageHeader
          title="Secrets"
          description="Every key holds one value, a comment and the history of the values before it. Group keys with slashes; identities are given prefixes to read, and the CLI turns a prefix into environment variables."
        />
        <div className="flex flex-wrap items-center gap-3">
          <Input isMono placeholder="Filter by prefix, e.g. jellyfin/" className="max-w-xs" />
          <span className="text-sm text-accent">2 keys</span>
          <Button variant="primary" className="ms-auto">
            <PlusIcon />
            New secret
          </Button>
        </div>
      </div>
    </Example>
  );
}
