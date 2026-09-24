// @vitest-environment jsdom
import { afterEach, describe, expect, it } from 'vitest';
import { screen, waitFor } from '@testing-library/react';
import { defaultProjects, fakeApi, renderApp, secretsPath } from '@/test/harness';

afterEach(() => localStorage.clear());

describe('route guard', () => {
  it('sends a signed-out visitor to sign in and remembers where they were going', async () => {
    const api = fakeApi();
    const app = renderApp(api, secretsPath());
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(app.location().pathname).toBe('/login');
    expect(app.location().search).toEqual({ redirect: secretsPath() });
    // One question to the server about the session, and nothing about secrets.
    expect(api.find('GET', '/api/v1/auth/me')).toHaveLength(1);
    expect(api.find('GET', '/api/v1/projects/homelab/environments/dev/secrets')).toHaveLength(0);
  });

  it('lets a session the cookie carries straight through', async () => {
    const api = fakeApi({ signedIn: true });
    api.secrets.push({
      key: 'DB_PASSWORD',
      comment: 'db',
      versions: ['x'],
      updatedAt: '2026-09-12T09:00:00.000Z',
    });
    const app = renderApp(api, secretsPath());
    await screen.findByText('DB_PASSWORD');
    expect(app.location().pathname).toBe(secretsPath());
    expect(screen.getByRole('link', { name: 'Hearthkey home' })).toBeInTheDocument();
  });

  it('sends a fresh server to setup and an installed one away from it', async () => {
    const fresh = fakeApi({ setupRequired: true });
    const app = renderApp(fresh, '/login');
    await screen.findByRole('heading', { name: 'Create the admin account' });
    expect(app.location().pathname).toBe('/setup');
    app.unmount();

    const installed = fakeApi();
    const second = renderApp(installed, '/setup');
    await screen.findByRole('heading', { name: 'Sign in' });
    expect(second.location().pathname).toBe('/login');
  });

  it('opens the only project there is, from the root and from the old address', async () => {
    const api = fakeApi({ signedIn: true });
    for (const from of ['/', '/secrets']) {
      const app = renderApp(api, from);
      await waitFor(() => expect(app.location().pathname).toBe(secretsPath()));
      app.unmount();
    }
  });

  it('opens the project last opened when there are several', async () => {
    const projects = defaultProjects();
    projects.push({
      id: 'p2',
      name: 'Billing service',
      slug: 'billing-service',
      description: '',
      roles: ['admin'],
      environments: [{ id: 'e4', name: 'Production', slug: 'prod' }],
    });
    const api = fakeApi({ signedIn: true, projects });

    // Nothing remembered and more than one project: the list.
    const first = renderApp(api, '/');
    await waitFor(() => expect(first.location().pathname).toBe('/projects'));
    first.unmount();

    // Opening one remembers it for next time.
    const second = renderApp(api, '/projects/billing-service/overview');
    await waitFor(() =>
      expect(second.location().pathname).toBe('/projects/billing-service/overview'),
    );
    second.unmount();

    const third = renderApp(api, '/');
    await waitFor(() =>
      expect(third.location().pathname).toBe(secretsPath('billing-service', 'prod')),
    );
  });

  it('sends a signed-in visitor away from sign-in', async () => {
    const api = fakeApi({ signedIn: true });
    const app = renderApp(api, '/login?redirect=/identities');
    await waitFor(() => expect(app.location().pathname).toBe('/identities'));
  });

  it('only follows in-app redirects', async () => {
    // The app encodes the parameter itself; these are what a crafted link carries.
    for (const target of ['https%3A%2F%2Fevil.example%2F', '%2F%2Fevil.example', '%2Fidentities']) {
      const app = renderApp(fakeApi({ signedIn: true }), `/login?redirect=${target}`);
      await waitFor(() => expect(app.location().pathname).not.toBe('/login'));
      expect(app.location().pathname).toBe(
        target === '%2Fidentities' ? '/identities' : secretsPath(),
      );
      app.unmount();
    }
  });
});
