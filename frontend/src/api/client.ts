import type {
  ComparisonResult,
  EventExecution,
  FactionInput,
  JobProgressEvent,
  RelationshipInput,
  ReplayResult,
  RuleConfig,
  SimulationJob,
  SimulationRule,
  Snapshot,
  SnapshotMetadata,
  Timeline,
  TimelineEvent,
  Universe,
  UniverseDetails,
  UniverseShare,
  User,
} from '../types/chronos';

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

let inMemoryCsrf = '';

export function setCsrfToken(token: string) {
  if (token) {
    inMemoryCsrf = token;
  }
}

function getCsrfToken(): string {
  if (typeof document !== 'undefined') {
    const match = document.cookie.match(/(?:^|;\s*)chronos_csrf=([^;]*)/);
    if (match && match[1]) {
      return decodeURIComponent(match[1]);
    }
  }
  return inMemoryCsrf;
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method || 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  if (init.body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  if (['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) {
    const csrf = getCsrfToken();
    if (csrf) {
      headers.set('X-CSRF-Token', csrf);
    }
  }

  const res = await fetch(path, {
    ...init,
    method,
    headers,
    credentials: 'include',
  });

  if (res.status === 204) {
    return undefined as unknown as T;
  }

  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = null;
    }
  }

  if (!res.ok) {
    const errObj = data as { error?: { code?: string; message?: string } } | null;
    throw new ApiError(
      res.status,
      errObj?.error?.code || 'request_failed',
      errObj?.error?.message || `Request failed with status ${res.status}`
    );
  }

  return data as T;
}

