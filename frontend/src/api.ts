export interface User {
  id: string;
  email: string;
  display_name: string;
  created_at?: string;
}

export interface Universe {
  id: string;
  owner_id: string;
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  archived: boolean;
  role?: string;
  created_at?: string;
  updated_at?: string;
}

export interface Faction {
  id: string;
  universe_id?: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifier_bps: number;
  consumption_modifier_bps: number;
}

export interface Relationship {
  id: string;
  source_faction_id: string;
  target_faction_id: string;
  score: number;
  status: string;
}

export interface Condition {
  field: string;
  faction_id?: string;
  target_faction_id?: string;
  op: string;
  value: number;
}

export interface Predicate {
  logic: string;
  conditions: Condition[];
}

export interface RateEffect {
  field: string;
  delta: number;
}

export interface ConditionalRule {
  id: string;
  priority: number;
  predicate: Predicate;
  effects: RateEffect[];
}

export interface Rules {
  food_production_per_pop: number;
  food_consumption_per_pop: number;
  energy_production_per_pop: number;
  energy_consumption_per_pop: number;
  materials_divisor: number;
  growth_bps: number;
  decline_bps: number;
  shortage_stability_penalty: number;
  stability_recovery: number;
  technology_growth: number;
  conditional_rules: ConditionalRule[];
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_id: string | null;
  fork_tick: number;
  name: string;
  description: string;
  current_tick: number;
  status: string;
  rules: Rules;
}

export interface EventEffect {
  field: string;
  faction_id: string;
  target_faction_id?: string;
  delta: number;
}

export interface SimEvent {
  id: string;
  name: string;
  description: string;
  kind: "scheduled" | "conditional";
  priority: number;
  enabled: boolean;
  trigger: { tick?: number; predicate?: Predicate };
  effects: EventEffect[];
  executions?: { event_id: string; tick: number }[];
}

export interface FactionState {
  id: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifier_bps: number;
  consumption_modifier_bps: number;
}

export interface SimState {
  tick: number;
  factions: FactionState[];
  relationships: { source_faction_id: string; target_faction_id: string; score: number; status: string }[];
}

export interface Snapshot {
  timeline_id: string;
  tick: number;
  state: SimState;
  state_hash: string;
}

export interface Job {
  id: string;
  timeline_id: string;
  status: string;
  from_tick: number;
  requested_ticks: number;
  completed_ticks: number;
  error?: string;
}

export interface CompareField {
  a: number;
  b: number;
  diff: number;
  pct: number | null;
}

export interface CompareResult {
  a: { timeline_id: string; name: string; tick: number; state_hash: string };
  b: { timeline_id: string; name: string; tick: number; state_hash: string };
  factions: { faction_id: string; name: string; fields: Record<string, CompareField> }[];
  events_executed: { a: number; b: number };
  divergence_tick: number | null;
}

export const defaultRules = (): Rules => ({
  food_production_per_pop: 2,
  food_consumption_per_pop: 1,
  energy_production_per_pop: 1,
  energy_consumption_per_pop: 1,
  materials_divisor: 10,
  growth_bps: 100,
  decline_bps: 200,
  shortage_stability_penalty: 20,
  stability_recovery: 5,
  technology_growth: 0,
  conditional_rules: [],
});

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    credentials: "include",
    headers: body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? (JSON.parse(text) as unknown) : null;
  } catch {
    data = null;
  }
  if (!res.ok) {
    const errObj = (data as { error?: { code?: string; message?: string } } | null)?.error;
    throw new ApiError(res.status, errObj?.code ?? "error", errObj?.message ?? `Request failed (${res.status})`);
  }
  return data as T;
}

