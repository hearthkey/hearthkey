// @vitest-environment jsdom
/**
 * The router's `defaultErrorComponent`: the screen every route that defines
 * none of its own falls back to. Most of them define none, so without it an
 * API error anywhere raised the library's own unstyled "Something went
 * wrong!", outside the shell and in its hardcoded English. These three are one
 * page of each kind — an administration page, the project list, a page inside
 * a project — each with the read its own route makes refused.
 */
import { describe, expect, it } from 'vitest';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp } from '@/test/harness';

/** The library's own screen, which must never be what a person sees. */
function expectNoLibraryScreen() {
  expect(screen.queryByText('Something went wrong!')).not.toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /show error/i })).not.toBeInTheDocument();
}

/** The shell is still around the page: this is an error inside the app, not instead of it. */
const shell = () => screen.getByRole('navigation', { name: 'Sections' });

describe('the default error screen', () => {
  it("words an administration page's failure from the code", async () => {
    const api = fakeApi({ signedIn: true });
    api.fails('GET', '/api/v1/users', 503, 'unavailable');
    renderApp(api, '/admin/users');

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The server is temporarily unavailable ().',
    );
    expect(shell()).toBeInTheDocument();
    expectNoLibraryScreen();
  });

  it('offers a retry that runs the loaders again', async () => {
    const api = fakeApi({ signedIn: true });
    const heal = api.fails('GET', '/api/v1/projects', 403, 'permission_denied');
    renderApp(api, '/projects');

    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do that.');
    expect(shell()).toBeInTheDocument();
    expectNoLibraryScreen();
    // Nothing is offered but the retry: this failure is not about a missing thing.
    expect(screen.queryByRole('link', { name: 'Go back to the start' })).not.toBeInTheDocument();

    heal();
    await userEvent.setup().click(screen.getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('heading', { name: 'Projects', level: 1 })).toBeInTheDocument();
  });

  // A page inside a project shows the same screen. A project that is missing
  // or out of reach is not this screen at all but the project picker.
  it('adds the way home when the code says the thing is not there', async () => {
    const api = fakeApi({ signedIn: true });
    renderApp(api, '/access/roles/nonesuch?project=homelab');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('That role no longer exists.');
    expect(shell()).toBeInTheDocument();
    expectNoLibraryScreen();
    const panel = alert.closest('[data-slot="error-panel"]') as HTMLElement;
    expect(within(panel).getByRole('link', { name: 'Go back to the start' })).toHaveAttribute(
      'href',
      '/',
    );
  });

  it('takes the shape of the sign-in screens when nobody is signed in', async () => {
    const api = fakeApi({ setupRequired: false });
    api.fails('GET', '/api/v1/status', 503, 'unavailable');
    renderApp(api, '/login');

    expect(
      await screen.findByRole('heading', { name: 'This page did not load' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('The server is temporarily unavailable');
    // No shell: signed out there is none to be inside of.
    await waitFor(() =>
      expect(screen.queryByRole('navigation', { name: 'Sections' })).not.toBeInTheDocument(),
    );
    expectNoLibraryScreen();
  });
});