export const api = {
  // Auth
  async register(body: { email: string; username: string; display_name: string; password: string }) {
    const res = await request<{ user: User; csrf_token: string; expires_at: string }>('/api/v1/auth/register', {
      method: 'POST',
      body: JSON.stringify(body),
    });
    setCsrfToken(res.csrf_token);
    return res;
  },

  async login(body: { identifier: string; password: string }) {
    const res = await request<{ user: User; csrf_token: string; expires_at: string }>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify(body),
    });
    setCsrfToken(res.csrf_token);
    return res;
  },

  async logout() {
    await request<{ status: string }>('/api/v1/auth/logout', { method: 'POST' });
    inMemoryCsrf = '';
  },

  async me() {
    const res = await request<{ user: User; csrf_token: string; expires_at: string; max_job_ticks: number }>(
      '/api/v1/auth/me'
    );
    if (res.csrf_token) setCsrfToken(res.csrf_token);
    return res;
  },

  async updateProfile(display_name: string) {
    return request<{ user: User }>('/api/v1/auth/me', {
      method: 'PATCH',
      body: JSON.stringify({ display_name }),
    });
  },

  async changePassword(current_password: string, new_password: string) {
    return request<{ status: string }>('/api/v1/auth/password', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_password }),
    });
  },

  // Universes
  listUniverses(includeArchived = false) {
    return request<{ universes: Universe[] }>(`/api/v1/universes?include_archived=${includeArchived ? 'true' : 'false'}`);
  },

  createUniverse(body: {
    name: string;
    description: string;
    seed: number;
    root_timeline_name?: string;
    initial_config: RuleConfig;
    factions: FactionInput[];
    relationships: RelationshipInput[];
    rules?: SimulationRule[];
  }) {
    return request<{ universe: Universe; root_timeline: Timeline }>('/api/v1/universes', {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },

  getUniverse(id: string) {
    return request<UniverseDetails>(`/api/v1/universes/${id}`);
  },

  updateUniverse(
    id: string,
    body: Partial<{ name: string; description: string; seed: number; initial_config: RuleConfig; is_archived: boolean }>
  ) {
    return request<{ universe: Universe }>(`/api/v1/universes/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    });
  },

  deleteUniverse(id: string) {
    return request<void>(`/api/v1/universes/${id}`, { method: 'DELETE' });
  },

  duplicateUniverse(id: string, name?: string) {
    return request<{ universe: Universe }>(`/api/v1/universes/${id}/duplicate`, {
      method: 'POST',
      body: JSON.stringify(name ? { name } : {}),
    });
  },

  replaceEntities(id: string, factions: FactionInput[], relationships: RelationshipInput[]) {
    return request<UniverseDetails>(`/api/v1/universes/${id}/entities`, {
      method: 'PUT',
      body: JSON.stringify({ factions, relationships }),
    });
  },

  exportUniverse(id: string) {
    return request<unknown>(`/api/v1/universes/${id}/export`);
  },

  importUniverse(doc: unknown) {
    return request<{ universe: Universe }>('/api/v1/universes/import', {
      method: 'POST',
      body: JSON.stringify(doc),
    });
  },

  // Sharing
  listShares(universeId: string) {
    return request<{ shares: UniverseShare[] }>(`/api/v1/universes/${universeId}/shares`);
  },

  createShare(universeId: string, body: { target_identifier?: string; label?: string }) {
    return request<{ share: UniverseShare }>(`/api/v1/universes/${universeId}/shares`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },

  revokeShare(universeId: string, shareId: string) {
    return request<void>(`/api/v1/universes/${universeId}/shares/${shareId}`, { method: 'DELETE' });
  },

  getSharedUniverse(token: string) {
    return request<UniverseDetails>(`/api/v1/shared/${encodeURIComponent(token)}`);
  },

  listSharedSnapshots(token: string, timelineId: string) {
    return request<{ snapshots: SnapshotMetadata[] }>(
      `/api/v1/shared/${encodeURIComponent(token)}/timelines/${timelineId}/snapshots`
    );
  },

  getSharedSnapshot(token: string, timelineId: string, tick: number) {
    return request<{ snapshot: Snapshot }>(
      `/api/v1/shared/${encodeURIComponent(token)}/timelines/${timelineId}/snapshots/${tick}`
    );
  },

  // Timelines
  listTimelines(universeId: string) {
    return request<{ timelines: Timeline[] }>(`/api/v1/universes/${universeId}/timelines`);
  },

  updateTimeline(
    timelineId: string,
    body: { name?: string; description?: string; status?: 'active' | 'archived'; config?: RuleConfig }
  ) {
    return request<{ timeline: Timeline }>(`/api/v1/timelines/${timelineId}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    });
  },

  deleteTimeline(timelineId: string) {
    return request<void>(`/api/v1/timelines/${timelineId}`, { method: 'DELETE' });
  },

  forkTimeline(
    parentTimelineId: string,
    body: { fork_tick: number; name: string; description?: string; config?: RuleConfig }
  ) {
    return request<{ timeline: Timeline }>(`/api/v1/timelines/${parentTimelineId}/fork`, {
      method: 'POST',
      body: JSON.stringify(body),
    });
  },

  simulateTimeline(timelineId: string, ticks: number, asyncRun?: boolean) {
    return request<{ job: SimulationJob; snapshot?: Snapshot | null }>(`/api/v1/timelines/${timelineId}/simulate`, {
      method: 'POST',
      body: JSON.stringify({ ticks, async: asyncRun }),
    });
  },

  replayTimeline(timelineId: string, to_tick?: number) {
    return request<ReplayResult>(`/api/v1/timelines/${timelineId}/replay`, {
      method: 'POST',
      body: JSON.stringify(to_tick !== undefined ? { to_tick } : {}),
    });
  },

  // Snapshots
  listSnapshots(timelineId: string) {
    return request<{ snapshots: SnapshotMetadata[] }>(`/api/v1/timelines/${timelineId}/snapshots`);
  },

  getSnapshot(timelineId: string, tick: number) {
    return request<{ snapshot: Snapshot }>(`/api/v1/timelines/${timelineId}/snapshots/${tick}`);
  },

  // Rules & Events
  listRules(timelineId: string) {
    return request<{ rules: SimulationRule[] }>(`/api/v1/timelines/${timelineId}/rules`);
  },

  createRule(timelineId: string, rule: SimulationRule) {
    return request<{ rule: SimulationRule }>(`/api/v1/timelines/${timelineId}/rules`, {
      method: 'POST',
      body: JSON.stringify(rule),
    });
  },

  deleteRule(timelineId: string, ruleId: string) {
    return request<void>(`/api/v1/timelines/${timelineId}/rules/${ruleId}`, { method: 'DELETE' });
  },

  listEvents(timelineId: string) {
    return request<{ events: TimelineEvent[]; executions: EventExecution[] }>(`/api/v1/timelines/${timelineId}/events`);
  },

  createEvent(timelineId: string, event: TimelineEvent) {
    return request<{ event: TimelineEvent }>(`/api/v1/timelines/${timelineId}/events`, {
      method: 'POST',
      body: JSON.stringify(event),
    });
  },

  deleteEvent(timelineId: string, eventId: string) {
    return request<void>(`/api/v1/timelines/${timelineId}/events/${eventId}`, { method: 'DELETE' });
  },

  // Jobs
  listJobs(timelineId: string) {
    return request<{ jobs: SimulationJob[] }>(`/api/v1/timelines/${timelineId}/jobs`);
  },

  getJob(jobId: string) {
    return request<{ job: SimulationJob }>(`/api/v1/jobs/${jobId}`);
  },

  cancelJob(jobId: string) {
    return request<{ job: SimulationJob }>(`/api/v1/jobs/${jobId}/cancel`, { method: 'POST' });
  },

  // Comparison
  compareTimelines(timeline_ids: string[], tick?: number) {
    return request<ComparisonResult>('/api/v1/compare', {
      method: 'POST',
      body: JSON.stringify(tick !== undefined ? { timeline_ids, tick } : { timeline_ids }),
    });
  },
};

export function subscribeJobStream(
  jobId: string,
  onEvent: (ev: JobProgressEvent) => void,
  onError?: () => void
): () => void {
  const es = new EventSource(`/api/v1/jobs/${jobId}/stream`, { withCredentials: true });
  const handler = (e: MessageEvent) => {
    try {
      const parsed = JSON.parse(e.data) as JobProgressEvent;
      onEvent(parsed);
      if (parsed.status === 'completed' || parsed.status === 'cancelled' || parsed.status === 'failed') {
        es.close();
      }
    } catch {
      // Ignore malformed SSE frame
    }
  };

  for (const name of ['status', 'progress', 'completed', 'cancelled', 'failed']) {
    es.addEventListener(name, handler as EventListener);
  }
  es.onerror = () => {
    es.close();
    if (onError) onError();
  };

  return () => es.close();
}