export const api = {
  register: (email: string, password: string, display_name: string) =>
    request<User>("POST", "/api/v1/auth/register", { email, password, display_name }),
  login: (email: string, password: string) => request<User>("POST", "/api/v1/auth/login", { email, password }),
  logout: () => request<{ status: string }>("POST", "/api/v1/auth/logout"),
  me: () => request<User>("GET", "/api/v1/auth/me"),
  updateMe: (display_name: string, new_password?: string) =>
    request<User>("PATCH", "/api/v1/auth/me", { display_name, new_password }),

  listUniverses: () => request<{ universes: Universe[] }>("GET", "/api/v1/universes"),
  createUniverse: (body: unknown) =>
    request<{ universe: Universe; timeline_id: string }>("POST", "/api/v1/universes", body),
  getUniverse: (id: string) => request<Universe>("GET", `/api/v1/universes/${id}`),
  updateUniverse: (id: string, body: Record<string, unknown>) =>
    request<Universe>("PATCH", `/api/v1/universes/${id}`, body),
  deleteUniverse: (id: string) => request<{ status: string }>("DELETE", `/api/v1/universes/${id}?confirm=true`),
  duplicateUniverse: (id: string, name?: string) =>
    request<{ universe: Universe; timeline_id: string }>("POST", `/api/v1/universes/${id}/duplicate`, { name }),

  listFactions: (uid: string) => request<{ factions: Faction[] }>("GET", `/api/v1/universes/${uid}/factions`),
  createFaction: (uid: string, f: Partial<Faction>) =>
    request<Faction>("POST", `/api/v1/universes/${uid}/factions`, f),
  updateFaction: (uid: string, fid: string, f: Partial<Faction>) =>
    request<Faction>("PATCH", `/api/v1/universes/${uid}/factions/${fid}`, f),
  deleteFaction: (uid: string, fid: string) =>
    request<{ status: string }>("DELETE", `/api/v1/universes/${uid}/factions/${fid}`),

  listRelationships: (uid: string) =>
    request<{ relationships: Relationship[] }>("GET", `/api/v1/universes/${uid}/relationships`),
  createRelationship: (uid: string, body: { source_faction_id: string; target_faction_id: string; score: number }) =>
    request<Relationship>("POST", `/api/v1/universes/${uid}/relationships`, body),
  deleteRelationship: (uid: string, rid: string) =>
    request<{ status: string }>("DELETE", `/api/v1/universes/${uid}/relationships/${rid}`),

  listShares: (uid: string) => request<{ shares: User[] }>("GET", `/api/v1/universes/${uid}/shares`),
  addShare: (uid: string, email: string) =>
    request<{ status: string }>("POST", `/api/v1/universes/${uid}/shares`, { email, permission: "read" }),
  removeShare: (uid: string, userId: string) =>
    request<{ status: string }>("DELETE", `/api/v1/universes/${uid}/shares/${userId}`),

  listTimelines: (uid: string) => request<{ timelines: Timeline[] }>("GET", `/api/v1/universes/${uid}/timelines`),
  createTimeline: (uid: string, body: { name: string; description?: string; rules?: Rules }) =>
    request<Timeline>("POST", `/api/v1/universes/${uid}/timelines`, body),
  getTimeline: (id: string) => request<Timeline>("GET", `/api/v1/timelines/${id}`),
  updateTimeline: (id: string, body: Record<string, unknown>) =>
    request<Timeline>("PATCH", `/api/v1/timelines/${id}`, body),
  deleteTimeline: (id: string) => request<{ status: string }>("DELETE", `/api/v1/timelines/${id}?confirm=true`),
  forkTimeline: (id: string, name: string, fork_tick: number, description = "") =>
    request<Timeline>("POST", `/api/v1/timelines/${id}/fork`, { name, fork_tick, description }),
  simulate: (id: string, ticks: number) => request<Job>("POST", `/api/v1/timelines/${id}/simulate`, { ticks }),
  replay: (id: string, toTick: number) =>
    request<{ match: boolean; computed_hash: string; stored_hash: string; state: SimState }>(
      "POST",
      `/api/v1/timelines/${id}/replay`,
      { to_tick: toTick },
    ),

  listSnapshots: (tid: string) =>
    request<{ snapshots: { tick: number; state_hash: string }[] }>("GET", `/api/v1/timelines/${tid}/snapshots`),
  listSnapshotsFull: (tid: string) =>
    request<{ snapshots: Snapshot[] }>("GET", `/api/v1/timelines/${tid}/snapshots?full=1`),
  getSnapshot: (tid: string, tick: number) =>
    request<Snapshot>("GET", `/api/v1/timelines/${tid}/snapshots/${tick}`),

  listEvents: (tid: string) => request<{ events: SimEvent[] }>("GET", `/api/v1/timelines/${tid}/events`),
  createEvent: (tid: string, ev: Omit<SimEvent, "id">) =>
    request<SimEvent>("POST", `/api/v1/timelines/${tid}/events`, ev),
  updateEvent: (tid: string, eid: string, ev: SimEvent) =>
    request<SimEvent>("PATCH", `/api/v1/timelines/${tid}/events/${eid}`, ev),
  deleteEvent: (tid: string, eid: string) =>
    request<{ status: string }>("DELETE", `/api/v1/timelines/${tid}/events/${eid}`),

  getJob: (id: string) => request<Job>("GET", `/api/v1/jobs/${id}`),
  cancelJob: (id: string) => request<Job>("POST", `/api/v1/jobs/${id}/cancel`),
  compare: (a: string, b: string) =>
    request<CompareResult>("POST", "/api/v1/compare", { timeline_a: a, timeline_b: b }),
  exportUniverse: (uid: string) => request<unknown>("GET", `/api/v1/universes/${uid}/export`),
  importUniverse: (doc: unknown) =>
    request<{ universe: Universe; timeline_id: string }>("POST", "/api/v1/universes/import", doc),
};

/** Format a compare pct value safely (null when denominator was zero). */
export function formatPct(pct: number | null): string {
  if (pct === null || !Number.isFinite(pct)) return "—";
  return `${pct >= 0 ? "+" : ""}${pct.toFixed(1)}%`;
}
