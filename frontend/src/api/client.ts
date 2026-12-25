import type {
  AuthResponse,
  ComparisonResult,
  EventExecutionRecord,
  InitialUniverseConfig,
  JobProgressEvent,
  ReplayVerification,
  RuleSet,
  SimulationJob,
  Snapshot,
  SnapshotSummary,
  Timeline,
  TimelineEvent,
  Universe,
  UniverseExportDocument,
  UniverseShare,
  User,
} from '../types/models';

export class ApiError extends Error {
  public readonly status: number;
  public readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

let csrfTokenMemory = '';

export function setCsrfToken(token: string): void {
  csrfTokenMemory = token;
}

function readCsrfCookie(): string {
  if (typeof document === 'undefined') return '';
  const match = document.cookie.match(/(?:^|;\s*)chronos_csrf=([^;]+)/);
  return match ? decodeURIComponent(match[1]) : '';
}

function getEffectiveCsrfToken(): string {
  return csrfTokenMemory || readCsrfCookie();
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
  };
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (['POST', 'PATCH', 'PUT', 'DELETE'].includes(method.toUpperCase())) {
    const csrf = getEffectiveCsrfToken();
    if (csrf) {
      headers['X-CSRF-Token'] = csrf;
    }
  }

  const res = await fetch(path, {
    method,
    headers,
    credentials: 'same-origin',
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = null;
    }
  }

  if (!res.ok) {
    const errObj = parsed as { error?: { code?: string; message?: string } } | null;
    const code = errObj?.error?.code ?? 'http_error';
    const message = errObj?.error?.message ?? `Request failed with status ${res.status}`;
    throw new ApiError(res.status, code, message);
  }

  return parsed as T;
}

