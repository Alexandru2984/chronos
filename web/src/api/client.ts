import type {
  CompareResponse,
  EventDefinition,
  ExportDocument,
  Job,
  Snapshot,
  SnapshotInfo,
  Timeline,
  Universe,
  User,
} from './types';

const API_BASE = '/api/v1';

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

let csrfToken = typeof sessionStorage !== 'undefined' ? sessionStorage.getItem('chronos_csrf') ?? '' : '';

export function setCsrf(token: string): void {
  csrfToken = token;
  try {
    if (token) sessionStorage.setItem('chronos_csrf', token);
    else sessionStorage.removeItem('chronos_csrf');
  } catch {
    /* storage unavailable */
  }
}

export function getCsrf(): string {
  return csrfToken;
}

interface ErrorEnvelope {
  error?: { code?: string; message?: string };
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const unsafe = method !== 'GET' && method !== 'HEAD' && !path.startsWith('/auth/login') && !path.startsWith('/auth/register');
  if (unsafe && csrfToken) headers['X-CSRF-Token'] = csrfToken;
  let response: Response;
  try {
    response = await fetch(API_BASE + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      credentials: 'same-origin',
    });
  } catch (err) {
    throw new ApiError(0, 'network_error', 'Unable to reach the server');
  }
  if (response.status === 204) return undefined as T;
  const text = await response.text();
  let data: unknown = undefined;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = undefined;
    }
  }
  if (!response.ok) {
    const envelope = (data as ErrorEnvelope | undefined)?.error;
    throw new ApiError(response.status, envelope?.code ?? 'error', envelope?.message ?? `Request failed (${response.status})`);
  }
  return data as T;
}

export interface UniverseListResponse {
  universes: Universe[];
}
export interface TimelineListResponse {
  timelines: Timeline[];
}
export interface EventListResponse {
  events: Array<EventDefinition & { id: string }>;
}
export interface JobListResponse {
  jobs: Job[];
}
export interface SimulationConfigPayload {
  name?: string;
  description?: string;
  seed?: number;
  config?: unknown;
}

