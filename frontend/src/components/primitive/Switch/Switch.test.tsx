// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Switch } from './Switch';

describe('Switch', () => {
  it('pairs the resting and checked thumb offsets with their right to left mirrors', () => {
    render(<Switch />);
    const thumb = screen.getByRole('switch').querySelector('[data-slot="switch-thumb"]');
    expect(thumb?.className).toContain('translate-x-0.5');
    expect(thumb?.className).toContain('rtl:-translate-x-0.5');
    expect(thumb?.className).toContain('data-checked:translate-x-[18px]');
    expect(thumb?.className).toContain('rtl:data-checked:-translate-x-[18px]');
  });
});