export const api = {
  // Authentication & User Settings
  async register(input: {
    email: string;
    username: string;
    display_name?: string;
    password: string;
  }): Promise<AuthResponse> {
    const res = await request<AuthResponse>('POST', '/api/v1/auth/register', input);
    setCsrfToken(res.csrf_token);
    return res;
  },

  async login(input: { identifier: string; password: string }): Promise<AuthResponse> {
    const res = await request<AuthResponse>('POST', '/api/v1/auth/login', input);
    setCsrfToken(res.csrf_token);
    return res;
  },

  async logout(): Promise<void> {
    await request('POST', '/api/v1/auth/logout');
    setCsrfToken('');
  },

  async me(): Promise<AuthResponse> {
    const res = await request<AuthResponse>('GET', '/api/v1/auth/me');
    setCsrfToken(res.csrf_token);
    return res;
  },

  async updateProfile(input: { display_name?: string; theme?: 'dark' | 'light' }): Promise<User> {
    const res = await request<{ user: User }>('PATCH', '/api/v1/auth/me', input);
    return res.user;
  },

  async changePassword(input: { current_password: string; new_password: string }): Promise<void> {
    await request('POST', '/api/v1/auth/password', input);
  },

  // Universes
  async listUniverses(includeArchived = false): Promise<Universe[]> {
    const q = includeArchived ? '?include_archived=true' : '';
    const res = await request<{ universes: Universe[] }>('GET', `/api/v1/universes${q}`);
    return res.universes;
  },

  async createUniverse(input: {
    name: string;
    description: string;
    seed: number;
    root_timeline_name?: string;
    initial_config: InitialUniverseConfig;
  }): Promise<{ universe: Universe; root_timeline: Timeline }> {
    return request('POST', '/api/v1/universes', input);
  },

  async getUniverse(id: string): Promise<Universe> {
    const res = await request<{ universe: Universe }>('GET', `/api/v1/universes/${id}`);
    return res.universe;
  },

  async updateUniverse(
    id: string,
    input: {
      name?: string;
      description?: string;
      seed?: number;
      is_archived?: boolean;
      is_shared_public?: boolean;
      initial_config?: InitialUniverseConfig;
    }
  ): Promise<Universe> {
    const res = await request<{ universe: Universe }>('PATCH', `/api/v1/universes/${id}`, input);
    return res.universe;
  },

  async duplicateUniverse(id: string, name?: string): Promise<{ universe: Universe; root_timeline: Timeline }> {
    return request('POST', `/api/v1/universes/${id}/duplicate`, { name: name ?? '' });
  },

  async deleteUniverse(id: string): Promise<void> {
    await request('DELETE', `/api/v1/universes/${id}`);
  },

  async listShares(universeId: string): Promise<UniverseShare[]> {
    const res = await request<{ shares: UniverseShare[] }>('GET', `/api/v1/universes/${universeId}/shares`);
    return res.shares;
  },

  async addShare(universeId: string, identifier: string): Promise<UniverseShare> {
    const res = await request<{ share: UniverseShare }>('POST', `/api/v1/universes/${universeId}/shares`, {
      identifier,
    });
    return res.share;
  },

  async removeShare(universeId: string, shareId: string): Promise<void> {
    await request('DELETE', `/api/v1/universes/${universeId}/shares/${shareId}`);
  },

  async exportUniverse(universeId: string): Promise<UniverseExportDocument> {
    return request<UniverseExportDocument>('GET', `/api/v1/universes/${universeId}/export`);
  },

  async importUniverse(doc: unknown): Promise<Universe> {
    const res = await request<{ universe: Universe }>('POST', '/api/v1/universes/import', doc);
    return res.universe;
  },

  // Timelines & Branching
  async listTimelines(universeId: string): Promise<Timeline[]> {
    const res = await request<{ timelines: Timeline[] }>('GET', `/api/v1/universes/${universeId}/timelines`);
    return res.timelines;
  },

  async createRootTimeline(
    universeId: string,
    input: { name: string; description: string; rules?: RuleSet }
  ): Promise<Timeline> {
    const res = await request<{ timeline: Timeline }>('POST', `/api/v1/universes/${universeId}/timelines`, input);
    return res.timeline;
  },

  async getTimeline(timelineId: string): Promise<{ timeline: Timeline; access_role: 'owner' | 'viewer' }> {
    return request('GET', `/api/v1/timelines/${timelineId}`);
  },

  async updateTimeline(
    timelineId: string,
    input: { name?: string; description?: string; status?: 'active' | 'archived'; rules?: RuleSet }
  ): Promise<Timeline> {
    const res = await request<{ timeline: Timeline }>('PATCH', `/api/v1/timelines/${timelineId}`, input);
    return res.timeline;
  },

  async deleteTimeline(timelineId: string): Promise<void> {
    await request('DELETE', `/api/v1/timelines/${timelineId}`);
  },

  async forkTimeline(
    parentTimelineId: string,
    input: {
      name: string;
      description: string;
      fork_tick: number;
      rules_override?: RuleSet;
      initial_events?: TimelineEvent[];
    }
  ): Promise<Timeline> {
    const res = await request<{ timeline: Timeline }>('POST', `/api/v1/timelines/${parentTimelineId}/fork`, input);
    return res.timeline;
  },

  // Simulation, Replay & Jobs
  async simulateTimeline(timelineId: string, ticks: number, sync = false): Promise<SimulationJob> {
    const res = await request<{ job: SimulationJob }>('POST', `/api/v1/timelines/${timelineId}/simulate`, {
      ticks,
      sync,
    });
    return res.job;
  },

  async verifyReplay(timelineId: string): Promise<ReplayVerification> {
    const res = await request<{ verification: ReplayVerification }>('POST', `/api/v1/timelines/${timelineId}/replay`);
    return res.verification;
  },

  async getJob(jobId: string): Promise<SimulationJob> {
    const res = await request<{ job: SimulationJob }>('GET', `/api/v1/jobs/${jobId}`);
    return res.job;
  },

  async cancelJob(jobId: string): Promise<SimulationJob> {
    const res = await request<{ job: SimulationJob }>('POST', `/api/v1/jobs/${jobId}/cancel`);
    return res.job;
  },

  subscribeJobStream(
    jobId: string,
    onUpdate: (ev: JobProgressEvent) => void,
    onStreamClosed?: () => void
  ): () => void {
    const es = new EventSource(`/api/v1/jobs/${jobId}/stream`, { withCredentials: true });
    const handleFrame = (msg: MessageEvent<string>) => {
      try {
        const parsed = JSON.parse(msg.data) as JobProgressEvent;
        onUpdate(parsed);
        if (['completed', 'cancelled', 'failed'].includes(parsed.job.status)) {
          es.close();
          onStreamClosed?.();
        }
      } catch {
        // ignore malformed frame
      }
    };
    es.addEventListener('progress', handleFrame);
    es.addEventListener('completed', handleFrame);
    es.addEventListener('cancelled', handleFrame);
    es.addEventListener('failed', handleFrame);
    es.onerror = () => {
      es.close();
      onStreamClosed?.();
    };
    return () => es.close();
  },

  // Snapshots
  async listSnapshots(timelineId: string): Promise<SnapshotSummary[]> {
    const res = await request<{ snapshots: SnapshotSummary[] }>('GET', `/api/v1/timelines/${timelineId}/snapshots`);
    return res.snapshots;
  },

  async getSnapshotAtTick(timelineId: string, tick: number): Promise<Snapshot> {
    const res = await request<{ snapshot: Snapshot }>('GET', `/api/v1/timelines/${timelineId}/snapshots/${tick}`);
    return res.snapshot;
  },

  // Events
  async listEvents(timelineId: string): Promise<{ events: TimelineEvent[]; executions: EventExecutionRecord[] }> {
    return request('GET', `/api/v1/timelines/${timelineId}/events`);
  },

  async createEvent(timelineId: string, ev: TimelineEvent): Promise<TimelineEvent> {
    const res = await request<{ event: TimelineEvent }>('POST', `/api/v1/timelines/${timelineId}/events`, ev);
    return res.event;
  },

  async deleteEvent(timelineId: string, eventId: string): Promise<void> {
    await request('DELETE', `/api/v1/timelines/${timelineId}/events/${eventId}`);
  },

  // Comparison
  async compareTimelines(timelineIds: string[], atTick?: number): Promise<ComparisonResult> {
    const payload: { timeline_ids: string[]; at_tick?: number } = {
      timeline_ids: timelineIds,
    };
    if (atTick !== undefined) {
      payload.at_tick = atTick;
    }
    return request<ComparisonResult>('POST', '/api/v1/compare', payload);
  },
};
