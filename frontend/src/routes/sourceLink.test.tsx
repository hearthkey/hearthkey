// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import { fakeApi, renderApp } from '@/test/harness';

const source = 'https://github.com/hearthkey/hearthkey';

// The AGPL asks a modified copy to offer its source to the people using it,
// signed in or not, so every page carries the link.
describe('source link', () => {
  it('is under the signed-out pages', async () => {
    renderApp(fakeApi(), '/login');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(screen.getByRole('link', { name: 'Source code' })).toHaveAttribute('href', source);
  });

  it('is beside the server version once signed in', async () => {
    renderApp(fakeApi({ signedIn: true }), '/');
    const link = await screen.findByRole('link', { name: 'Source code' });
    expect(link).toHaveAttribute('href', source);
    expect(link).toHaveAttribute('target', '_blank');
  });
});
