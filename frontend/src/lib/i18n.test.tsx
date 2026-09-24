// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/react';
import { Rich } from './i18n';

const code = { code: (s: string) => <code>{s}</code> };

describe('Rich', () => {
  it('renders a sentence with no tags unchanged', () => {
    const { container } = render(<Rich text="Nothing to mark up." tags={code} />);
    expect(container.textContent).toBe('Nothing to mark up.');
    expect(container.querySelector('code')).toBeNull();
  });

  it('hands the span between a tag pair to its renderer', () => {
    const { container } = render(
      <Rich text="as in <code>jellyfin/DB</code>; and on." tags={code} />,
    );
    expect(container.textContent).toBe('as in jellyfin/DB; and on.');
    expect(container.querySelector('code')?.textContent).toBe('jellyfin/DB');
  });

  it('isolates each tag span with bdi, so data keeps its own direction', () => {
    const { container } = render(<Rich text="in <code>a/b</code>." tags={code} />);
    const bdi = container.querySelector('bdi');
    expect(bdi).not.toBeNull();
    expect(bdi?.querySelector('code')?.textContent).toBe('a/b');
  });

  it('renders several pairs, in order', () => {
    const tags = { a: (s: string) => <b>{s}</b>, c: (s: string) => <i>{s}</i> };
    const { container } = render(<Rich text="one <a>two</a> three <c>four</c> five" tags={tags} />);
    expect(container.textContent).toBe('one two three four five');
    expect(container.querySelector('b')?.textContent).toBe('two');
    expect(container.querySelector('i')?.textContent).toBe('four');
  });

  it('leaves an unknown tag as text rather than dropping the words', () => {
    const { container } = render(<Rich text="keep <em>this</em> visible" tags={code} />);
    expect(container.textContent).toBe('keep <em>this</em> visible');
  });

  it('ignores an unclosed or mismatched tag', () => {
    const { container } = render(<Rich text="a <code>b</em> c" tags={code} />);
    expect(container.textContent).toBe('a <code>b</em> c');
    expect(container.querySelector('code')).toBeNull();
  });

  it('renders an empty span', () => {
    const { container } = render(<Rich text="before <code></code> after" tags={code} />);
    expect(container.textContent).toBe('before  after');
    expect(container.querySelector('code')?.textContent).toBe('');
  });
});
