import { Example } from '../gallery/helpers';

export const story = {
  name: 'Colors',
  description:
    'The semantic tokens from styles.css, as components use them. They follow the colour scheme, so switch the OS theme to see the other half.',
};

const surfaces = [
  ['page', 'bg-page'],
  ['background', 'bg-background'],
  ['container', 'bg-container'],
  ['container-hover', 'bg-container-hover'],
  ['popover', 'bg-popover'],
  ['border', 'bg-border'],
] as const;

const text = [
  ['foreground', 'text-foreground'],
  ['label', 'text-label'],
  ['accent', 'text-accent'],
  ['muted', 'text-muted'],
] as const;

const signals = [
  ['primary', 'bg-primary text-primary-foreground'],
  ['primary-hover', 'bg-primary-hover text-primary-foreground'],
  ['danger', 'bg-danger text-background'],
  ['success', 'bg-success text-background'],
  ['warning', 'bg-warning text-background'],
  ['info', 'bg-info text-background'],
  ['ring', 'bg-ring text-background'],
] as const;

export default function ColorsStory() {
  return (
    <>
      <Example
        label="Surfaces"
        note="page sits under everything; container is a card or a table; popover floats."
      >
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          {surfaces.map(([name, cls]) => (
            <div key={name} className={`h-16 rounded-md border border-border p-2 text-xs ${cls}`}>
              {name}
            </div>
          ))}
        </div>
      </Example>
      <Example label="Text" note="four steps from the foreground down to a placeholder.">
        <div className="space-y-1">
          {text.map(([name, cls]) => (
            <p key={name} className={`text-[15px] ${cls}`}>
              {name}: the quick brown fox jumps over the lazy dog
            </p>
          ))}
        </div>
      </Example>
      <Example
        label="Signals"
        note="primary is the ember; the four states colour badges, notices and rings."
      >
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
          {signals.map(([name, cls]) => (
            <div key={name} className={`h-12 rounded-md p-2 text-xs ${cls}`}>
              {name}
            </div>
          ))}
        </div>
      </Example>
    </>
  );
}
