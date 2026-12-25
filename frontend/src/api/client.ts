import type {
  ApiErrorDetail,
  CompareResponse,
  CreateShareResponse,
  CreateUniversePayload,
  EventInput,
  Faction,
  FactionInput,
  Job,
  Relationship,
  RelationshipInput,
  ReplayResult,
  Rules,
  Share,
  Snapshot,
  SnapshotList,
  Timeline,
  TimelineEvent,
  Universe,
  UniverseDetail,
  User,
  EngineState,
} from './types';

export class ApiError extends Error {
  status: number;
  code: string;
  details?: Array<{ field: string; message: string }>;

  constructor(status: number, detail: ApiErrorDetail) {
    super(detail.message || 'Request failed');
    this.name = 'ApiError';
    this.status = status;
    this.code = detail.code || 'error';
    this.details = detail.details;
  }
}

async function request<T>(method: string, path: string, body?: unknown, options?: { rawText?: boolean }): Promise<T> {
  const init: RequestInit = {
    method,
    credentials: 'same-origin',
    headers: {},
  };
  if (body !== undefined) {
    init.headers = { 'Content-Type': 'application/json' };
    init.body = JSON.stringify(body);
  }
  let resp: Response;
  try {
    resp = await fetch(`/api/v1${path}`, init);
  } catch {
    throw new ApiError(0, { code: 'network_error', message: 'Network error — could not reach the Chronos server.' });
  }
  if (resp.status === 204) {
    return undefined as T;
  }
  const text = options?.rawText ? await resp.text() : await resp.text();
  let parsed: unknown = undefined;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }
  if (!resp.ok) {
    const maybe = parsed as { error?: ApiErrorDetail } | undefined;
    if (maybe && typeof maybe === 'object' && maybe.error) {
      throw new ApiError(resp.status, maybe.error);
    }
    throw new ApiError(resp.status, { code: 'http_error', message: `Request failed with status ${resp.status}` });
  }
  return parsed as T;
}

