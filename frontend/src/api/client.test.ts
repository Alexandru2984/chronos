import { describe, expect, it, vi } from 'vitest';
import { stubFetch } from '../test/fetch';
import { api, ApiError, setCsrfToken, UNAUTHENTICATED_EVENT } from './client';

describe('api client', () => {
  it('sends the CSRF token only on state-changing requests', async () => {
    const calls = stubFetch(() => ({ body: {} }));
    setCsrfToken('token-1');
    await api.get('/universes');
    await api.post('/universes', { name: 'x' });
    expect(calls[0]!.headers['X-CSRF-Token']).toBeUndefined();
    expect(calls[1]!.headers['X-CSRF-Token']).toBe('token-1');
    expect(calls[1]!.headers['Content-Type']).toBe('application/json');
    setCsrfToken('');
  });

  it('turns error responses into ApiError with field details', async () => {
    stubFetch(() => ({
      status: 422,
      body: { error: { code: 'validation_failed', message: 'validation failed', details: [{ field: 'name', message: 'is required' }] } },
    }));
    const error = await api.post('/universes', {}).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ApiError);
    expect(error).toMatchObject({ status: 422, code: 'validation_failed', details: [{ field: 'name' }] });
  });

  it('announces an expired session', async () => {
    stubFetch(() => ({ status: 401, body: { error: { code: 'unauthenticated', message: 'sign in' } } }));
    const listener = vi.fn();
    window.addEventListener(UNAUTHENTICATED_EVENT, listener);
    await api.get('/universes').catch(() => undefined);
    expect(listener).toHaveBeenCalledOnce();
    window.removeEventListener(UNAUTHENTICATED_EVENT, listener);
  });

  it('reports an unreachable server', async () => {
    vi.stubGlobal('fetch', () => Promise.reject(new TypeError('offline')));
    await expect(api.get('/universes')).rejects.toMatchObject({ code: 'network' });
  });
});
