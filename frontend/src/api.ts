import type { Job, RulesWrapper, SimEvent, SimulationState, Snapshot, Timeline, Universe, User } from './types';

async function request<T>(path: string, opts: RequestInit = {}): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts,
  });
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: any = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  if (!res.ok) {
    const msg = data?.error?.message || data?.message || `Request failed (${res.status})`;
    const err: any = new Error(msg);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data as T;
}

export const api = {
  me: () => request<{user: User}>('/api/v1/auth/me'),
  register: (body: {email:string; display_name:string; password:string}) => request<{user:User}>('/api/v1/auth/register', {method:'POST', body: JSON.stringify(body)}),
  login: (body: {email:string; password:string}) => request<{user:User}>('/api/v1/auth/login', {method:'POST', body: JSON.stringify(body)}),
  logout: () => request<{status:string}>('/api/v1/auth/logout', {method:'POST'}),

  listUniverses: () => request<{universes: Universe[]}>('/api/v1/universes'),
  createUniverse: (body: any) => request<{universe: Universe; root_timeline: Timeline}>('/api/v1/universes', {method:'POST', body: JSON.stringify(body)}),
  getUniverse: (id: string) => request<{universe: Universe}>(`/api/v1/universes/${id}`),
  patchUniverse: (id: string, body: any) => request<{universe: Universe}>(`/api/v1/universes/${id}`, {method:'PATCH', body: JSON.stringify(body)}),
  deleteUniverse: (id: string) => request<{status:string}>(`/api/v1/universes/${id}`, {method:'DELETE'}),
  duplicateUniverse: (id: string) => request<{universe: Universe}>(`/api/v1/universes/${id}/duplicate`, {method:'POST'}),
  exportUniverse: (id: string) => request<any>(`/api/v1/universes/${id}/export`),
  importUniverse: (doc: any) => request<{universe_id:string}>('/api/v1/universes/import', {method:'POST', body: JSON.stringify(doc)}),
  shareUniverse: (id: string, body: {email:string; permission:string}) => request<any>(`/api/v1/universes/${id}/share`, {method:'POST', body: JSON.stringify(body)}),
  listShares: (id: string) => request<{shares:any[]}>(`/api/v1/universes/${id}/shares`),

  listTimelines: (universeId: string) => request<{timelines: Timeline[]}>(`/api/v1/universes/${universeId}/timelines`),
  createTimeline: (universeId: string, body: any) => request<{timeline: Timeline}>(`/api/v1/universes/${universeId}/timelines`, {method:'POST', body: JSON.stringify(body)}),
  getTimeline: (id: string) => request<{timeline: Timeline}>(`/api/v1/timelines/${id}`),
  patchTimeline: (id: string, body: any) => request<{timeline: Timeline}>(`/api/v1/timelines/${id}`, {method:'PATCH', body: JSON.stringify(body)}),
  deleteTimeline: (id: string) => request<{status:string}>(`/api/v1/timelines/${id}`, {method:'DELETE'}),
  forkTimeline: (id: string, body: {name:string; description?:string; fork_tick:number}) => request<{timeline: Timeline}>(`/api/v1/timelines/${id}/fork`, {method:'POST', body: JSON.stringify(body)}),
  simulate: (id: string, ticks: number) => request<{job: Job}>(`/api/v1/timelines/${id}/simulate`, {method:'POST', body: JSON.stringify({ticks})}),
  listSnapshots: (id: string) => request<{snapshots: Snapshot[]}>(`/api/v1/timelines/${id}/snapshots?include_state=true`),
  getSnapshot: (id: string, tick: number) => request<{snapshot: Snapshot}>(`/api/v1/timelines/${id}/snapshots/${tick}`),
  listEvents: (id: string) => request<{events: SimEvent[]}>(`/api/v1/timelines/${id}/events`),
  createEvent: (id: string, body: any) => request<{event: SimEvent}>(`/api/v1/timelines/${id}/events`, {method:'POST', body: JSON.stringify(body)}),

  getJob: (id: string) => request<{job: Job}>(`/api/v1/jobs/${id}`),
  cancelJob: (id: string) => request<{job: Job}>(`/api/v1/jobs/${id}/cancel`, {method:'POST'}),
  compare: (body: {timeline_a:string; timeline_b:string; tick?:number}) => request<any>('/api/v1/compare', {method:'POST', body: JSON.stringify(body)}),
};
