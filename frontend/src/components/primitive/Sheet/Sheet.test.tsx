// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Sheet, SheetContent, SheetHeader, SheetTitle } from './Sheet';
import type { SheetContentProps } from './Sheet';

/** Renders an open sheet and hands back its panel. */
function panel(side?: SheetContentProps['side']) {
  render(
    <Sheet open>
      <SheetContent side={side}>
        <SheetHeader>
          <SheetTitle>Panel</SheetTitle>
        </SheetHeader>
      </SheetContent>
    </Sheet>,
  );
  return screen.getByRole('dialog');
}

describe('Sheet', () => {
  it('comes from the end edge by default, whichever edge that is', () => {
    const content = panel();
    expect(content.className).toContain('end-0');
    expect(content.className).toContain('border-s');
    expect(content.className).not.toContain('start-0');
  });

  it('comes from the start edge when asked', () => {
    const content = panel('start');
    expect(content.className).toContain('start-0');
    expect(content.className).toContain('border-e');
    expect(content.className).not.toContain('end-0');
  });

  it('pairs each enter offset with its right to left mirror', () => {
    const content = panel();
    expect(content.className).toContain('data-starting-style:translate-x-8');
    expect(content.className).toContain('rtl:data-starting-style:-translate-x-8');
  });
});
