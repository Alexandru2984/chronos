export interface Modifiers {
  food: number;
  energy: number;
  materials: number;
}

export interface Faction {
  id: string;
  name: string;
  description?: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: Modifiers;
  consumption_modifiers: Modifiers;
}

export interface Relationship {
  source_faction_id: string;
  target_faction_id: string;
  score: number;
  status: 'cooperation' | 'hostility' | 'neutral';
}

export type Comparator = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'ne';

export interface Predicate {
  op?: 'AND' | 'OR';
  comparator?: Comparator;
  field?: string;
  value?: number;
  conditions?: Predicate[];
}

export interface Effect {
  target_faction_id?: string;
  source_faction_id?: string;
  destination_faction_id?: string;
  resource: 'food' | 'energy' | 'materials' | 'population' | 'technology' | 'stability' | 'relationship';
  delta: number;
}

export interface ConditionalRule {
  id: string;
  name: string;
  priority: number;
  once: boolean;
  predicate: Predicate;
  effects: Effect[];
}

export interface Rules {
  food_production_per_population: number;
  food_consumption_per_population: number;
  energy_production_per_population: number;
  energy_consumption_per_population: number;
  materials_production_per_ten_population: number;
  population_growth_basis_points: number;
  shortage_population_decline_basis_points: number;
  shortage_stability_penalty: number;
  normal_stability_recovery: number;
  technology_production_bonus_per_point_bps: number;
  technology_stability_bonus_per_point_bps: number;
  conditional_rules: ConditionalRule[];
}

export interface EventTrigger {
  type: 'scheduled' | 'conditional';
  tick?: number;
  predicate?: Predicate;
  once?: boolean;
}

export interface TimelineEvent {
  id: string;
  name: string;
  description?: string;
  trigger: EventTrigger;
  effects: Effect[];
  status?: 'pending' | 'executed';
  execution_tick?: number;
}

export interface SimulationState {
  schema_version: number;
  tick: number;
  rng_state: string;
  factions: Faction[];
  relationships: Relationship[];
  executed_event_ids: string[];
}

export interface Snapshot {
  timeline_id: string;
  tick: number;
  state: SimulationState;
  state_hash: string;
  created_at: string;
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_timeline_id: string | null;
  fork_tick: number;
  name: string;
  description: string;
  current_tick: number;
  status: 'active' | 'archived';
  rules: Rules;
  events?: TimelineEvent[];
  head_hash?: string;
  universe_name?: string;
  created_at: string;
  updated_at: string;
}

export interface Share {
  user_id: string;
  email: string;
  display_name: string;
  permission: 'read';
  created_at: string;
}

export interface UniverseDefinition {
  name: string;
  description: string;
  seed: number;
  factions: Faction[];
  relationships: Relationship[];
  rules: Rules;
  events: TimelineEvent[];
}

export interface Universe extends UniverseDefinition {
  id: string;
  owner_id: string;
  schema_version: number;
  archived: boolean;
  created_at: string;
  updated_at: string;
  access: 'owner' | 'read';
  timelines: Timeline[];
  shares?: Share[];
  faction_count?: number;
  timeline_count?: number;
}

export interface User {
  id: string;
  email: string;
  display_name: string;
  created_at: string;
  updated_at: string;
}

export interface SimulationJob {
  id: string;
  timeline_id: string;
  user_id: string;
  from_tick: number;
  target_tick: number;
  status: 'queued' | 'running' | 'completed' | 'failed' | 'cancelled';
  progressed_ticks: number;
  last_hash: string;
  error_message?: string;
  created_at: string;
  started_at?: string;
  finished_at?: string;
}

export interface JobProgress {
  job_id: string;
  timeline_id: string;
  status: SimulationJob['status'];
  tick: number;
  target_tick: number;
  progressed_ticks: number;
  state_hash: string;
  error_message?: string;
  timestamp: number;
}

export interface EventExecution {
  id: number;
  timeline_id: string;
  tick: number;
  event_id: string;
  event_name: string;
  source: string;
  effects: Effect[];
  created_at: string;
}

export interface MetricDiff {
  faction_id: string;
  faction_name: string;
  metric: string;
  base: number;
  other: number;
  absolute: number;
  percent: number | null;
}

export interface EventDifference {
  event_id: string;
  event_name: string;
  base_tick: number | null;
  other_tick: number | null;
}

export interface PairwiseComparison {
  base_timeline_id: string;
  other_timeline_id: string;
  compared_tick: number;
  divergence_tick: number | null;
  metrics: MetricDiff[];
  events: EventDifference[];
}

export interface SeriesPoint {
  tick: number;
  timeline_id: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

export interface ComparisonResult {
  compared_tick: number;
  timelines: Array<{
    id: string;
    name: string;
    current_tick: number;
    snapshots: Array<{ tick: number; state_hash: string; state: SimulationState }>;
    events: Array<{ event_id: string; event_name: string; tick: number; source: string }>;
  }>;
  pairs: PairwiseComparison[];
  series: SeriesPoint[];
}

export interface ExportDocument {
  format: 'chronos-universe';
  version: 1;
  universe: UniverseDefinition;
  timelines: unknown[];
}
