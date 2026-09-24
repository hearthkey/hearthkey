import { Example } from '../gallery/helpers';

export const story = {
  name: 'Type',
  description:
    'Inter for everything a person reads, the system monospace for keys and values. These are the sizes the pages and the library use.',
};

export default function TypeStory() {
  return (
    <>
      <Example label="Headings and body">
        <div className="space-y-3">
          <h1 className="text-2xl font-semibold tracking-tight">
            Set up Hearthkey (2xl, auth screens)
          </h1>
          <h1 className="text-xl font-semibold tracking-tight">Secrets (xl, page header)</h1>
          <h2 className="text-lg font-semibold tracking-tight">
            Delete app/API_KEY? (lg, dialog title)
          </h2>
          <p className="max-w-3xl text-[15px] leading-relaxed text-accent">
            15px relaxed accent is the page summary and every description: a sentence or two, never
            a paragraph.
          </p>
          <p className="text-sm">14px is controls, labels and table text in the sheet.</p>
          <p className="text-xs text-accent">
            12px accent is a hint under a field or a column heading.
          </p>
        </div>
      </Example>
      <Example label="Monospace" note="keys, values, ids and env blocks.">
        <div className="space-y-2 font-mono text-[14px]">
          <p>
            <span className="text-muted">jellyfin/</span>
            <span className="font-medium">DB_PASSWORD</span>
          </p>
          <p>97264f6c-8c1b-4324-8444-9a7d295dfe2d</p>
          <p className="rounded-md border border-border bg-container px-3 py-2 break-all">
            HEARTHKEY_CLIENT_SECRET=33lbD3OygpKyneH2IV9JI-XRpaN08XlZ9RJ8fC5WKJc
          </p>
        </div>
      </Example>
    </>
  );
}