export const api = {
  register: (email: string, username: string, password: string, displayName: string) =>
    request<{ user: User; csrf_token: string }>('POST', '/auth/register', { email, username, password, display_name: displayName }),
  login: (login: string, password: string) =>
    request<{ user: User; csrf_token: string }>('POST', '/auth/login', { login, password }),
  logout: () => request<void>('POST', '/auth/logout'),
  me: () => request<{ user: User }>('GET', '/auth/me'),
  updateProfile: (displayName: string) => request<{ user: User }>('PATCH', '/auth/me', { display_name: displayName }),

  listUniverses: () => request<UniverseListResponse>('GET', '/universes'),
  createUniverse: (payload: SimulationConfigPayload) =>
    request<{ universe: Universe; root_timeline_id: string }>('POST', '/universes', payload),
  getUniverse: (id: string) => request<{ universe: Universe }>('GET', `/universes/${id}`),
  patchUniverse: (id: string, patch: SimulationConfigPayload) =>
    request<{ universe: Universe }>('PATCH', `/universes/${id}`, patch),
  deleteUniverse: (id: string, confirm: string) => request<void>('DELETE', `/universes/${id}?confirm=${encodeURIComponent(confirm)}`),
  archiveUniverse: (id: string) => request<{ universe: Universe }>('POST', `/universes/${id}/archive`),
  restoreUniverse: (id: string) => request<{ universe: Universe }>('POST', `/universes/${id}/restore`),
  duplicateUniverse: (id: string) =>
    request<{ universe: Universe; root_timeline_id: string }>('POST', `/universes/${id}/duplicate`),
  exportUniverse: (id: string) => request<ExportDocument>('GET', `/universes/${id}/export`),
  importUniverse: (doc: ExportDocument) =>
    request<{ universe: Universe }>('POST', '/universes/import', { document: doc }),
  listShares: (id: string) =>
    request<{ shares: Array<{ user_id: string; email: string; username: string; permission: string }> }>('GET', `/universes/${id}/shares`),
  addShare: (id: string, email: string, permission = 'read') =>
    request<void>('POST', `/universes/${id}/shares`, { email, permission }),
  removeShare: (id: string, email: string) => request<void>('DELETE', `/universes/${id}/shares?email=${encodeURIComponent(email)}`),

  listTimelines: (universeId: string) => request<TimelineListResponse>('GET', `/universes/${universeId}/timelines`),
  getTimeline: (id: string) => request<{ timeline: Timeline }>('GET', `/timelines/${id}`),
  patchTimeline: (id: string, patch: { name?: string; description?: string; status?: string }) =>
    request<{ timeline: Timeline }>('PATCH', `/timelines/${id}`, patch),
  deleteTimeline: (id: string, confirm: string) => request<void>('DELETE', `/timelines/${id}?confirm=${encodeURIComponent(confirm)}`),
  forkTimeline: (id: string, forkTick: number, name: string, description = '') =>
    request<{ timeline: Timeline }>('POST', `/timelines/${id}/fork`, { fork_tick: forkTick, name, description }),
  createTimeline: (universeId: string, sourceTimelineId: string, forkTick: number, name: string, description = '') =>
    request<{ timeline: Timeline }>('POST', `/universes/${universeId}/timelines`, {
      source_timeline_id: sourceTimelineId,
      fork_tick: forkTick,
      name,
      description,
    }),
  simulate: (id: string, ticks: number) => request<{ job: Job }>('POST', `/timelines/${id}/simulate`, { ticks }),
  replay: (id: string, fromTick: number, toTick: number) =>
    request<{ state: { tick: number }; executions: Array<{ event_id: string; tick: number }>; state_hash: string }>(
      'POST',
      `/timelines/${id}/replay`,
      { from_tick: fromTick, to_tick: toTick },
    ),
  listSnapshots: (id: string) => request<{ snapshots: SnapshotInfo[] }>('GET', `/timelines/${id}/snapshots`),
  getSnapshot: (id: string, tick: number) => request<Snapshot>('GET', `/timelines/${id}/snapshots/${tick}`),
  listEvents: (id: string) => request<EventListResponse>('GET', `/timelines/${id}/events`),
  createEvent: (id: string, event: Partial<EventDefinition>) =>
    request<{ event: EventDefinition & { id: string } }>('POST', `/timelines/${id}/events`, event),
  updateEvent: (timelineId: string, eventId: string, event: Partial<EventDefinition>) =>
    request<{ event: EventDefinition & { id: string } }>('PATCH', `/timelines/${timelineId}/events/${eventId}`, event),
  deleteEvent: (timelineId: string, eventId: string) => request<void>('DELETE', `/timelines/${timelineId}/events/${eventId}`),
  listJobs: (id: string) => request<JobListResponse>('GET', `/timelines/${id}/jobs`),
  getJob: (id: string) => request<{ job: Job }>('GET', `/jobs/${id}`),
  cancelJob: (id: string) => request<{ job_id: string; status: string; cancel_requested: boolean }>('POST', `/jobs/${id}/cancel`),
  compare: (timelineIds: string[], tick?: number) =>
    request<CompareResponse>('POST', '/compare', { timeline_ids: timelineIds, ...(tick !== undefined ? { tick } : {}) }),
};

export interface JobProgress {
  job_id: string;
  timeline_id: string;
  tick: number;
  target_tick: number;
  status: string;
  error?: string;
}

/** Opens an EventSource for a simulation job. Cookies authenticate the GET. */
export function openJobStream(
  jobId: string,
  onEvent: (progress: JobProgress) => void,
  onError?: (err: unknown) => void,
): EventSource {
  const source = new EventSource(`${API_BASE}/jobs/${jobId}/stream`, { withCredentials: true });
  source.addEventListener('progress', (ev) => {
    try {
      onEvent(JSON.parse((ev as MessageEvent).data) as JobProgress);
    } catch {
      /* ignore malformed event */
    }
  });
  source.onerror = (err) => {
    onError?.(err);
  };
  return source;
}
