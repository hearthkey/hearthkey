// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { fakeApi, renderApp } from '@/test/harness';

describe('forgot-password', () => {
  it('gives the same confirmation for any address', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    renderApp(api, '/forgot-password');
    await screen.findByRole('heading', { name: 'Forgot your password?' });
    await user.type(screen.getByLabelText('Email'), 'nobody@example.com');
    await user.click(screen.getByRole('button', { name: 'Send reset link' }));

    await screen.findByRole('heading', { name: 'Check your email' });
    expect(screen.getByText('nobody@example.com')).toBeInTheDocument();
    expect(screen.getByText(/It works for one hour\./)).toBeInTheDocument();
    const [call] = api.find('POST', '/api/v1/auth/password/forgot');
    expect(call.body).toEqual({ email: 'nobody@example.com' });
    expect(screen.getByRole('link', { name: 'Back to sign in' })).toBeInTheDocument();
  });

  it('reports a real failure instead of pretending to have sent something', async () => {
    const user = userEvent.setup();
    const api = fakeApi();
    api.outage = true;
    renderApp(api, '/forgot-password');
    await screen.findByRole('heading', { name: 'Forgot your password?' });
    await user.type(screen.getByLabelText('Email'), 'dana@example.com');
    await user.click(screen.getByRole('button', { name: 'Send reset link' }));
    expect(await screen.findByText('The server could not be reached.')).toBeInTheDocument();
  });
});
