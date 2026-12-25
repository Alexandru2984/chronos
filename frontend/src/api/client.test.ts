import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, request } from './client';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('API client', () => {
  it('sends CSRF header and credentials on state-changing requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 201,
      json: async () => ({ user: { id: 'u1' } }),
    });
    vi.stubGlobal('fetch', fetchMock);
    await api.login('a@example.com', 'secret123');
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/auth/login');
    expect(init.method).toBe('POST');
    expect(init.credentials).toBe('same-origin');
    expect((init.headers as Record<string, string>)['X-Chronos-Request']).toBe('chronos');
    expect((init.headers as Record<string, string>)['Content-Type']).toBe('application/json');
  });

  it('does not attach CSRF header to GET requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 200, json: async () => ({ status: 'ok' }) });
    vi.stubGlobal('fetch', fetchMock);
    await api.me();
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect((init.headers as Record<string, string>)['X-Chronos-Request']).toBeUndefined();
  });

  it('maps structured backend errors into ApiError', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: false,
      status: 403,
      json: async () => ({ error: { code: 'forbidden', message: 'access denied' } }),
    }));
    await expect(request('/universes')).rejects.toMatchObject({
      status: 403, code: 'forbidden', message: 'access denied',
    });
    await expect(request('/universes')).rejects.toBeInstanceOf(ApiError);
  });
});
