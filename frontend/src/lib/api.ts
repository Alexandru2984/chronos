export type User = { id: string; email: string; displayName: string }
export type Universe = { id: string; ownerId: string; name: string; description: string; seed: number; schemaVersion: number; isArchived: boolean; config: any; createdAt: string; updatedAt: string }
export type Faction = { id: string; universeId: string; key: string; name: string; description: string; population: number; food: number; energy: number; materials: number; technology: number; stability: number }
export type Timeline = { id: string; universeId: string; parentTimelineId?: string | null; forkTick?: number | null; name: string; description: string; currentTick: number; status: string; config: any; createdAt: string; updatedAt: string }
export type Snapshot = { id: string; timelineId: string; tick: number; state: any; stateHash: string; createdAt: string }
export type SimEvent = { id: string; timelineId: string; key: string; name: string; description: string; kind: 'scheduled'|'conditional'; trigger: any; effect: any; status: string; scheduledTick?: number | null; executedTick?: number | null }
export type Job = { id: string; timelineId: string; status: string; targetTicks: number; completedTicks: number; startTick: number; finalTick?: number | null; error?: string | null }

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    ...init,
  })
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: any = null
  try { data = text ? JSON.parse(text) : null } catch { data = { error: { message: text } } }
  if (!res.ok) {
    const msg = data?.error?.message || data?.message || `Request failed (${res.status})`
    throw new Error(msg)
  }
  return data as T
}

export const api = {
  register: (body: {email:string; password:string; displayName:string}) => req<{user:User}>('/api/v1/auth/register', {method:'POST', body: JSON.stringify(body)}),
  login: (body: {email:string; password:string}) => req<{user:User}>('/api/v1/auth/login', {method:'POST', body: JSON.stringify(body)}),
  logout: () => req<void>('/api/v1/auth/logout', {method:'POST'}),
  me: () => req<{user:User}>('/api/v1/auth/me'),
  listUniverses: () => req<{universes:Universe[]}>('/api/v1/universes'),
  createUniverse: (body: any) => req<{universe:Universe; rootTimeline:Timeline}>('/api/v1/universes', {method:'POST', body: JSON.stringify(body)}),
  getUniverse: (id: string) => req<{universe:Universe; factions:Faction[] }>(`/api/v1/universes/${id}`),
  patchUniverse: (id: string, body: any) => req<{universe:Universe}>(`/api/v1/universes/${id}`, {method:'PATCH', body: JSON.stringify(body)}),
  deleteUniverse: (id: string) => req<void>(`/api/v1/universes/${id}`, {method:'DELETE'}),
  listTimelines: (universeId: string) => req<{timelines:Timeline[]}>(`/api/v1/universes/${universeId}/timelines`),
  createTimeline: (universeId: string, body: any) => req<{timeline:Timeline}>(`/api/v1/universes/${universeId}/timelines`, {method:'POST', body: JSON.stringify(body)}),
  getTimeline: (id: string) => req<{timeline:Timeline}>(`/api/v1/timelines/${id}`),
  patchTimeline: (id: string, body: any) => req<{timeline:Timeline}>(`/api/v1/timelines/${id}`, {method:'PATCH', body: JSON.stringify(body)}),
  deleteTimeline: (id: string) => req<void>(`/api/v1/timelines/${id}`, {method:'DELETE'}),
  forkTimeline: (id: string, body: any) => req<{timeline:Timeline}>(`/api/v1/timelines/${id}/fork`, {method:'POST', body: JSON.stringify(body)}),
  simulate: (id: string, body: {ticks:number}) => req<{job:Job}>(`/api/v1/timelines/${id}/simulate`, {method:'POST', body: JSON.stringify(body)}),
  listSnapshots: (id: string) => req<{snapshots:Snapshot[]}>(`/api/v1/timelines/${id}/snapshots`),
  getSnapshot: (id: string, tick: number) => req<{snapshot:Snapshot}>(`/api/v1/timelines/${id}/snapshots/${tick}`),
  listEvents: (id: string) => req<{events:SimEvent[]}>(`/api/v1/timelines/${id}/events`),
  createEvent: (id: string, body: any) => req<{event:SimEvent}>(`/api/v1/timelines/${id}/events`, {method:'POST', body: JSON.stringify(body)}),
  listFactions: (timelineId: string) => req<{factions:Faction[]}>(`/api/v1/timelines/${timelineId}/factions`),
  getJob: (id: string) => req<{job:Job}>(`/api/v1/jobs/${id}`),
  cancelJob: (id: string) => req<any>(`/api/v1/jobs/${id}/cancel`, {method:'POST'}),
  compare: (body: {leftTimelineId:string; rightTimelineId:string; tick:number}) => req<any>('/api/v1/compare', {method:'POST', body: JSON.stringify(body)}),
  exportUniverse: (id: string) => req<any>(`/api/v1/universes/${id}/export`),
  importUniverse: (body: any) => req<any>('/api/v1/universes/import', {method:'POST', body: JSON.stringify(body)}),
}