export const api = {
  auth: {
    register: (payload: { email: string; password: string; display_name: string }) =>
      request<{ user: User }>('POST', '/auth/register', payload),
    login: (payload: { email: string; password: string }) => request<{ user: User }>('POST', '/auth/login', payload),
    logout: () => request<void>('POST', '/auth/logout'),
    me: () => request<{ user: User }>('GET', '/auth/me'),
    updateProfile: (payload: { display_name: string }) => request<{ user: User }>('PATCH', '/auth/me', payload),
    changePassword: (payload: { current_password: string; new_password: string }) =>
      request<void>('POST', '/auth/me/password', payload),
  },
  universes: {
    list: (includeArchived = false) =>
      request<Universe[]>('GET', `/universes${includeArchived ? '?include_archived=true' : ''}`),
    create: (payload: CreateUniversePayload) => request<Universe>('POST', '/universes', payload),
    get: (id: string) => request<UniverseDetail>('GET', `/universes/${id}`),
    patch: (
      id: string,
      payload: { name?: string; description?: string; seed?: number; archived?: boolean; rules?: Rules },
    ) => request<Universe>('PATCH', `/universes/${id}`, payload),
    delete: (id: string) => request<void>('DELETE', `/universes/${id}`),
    duplicate: (id: string, name?: string) =>
      request<Universe>('POST', `/universes/${id}/duplicate`, name ? { name } : {}),
    export: (id: string) => request<Record<string, unknown>>('GET', `/universes/${id}/export`),
    import: (doc: unknown) => request<Universe>('POST', '/universes/import', doc),
    shares: {
      list: (id: string) => request<Share[]>('GET', `/universes/${id}/share`),
      create: (id: string, label: string) =>
        request<CreateShareResponse>('POST', `/universes/${id}/share`, { label }),
      revoke: (id: string, shareId: string) => request<void>('DELETE', `/universes/${id}/share/${shareId}`),
    },
  },
  factions: {
    list: (universeId: string) => request<Faction[]>('GET', `/universes/${universeId}/factions`),
    create: (universeId: string, payload: FactionInput) =>
      request<Faction>('POST', `/universes/${universeId}/factions`, payload),
    update: (id: string, payload: FactionInput) => request<Faction>('PATCH', `/factions/${id}`, payload),
    delete: (id: string) => request<void>('DELETE', `/factions/${id}`),
  },
  relationships: {
    list: (universeId: string) => request<Relationship[]>('GET', `/universes/${universeId}/relationships`),
    create: (universeId: string, payload: RelationshipInput) =>
      request<Relationship>('POST', `/universes/${universeId}/relationships`, payload),
    update: (id: string, score: number) => request<Relationship>('PATCH', `/relationships/${id}`, { score }),
    delete: (id: string) => request<void>('DELETE', `/relationships/${id}`),
  },
  timelines: {
    list: (universeId: string) => request<Timeline[]>('GET', `/universes/${universeId}/timelines`),
    create: (
      universeId: string,
      payload: { parent_timeline_id?: string; fork_tick?: number; name: string; description?: string },
    ) => request<Timeline>('POST', `/universes/${universeId}/timelines`, payload),
    get: (id: string) => request<Timeline>('GET', `/timelines/${id}`),
    patch: (
      id: string,
      payload: { name?: string; description?: string; archived?: boolean; config?: Rules },
    ) => request<Timeline>('PATCH', `/timelines/${id}`, payload),
    delete: (id: string) => request<void>('DELETE', `/timelines/${id}`),
    fork: (id: string, payload: { name: string; description?: string; fork_tick?: number }) =>
      request<Timeline>('POST', `/timelines/${id}/fork`, payload),
    simulate: (id: string, ticks: number, sync = false) =>
      request<{ job: Job }>('POST', `/timelines/${id}/simulate`, { ticks, sync }),
    replay: (id: string, toTick?: number) =>
      request<ReplayResult>('POST', `/timelines/${id}/replay`, toTick === undefined ? {} : { to_tick: toTick }),
    snapshots: (
      id: string,
      params: { from?: number; to?: number; limit?: number; includeState?: boolean } = {},
    ) => {
      const q = new URLSearchParams();
      if (params.from !== undefined) q.set('from', String(params.from));
      if (params.to !== undefined) q.set('to', String(params.to));
      if (params.limit !== undefined) q.set('limit', String(params.limit));
      if (params.includeState) q.set('include_state', 'true');
      const qs = q.toString();
      return request<SnapshotList>('GET', `/timelines/${id}/snapshots${qs ? `?${qs}` : ''}`);
    },
    snapshot: (id: string, tick: number) =>
      request<Snapshot & { state: EngineState }>('GET', `/timelines/${id}/snapshots/${tick}`),
    events: (id: string) => request<TimelineEvent[]>('GET', `/timelines/${id}/events`),
    createEvent: (id: string, payload: EventInput) =>
      request<TimelineEvent>('POST', `/timelines/${id}/events`, payload),
    updateEvent: (id: string, stableId: string, payload: { name?: string; description?: string; enabled?: boolean }) =>
      request<TimelineEvent>('PATCH', `/timelines/${id}/events/${stableId}`, payload),
    deleteEvent: (id: string, stableId: string) =>
      request<void>('DELETE', `/timelines/${id}/events/${stableId}`),
  },
  jobs: {
    get: (id: string) => request<Job>('GET', `/jobs/${id}`),
    cancel: (id: string) => request<Job>('POST', `/jobs/${id}/cancel`, {}),
    streamUrl: (id: string) => `/api/v1/jobs/${id}/stream`,
  },
  compare: (payload: { timeline_ids: string[]; tick?: number }) =>
    request<CompareResponse>('POST', '/compare', payload),
  shared: {
    get: (token: string) => request<UniverseDetail>('GET', `/shared/${token}`),
    timeline: (token: string, timelineId: string) =>
      request<Timeline>('GET', `/shared/${token}/timelines/${timelineId}`),
    snapshots: (token: string, timelineId: string, params: { includeState?: boolean; to?: number } = {}) => {
      const q = new URLSearchParams();
      if (params.includeState) q.set('include_state', 'true');
      if (params.to !== undefined) q.set('to', String(params.to));
      const qs = q.toString();
      return request<SnapshotList>(
        'GET',
        `/shared/${token}/timelines/${timelineId}/snapshots${qs ? `?${qs}` : ''}`,
      );
    },
    snapshot: (token: string, timelineId: string, tick: number) =>
      request<Snapshot & { state: EngineState }>(
        'GET',
        `/shared/${token}/timelines/${timelineId}/snapshots/${tick}`,
      ),
    events: (token: string, timelineId: string) =>
      request<TimelineEvent[]>('GET', `/shared/${token}/timelines/${timelineId}/events`),
    compare: (token: string, payload: { timeline_ids: string[]; tick?: number }) =>
      request<CompareResponse>('POST', `/shared/${token}/compare`, payload),
  },
};

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.details && err.details.length > 0) {
      return err.details.map((d) => `${d.field}: ${d.message}`).join('; ');
    }
    return err.message;
  }
  if (err instanceof Error) return err.message;
  return 'Unexpected error';
}
