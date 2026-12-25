import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api, getCsrf, setCsrf } from './client';

function jsonResponse(status: number, body: unknown): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    text: () => Promise.resolve(JSON.stringify(body)),
  } as Response;
}

describe('api client', () => {
  beforeEach(() => {
    setCsrf('test-csrf');
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    setCsrf('');
  });

  it('parses successful JSON responses', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse(200, { user: { id: 'u1' } })));
    const res = await api.me();
    expect(res.user.id).toBe('u1');
  });

  it('attaches the CSRF token to unsafe requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, {}));
    vi.stubGlobal('fetch', fetchMock);
    await api.archiveUniverse('uni-1');
    const [url, init] = fetchMock.mock.calls[0];
    expect(String(url)).toContain('/universes/uni-1/archive');
    expect((init.headers as Record<string, string>)['X-CSRF-Token']).toBe('test-csrf');
  });

  it('does not send credentials to auth registration without a token', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(201, {}));
    vi.stubGlobal('fetch', fetchMock);
    setCsrf('');
    await api.login('user', 'password');
    const [, init] = fetchMock.mock.calls[0];
    expect(init.headers['X-CSRF-Token']).toBeUndefined();
  });

  it('throws structured errors from the error envelope', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(jsonResponse(422, { error: { code: 'validation_error', message: 'bad rule' } })),
    );
    await expect(api.createUniverse({ name: 'X' })).rejects.toBeInstanceOf(ApiError);
    await expect(api.createUniverse({ name: 'X' })).rejects.toMatchObject({ status: 422, code: 'validation_error' });
  });

  it('round-trips the CSRF token', () => {
    setCsrf('abc');
    expect(getCsrf()).toBe('abc');
  });
});
