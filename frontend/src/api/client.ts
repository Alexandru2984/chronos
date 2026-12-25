import type {
  ComparisonResult,
  EventExecution,
  ExportDocument,
  Share,
  SimulationJob,
  Snapshot,
  Timeline,
  TimelineEvent,
  Universe,
  UniverseDefinition,
  User,
  Rules,
} from '../types';

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

const CSRF_HEADER = 'X-Chronos-Request';

export async function request<T>(path: string, options: RequestInit = {}): Promise<T> {
  const method = (options.method ?? 'GET').toUpperCase();
  const headers: Record<string, string> = {
    ...(options.headers as Record<string, string> | undefined),
  };
  if (method !== 'GET' && method !== 'HEAD') {
    headers[CSRF_HEADER] = 'chronos';
    if (options.body && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json';
    }
  }
  const res = await fetch(`/api/v1${path}`, {
    ...options,
    method,
    headers,
    credentials: 'same-origin',
  });
  if (!res.ok) {
    let code = 'request_failed';
    let message = `Request failed (${res.status})`;
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string } };
      if (body.error?.code) code = body.error.code;
      if (body.error?.message) message = body.error.message;
    } catch {
      // Non-JSON error response; keep the status-derived message.
    }
    throw new ApiError(res.status, code, message);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  register: (email: string, display_name: string, password: string) =>
    request<{ user: User }>('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ email, display_name, password }),
    }),
  login: (email: string, password: string) =>
    request<{ user: User }>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),
  logout: () => request<{ status: string }>('/auth/logout', { method: 'POST' }),
  me: () => request<{ user: User }>('/auth/me'),
  updateProfile: (payload: { display_name?: string; current_password?: string; password?: string }) =>
    request<{ user: User }>('/auth/me', { method: 'PATCH', body: JSON.stringify(payload) }),

  listUniverses: (archived = false) =>
    request<{ universes: Universe[] }>(`/universes${archived ? '?archived=true' : ''}`),
  getUniverse: (id: string) => request<{ universe: Universe }>(`/universes/${id}`),
  createUniverse: (def: UniverseDefinition) =>
    request<{ universe: Universe }>('/universes', { method: 'POST', body: JSON.stringify(def) }),
  replaceUniverse: (id: string, def: UniverseDefinition) =>
    request<{ universe: Universe }>(`/universes/${id}`, { method: 'PUT', body: JSON.stringify(def) }),
  patchUniverse: (id: string, patch: { name?: string; description?: string; seed?: number }) =>
    request<{ universe: Universe }>(`/universes/${id}`, { method: 'PATCH', body: JSON.stringify(patch) }),
  deleteUniverse: (id: string, confirmName: string) =>
    request<{ status: string }>(`/universes/${id}?confirm=${encodeURIComponent(confirmName)}`, { method: 'DELETE' }),
  duplicateUniverse: (id: string, name?: string) =>
    request<{ universe: Universe }>(`/universes/${id}/duplicate`, {
      method: 'POST',
      body: JSON.stringify({ name: name ?? '' }),
    }),
  setArchived: (id: string, archived: boolean) =>
    request<{ universe: Universe }>(`/universes/${id}/archive`, {
      method: 'POST',
      body: JSON.stringify({ archived }),
    }),
  exportUniverse: (id: string) => request<ExportDocument>(`/universes/${id}/export`),
  importUniverse: (doc: ExportDocument) =>
    request<{ universe: Universe }>('/universes/import', { method: 'POST', body: JSON.stringify(doc) }),

  listShares: (id: string) => request<{ shares: Share[] }>(`/universes/${id}/shares`),
  addShare: (id: string, email: string) =>
    request<{ share: Share }>(`/universes/${id}/shares`, { method: 'POST', body: JSON.stringify({ email }) }),
  removeShare: (id: string, userId: string) =>
    request<{ status: string }>(`/universes/${id}/shares/${userId}`, { method: 'DELETE' }),

  createRootTimeline: (universeId: string, name: string, description = '') =>
    request<{ timeline: Timeline }>(`/universes/${universeId}/timelines`, {
      method: 'POST',
      body: JSON.stringify({ name, description }),
    }),
  listTimelines: () => request<{ timelines: Timeline[] }>('/timelines'),
  getTimeline: (id: string) => request<{ timeline: Timeline }>(`/timelines/${id}`),
  patchTimeline: (id: string, patch: { name?: string; description?: string; status?: 'active' | 'archived' }) =>
    request<{ timeline: Timeline }>(`/timelines/${id}`, { method: 'PATCH', body: JSON.stringify(patch) }),
  deleteTimeline: (id: string) => request<{ status: string }>(`/timelines/${id}`, { method: 'DELETE' }),
  putTimelineRules: (id: string, rules: Rules) =>
    request<{ timeline: Timeline }>(`/timelines/${id}/rules`, { method: 'PUT', body: JSON.stringify({ rules }) }),

  forkTimeline: (id: string, fork_tick: number, name: string, description = '') =>
    request<{ timeline: Timeline }>(`/timelines/${id}/fork`, {
      method: 'POST',
      body: JSON.stringify({ fork_tick, name, description }),
    }),
  simulate: (id: string, target_tick?: number) =>
    request<{ job: SimulationJob }>(`/timelines/${id}/simulate`, {
      method: 'POST',
      body: JSON.stringify(target_tick === undefined ? {} : { target_tick }),
    }),
  listSnapshots: (id: string, limit = 1000) =>
    request<{ snapshots: Snapshot[] }>(`/timelines/${id}/snapshots?limit=${limit}`),
  getSnapshot: (id: string, tick: number) =>
    request<{ snapshot: Snapshot }>(`/timelines/${id}/snapshots/${tick}`),
  listEvents: (id: string) => request<{ events: TimelineEvent[] }>(`/timelines/${id}/events`),
  addEvent: (id: string, event: TimelineEvent) =>
    request<{ event: TimelineEvent }>(`/timelines/${id}/events`, { method: 'POST', body: JSON.stringify(event) }),
  updateEvent: (id: string, eventId: string, event: TimelineEvent) =>
    request<{ event: TimelineEvent }>(`/timelines/${id}/events/${eventId}`, {
      method: 'PATCH',
      body: JSON.stringify(event),
    }),
  deleteEvent: (id: string, eventId: string) =>
    request<{ status: string }>(`/timelines/${id}/events/${eventId}`, { method: 'DELETE' }),
  listExecutions: (id: string) =>
    request<{ executions: EventExecution[] }>(`/timelines/${id}/executions`),

  getJob: (id: string) => request<{ job: SimulationJob }>(`/jobs/${id}`),
  cancelJob: (id: string) => request<{ job: SimulationJob }>(`/jobs/${id}/cancel`, { method: 'POST' }),
  compare: (timeline_ids: string[], tick?: number) =>
    request<ComparisonResult>('/compare', {
      method: 'POST',
      body: JSON.stringify(tick === undefined ? { timeline_ids } : { timeline_ids, tick }),
    }),
};
