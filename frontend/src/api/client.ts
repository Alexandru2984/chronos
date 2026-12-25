export interface FieldError {
  field: string;
  message: string;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details: FieldError[] = [],
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

export const UNAUTHENTICATED_EVENT = 'chronos:unauthenticated';

let csrfToken = '';

export function setCsrfToken(token: string) {
  csrfToken = token;
}

interface RequestOptions {
  signal?: AbortSignal;
  /** Send a pre-serialized JSON document as is. */
  raw?: string | Blob;
}

async function request<T>(method: string, path: string, body?: unknown, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined || options.raw !== undefined) headers['Content-Type'] = 'application/json';
  if (method !== 'GET' && csrfToken) headers['X-CSRF-Token'] = csrfToken;
  const init: RequestInit = { method, headers, credentials: 'same-origin' };
  if (options.signal) init.signal = options.signal;
  if (options.raw !== undefined) init.body = options.raw;
  else if (body !== undefined) init.body = JSON.stringify(body);

  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, init);
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error;
    throw new ApiError(0, 'network', 'The server could not be reached. Check your connection and try again.');
  }
  if (response.status === 204) return undefined as T;

  const data: unknown = await response.json().catch(() => null);
  if (!response.ok) {
    const problem = (data as { error?: { code?: string; message?: string; details?: FieldError[] } } | null)?.error;
    const code = problem?.code ?? 'http_error';
    if (response.status === 401 && code === 'unauthenticated') {
      window.dispatchEvent(new Event(UNAUTHENTICATED_EVENT));
    }
    throw new ApiError(
      response.status,
      code,
      problem?.message ?? `Request failed with status ${response.status}.`,
      problem?.details ?? [],
    );
  }
  return data as T;
}

export const api = {
  get: <T>(path: string, signal?: AbortSignal) => request<T>('GET', path, undefined, signal ? { signal } : {}),
  post: <T>(path: string, body?: unknown) => request<T>('POST', path, body),
  patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body),
  delete: <T = void>(path: string) => request<T>('DELETE', path),
  postRaw: <T>(path: string, raw: string | Blob) => request<T>('POST', path, undefined, { raw }),
};
