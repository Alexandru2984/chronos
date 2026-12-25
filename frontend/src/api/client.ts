const BASE = '/api/v1'
let token = localStorage.getItem('chronos_token') || ''
export function setToken(t: string) { token = t; localStorage.setItem('chronos_token', t) }
export function getToken() { return token }
export function clearToken() { token = ''; localStorage.removeItem('chronos_token') }

async function req(path: string, opts: RequestInit = {}) {
  const headers: Record<string, string> = { 'Content-Type': 'application/json', ...(opts.headers as any) }
  if (token) headers['Authorization'] = 'Bearer ' + token
  const res = await fetch(BASE + path, { ...opts, headers, credentials: 'include' })
  const text = await res.text()
  let data: any = null
  try { data = text ? JSON.parse(text) : null } catch { data = text }
  if (!res.ok) throw new Error(data?.error || res.statusText)
  return data
}

export const api = {
  register: (b: any) => req('/auth/register', { method: 'POST', body: JSON.stringify(b) }),
  login: (b: any) => req('/auth/login', { method: 'POST', body: JSON.stringify(b) }),
  logout: () => req('/auth/logout', { method: 'POST' }),
  me: () => req('/auth/me'),
  listUniverses: () => req('/universes'),
  getUniverse: (id: string) => req('/universes/' + id),
  createUniverse: (b: any) => req('/universes', { method: 'POST', body: JSON.stringify(b) }),
  updateUniverse: (id: string, b: any) => req('/universes/' + id, { method: 'PATCH', body: JSON.stringify(b) }),
  deleteUniverse: (id: string) => req('/universes/' + id, { method: 'DELETE' }),
  duplicateUniverse: (id: string) => req('/universes/' + id + '/duplicate', { method: 'POST' }),
  archiveUniverse: (id: string) => req('/universes/' + id + '/archive', { method: 'POST' }),
  restoreUniverse: (id: string) => req('/universes/' + id + '/restore', { method: 'POST' }),
  listTimelines: (uid: string) => req('/universes/' + uid + '/timelines'),
  createFaction: (uid: string, b: any) => req('/universes/' + uid + '/factions', { method: 'POST', body: JSON.stringify(b) }),
  updateFaction: (uid: string, fid: string, b: any) => req('/universes/' + uid + '/factions/' + fid, { method: 'PATCH', body: JSON.stringify(b) }),
  deleteFaction: (uid: string, fid: string) => req('/universes/' + uid + '/factions/' + fid, { method: 'DELETE' }),
  listRelationships: (uid: string) => req('/universes/' + uid + '/relationships'),
  createRelationship: (uid: string, b: any) => req('/universes/' + uid + '/relationships', { method: 'POST', body: JSON.stringify(b) }),
  updateRelationship: (uid: string, rid: string, b: any) => req('/universes/' + uid + '/relationships/' + rid, { method: 'PATCH', body: JSON.stringify(b) }),
  deleteRelationship: (uid: string, rid: string) => req('/universes/' + uid + '/relationships/' + rid, { method: 'DELETE' }),
  getTimeline: (id: string) => req('/timelines/' + id),
  updateTimeline: (id: string, b: any) => req('/timelines/' + id, { method: 'PATCH', body: JSON.stringify(b) }),
  deleteTimeline: (id: string) => req('/timelines/' + id, { method: 'DELETE' }),
  forkTimeline: (id: string, b: any) => req('/timelines/' + id + '/fork', { method: 'POST', body: JSON.stringify(b) }),
  simulate: (id: string, b: any) => req('/timelines/' + id + '/simulate', { method: 'POST', body: JSON.stringify(b) }),
  listSnapshots: (id: string) => req('/timelines/' + id + '/snapshots'),
  getSnapshot: (id: string, tick: number) => req('/timelines/' + id + '/snapshots/' + tick),
  listEvents: (id: string) => req('/timelines/' + id + '/events'),
  createEvent: (id: string, b: any) => req('/timelines/' + id + '/events', { method: 'POST', body: JSON.stringify(b) }),
  getJob: (id: string) => req('/jobs/' + id),
  cancelJob: (id: string) => req('/jobs/' + id + '/cancel', { method: 'POST' }),
  compare: (b: any) => req('/compare', { method: 'POST', body: JSON.stringify(b) }),
  exportUniverse: (id: string) => req('/universes/' + id + '/export'),
  importUniverse: (b: any) => req('/universes/import', { method: 'POST', body: JSON.stringify(b) }),
  listShares: (id: string) => req('/universes/' + id + '/shares'),
  createShare: (id: string, b: any) => req('/universes/' + id + '/shares', { method: 'POST', body: JSON.stringify(b) }),
}
