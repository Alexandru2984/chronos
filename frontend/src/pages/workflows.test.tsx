import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { AppRoutes } from '../App';
import { AuthProvider } from '../auth';
import { stubFetch, type Call } from '../test/fetch';

const session = { user: { id: 'u', email: 'a@example.test', displayName: 'Ada', createdAt: '2026-01-01T00:00:00Z' }, csrfToken: 'csrf' };
const unauthenticated = { status: 401, body: { error: { code: 'unauthenticated', message: 'sign in to continue' } } };

const renderApp = (path: string) =>
  render(
    <AuthProvider>
      <MemoryRouter initialEntries={[path]}>
        <AppRoutes />
      </MemoryRouter>
    </AuthProvider>,
  );

describe('authentication workflow', () => {
  it('sends visitors to sign in, registers them and returns to the dashboard', async () => {
    let signedIn = false;
    const calls = stubFetch(({ path, method }) => {
      if (path === '/auth/me') return unauthenticated;
      if (path === '/auth/register' && method === 'POST') {
        signedIn = true;
        return { status: 201, body: session };
      }
      if (path.startsWith('/universes') && signedIn) return { body: { universes: [] } };
      return undefined;
    });
    renderApp('/');
    expect(await screen.findByRole('heading', { name: 'Sign in to Chronos' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('link', { name: 'Create an account' }));
    await userEvent.type(screen.getByLabelText('Display name'), 'Ada');
    await userEvent.type(screen.getByLabelText('Email'), 'a@example.test');
    await userEvent.type(screen.getByLabelText('Password'), 'long enough password');
    await userEvent.click(screen.getByRole('button', { name: 'Create account' }));
    expect(await screen.findByText('No universes yet')).toBeInTheDocument();
    expect(calls.find((c) => c.path === '/auth/register')?.body).toEqual({
      email: 'a@example.test',
      password: 'long enough password',
      displayName: 'Ada',
    });
  });

  it('shows the server error for wrong credentials', async () => {
    stubFetch(({ path }) =>
      path === '/auth/login'
        ? { status: 401, body: { error: { code: 'invalid_credentials', message: 'email or password is incorrect' } } }
        : unauthenticated,
    );
    renderApp('/login');
    await userEvent.type(await screen.findByLabelText('Email'), 'a@example.test');
    await userEvent.type(screen.getByLabelText('Password'), 'wrong password');
    await userEvent.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('email or password is incorrect');
  });
});

describe('universe creation wizard', () => {
  it('collects a definition across steps and submits it', async () => {
    const calls: Call[] = stubFetch(({ path, method }) => {
      if (path === '/auth/me') return { body: session };
      if (path === '/universes' && method === 'POST') return { status: 201, body: { id: 'new' } };
      return undefined;
    });
    renderApp('/universes/new');
    await userEvent.type(await screen.findByLabelText('Universe name'), 'Terra');
    await userEvent.click(screen.getByRole('button', { name: 'Continue' }));
    await userEvent.type(screen.getByLabelText('New faction name'), 'Dawn');
    await userEvent.click(screen.getByRole('button', { name: 'Add faction' }));
    await userEvent.click(screen.getByRole('button', { name: /6\. Review/ }));
    await userEvent.click(screen.getByRole('button', { name: 'Create universe' }));

    const create = calls.find((c) => c.method === 'POST' && c.path === '/universes');
    expect(create?.headers['X-CSRF-Token']).toBe('csrf');
    expect(create?.body).toMatchObject({ name: 'Terra', seed: 1, definition: { factions: [{ key: 'dawn', population: 100 }] } });
  });
});
