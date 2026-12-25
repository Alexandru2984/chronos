import type {
  ComparisonResult,
  ConditionalEvent,
  EventEffects,
  Faction,
  Relationship,
  ReplayVerification,
  Rule,
  ScheduledEvent,
  SimConfig,
  SimulationJob,
  Snapshot,
  Timeline,
  TimelineDetail,
  Universe,
  UniverseShare,
  User,
  Condition,
} from '../types/chronos';

let memoryCsrfToken = '';

export function setCsrfToken(token: string) {
  memoryCsrfToken = token;
}

function readCookie(name: string): string {
  if (typeof document === 'undefined') return '';
  const match = document.cookie.match(new RegExp('(?:^|; )' + name + '=([^;]*)'));
  return match ? decodeURIComponent(match[1]) : '';
}

export class APIClientError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (method !== 'GET' && method !== 'HEAD') {
    const csrf = memoryCsrfToken || readCookie('chronos_csrf');
    if (csrf) {
      headers['X-CSRF-Token'] = csrf;
    }
  }

  const res = await fetch(path, {
    method,
    headers,
    credentials: 'include',
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  const data = await res.json().catch(() => ({}));
  if (data && typeof data.csrf_token === 'string' && data.csrf_token) {
    memoryCsrfToken = data.csrf_token;
  }

  if (!res.ok) {
    const errObj = data?.error;
    throw new APIClientError(
      res.status,
      errObj?.code || 'request_failed',
      errObj?.message || `HTTP ${res.status}`,
    );
  }
  return data as T;
}

export const api = {
  // Auth
  register: (payload: { email: string; username: string; display_name?: string; password: string }) =>
    request<{ user: User; csrf_token: string }>('POST', '/api/v1/auth/register', payload),
  login: (payload: { login: string; password: string }) =>
    request<{ user: User; csrf_token: string }>('POST', '/api/v1/auth/login', payload),
  logout: () => request<{ status: string }>('POST', '/api/v1/auth/logout', {}),
  me: () => request<{ user: User; csrf_token: string }>('GET', '/api/v1/auth/me'),
  updateMe: (payload: { display_name?: string; current_password?: string; new_password?: string }) =>
    request<{ user: User }>('PATCH', '/api/v1/auth/me', payload),

  // Universes
  listUniverses: (includeArchived = false) =>
    request<{ universes: Universe[] }>('GET', `/api/v1/universes?include_archived=${includeArchived}`),
  createUniverse: (payload: {
    name: string;
    description: string;
    seed: number;
    initial_config: SimConfig;
    factions: Faction[];
    relationships: Relationship[];
    rules?: Rule[];
  }) => request<{ universe: Universe; root_timeline: Timeline }>('POST', '/api/v1/universes', payload),
  getUniverse: (id: string) =>
    request<{ universe: Universe; timelines: Timeline[] }>('GET', `/api/v1/universes/${id}`),
  updateUniverse: (id: string, payload: Partial<Pick<Universe, 'name' | 'description' | 'seed' | 'archived' | 'initial_config'>>) =>
    request<{ universe: Universe }>('PATCH', `/api/v1/universes/${id}`, payload),
  deleteUniverse: (id: string) =>
    request<{ status: string }>('DELETE', `/api/v1/universes/${id}`),
  duplicateUniverse: (id: string, name?: string) =>
    request<{ universe: Universe }>('POST', `/api/v1/universes/${id}/duplicate`, { name }),
  exportUniverse: (id: string) =>
    request<Record<string, unknown>>('GET', `/api/v1/universes/${id}/export`),
  importUniverse: (doc: unknown) =>
    request<{ universe: Universe }>('POST', '/api/v1/universes/import', doc),
  listShares: (id: string) =>
    request<{ shares: UniverseShare[] }>('GET', `/api/v1/universes/${id}/shares`),
  shareUniverse: (id: string, user: string) =>
    request<{ share: UniverseShare }>('POST', `/api/v1/universes/${id}/shares`, { user }),
  revokeShare: (id: string, userId: string) =>
    request<{ status: string }>('DELETE', `/api/v1/universes/${id}/shares/${userId}`),

  // Timelines
  getTimeline: (id: string) => request<TimelineDetail>('GET', `/api/v1/timelines/${id}`),
  updateTimeline: (id: string, payload: { name?: string; description?: string; status?: 'active' | 'archived'; simulation_config?: SimConfig }) =>
    request<{ timeline: Timeline }>('PATCH', `/api/v1/timelines/${id}`, payload),
  deleteTimeline: (id: string) =>
    request<{ status: string }>('DELETE', `/api/v1/timelines/${id}`),
  forkTimeline: (id: string, payload: { name: string; description?: string; fork_tick?: number; simulation_config?: SimConfig }) =>
    request<{ timeline: Timeline }>('POST', `/api/v1/timelines/${id}/fork`, payload),

  // Entities & Rules & Events
  upsertFaction: (timelineId: string, faction: Faction) =>
    request<{ faction: Faction }>('PUT', `/api/v1/timelines/${timelineId}/factions`, faction),
  deleteFaction: (timelineId: string, key: string) =>
    request<{ status: string }>('DELETE', `/api/v1/timelines/${timelineId}/factions/${encodeURIComponent(key)}`),
  upsertRelationship: (timelineId: string, rel: Relationship) =>
    request<{ relationship: Relationship }>('PUT', `/api/v1/timelines/${timelineId}/relationships`, rel),
  deleteRelationship: (timelineId: string, relId: string) =>
    request<{ status: string }>('DELETE', `/api/v1/timelines/${timelineId}/relationships/${relId}`),
  upsertRule: (timelineId: string, rule: Rule) =>
    request<{ rule: Rule }>('PUT', `/api/v1/timelines/${timelineId}/rules`, rule),
  deleteRule: (timelineId: string, key: string) =>
    request<{ status: string }>('DELETE', `/api/v1/timelines/${timelineId}/rules/${encodeURIComponent(key)}`),
  listEvents: (timelineId: string) =>
    request<{ scheduled_events: ScheduledEvent[]; conditional_events: ConditionalEvent[]; executions: Array<{ id: string; event_kind: 'scheduled' | 'conditional'; event_stable_key: string; event_name: string; execution_tick: number; applied_effects: EventEffects }> }>('GET', `/api/v1/timelines/${timelineId}/events`),
  createEvent: (timelineId: string, payload: {
    kind: 'scheduled' | 'conditional';
    stable_key: string;
    name: string;
    description?: string;
    trigger_tick?: number;
    condition?: Condition;
    one_time?: boolean;
    effects: EventEffects;
  }) => request<{ kind: string; event: unknown }>('POST', `/api/v1/timelines/${timelineId}/events`, payload),

  // Snapshots, Simulation, Replay, Compare
  listSnapshots: (timelineId: string, fromTick?: number, toTick?: number) => {
    const params = new URLSearchParams();
    if (fromTick !== undefined) params.set('from_tick', String(fromTick));
    if (toTick !== undefined) params.set('to_tick', String(toTick));
    const q = params.toString();
    return request<{ snapshots: Snapshot[] }>('GET', `/api/v1/timelines/${timelineId}/snapshots${q ? `?${q}` : ''}`);
  },
  getSnapshot: (timelineId: string, tick: number) =>
    request<{ snapshot: Snapshot }>('GET', `/api/v1/timelines/${timelineId}/snapshots/${tick}`),
  replayTimeline: (timelineId: string) =>
    request<{ verification: ReplayVerification }>('POST', `/api/v1/timelines/${timelineId}/replay`, {}),
  simulate: (timelineId: string, ticks: number, sync = false) =>
    request<{ job: SimulationJob; current_tick?: number; latest_snapshot?: Snapshot }>('POST', `/api/v1/timelines/${timelineId}/simulate`, { ticks, sync }),
  listTimelineJobs: (timelineId: string) =>
    request<{ jobs: SimulationJob[] }>('GET', `/api/v1/timelines/${timelineId}/jobs`),
  getJob: (jobId: string) =>
    request<{ job: SimulationJob }>('GET', `/api/v1/jobs/${jobId}`),
  cancelJob: (jobId: string) =>
    request<{ job: SimulationJob }>('POST', `/api/v1/jobs/${jobId}/cancel`, {}),
  compareTimelines: (timelineIds: string[]) =>
    request<{ comparison: ComparisonResult }>('POST', '/api/v1/compare', { timeline_ids: timelineIds }),
};
