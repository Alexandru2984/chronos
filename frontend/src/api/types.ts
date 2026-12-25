export interface User {
  id: string;
  email: string;
  display_name: string;
  created_at: string;
  updated_at: string;
}

export interface Modifiers {
  food: number;
  energy: number;
  materials: number;
}

export interface Faction {
  id: string;
  universe_id: string;
  stable_id: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: Modifiers;
  consumption_modifiers: Modifiers;
  position: number;
  created_at: string;
  updated_at: string;
}

export interface FactionInput {
  stable_id: string;
  name: string;
  description: string;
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
  id: string;
  universe_id: string;
  source_faction_id: string;
  target_faction_id: string;
  source: string;
  target: string;
  score: number;
  status: string;
  created_at: string;
  updated_at: string;
}

export interface RelationshipInput {
  source: string;
  target: string;
  score: number;
}

export type ConditionOperator = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'neq';

export interface Condition {
  type: 'comparison' | 'group';
  operator?: ConditionOperator | 'and' | 'or';
  metric?: string;
  faction_id?: string;
  source?: string;
  target?: string;
  quantifier?: 'any' | 'all';
  value?: number;
  conditions?: Condition[];
  __groupOperator?: never;
}

export interface RuleEffects {
  food_production_bonus?: number;
  energy_production_bonus?: number;
  materials_production_bonus?: number;
  food_consumption_delta?: number;
  energy_consumption_delta?: number;
  technology_delta?: number;
  stability_delta?: number;
  growth_basis_points_delta?: number;
  decline_basis_points_delta?: number;
}

export interface ConditionalRule {
  id: string;
  name: string;
  description?: string;
  priority: number;
  enabled: boolean;
  condition: Condition;
  effects: RuleEffects;
}

export interface Rules {
  food_production_per_pop: number;
  food_consumption_per_pop: number;
  energy_production_per_pop: number;
  energy_consumption_per_pop: number;
  materials_per_ten_pop: number;
  growth_basis_points: number;
  decline_basis_points: number;
  shortage_stability_penalty: number;
  normal_stability_recovery: number;
  tech_growth_basis_points: number;
  conditional_rules?: ConditionalRule[];
}

export interface RelationshipDelta {
  source: string;
  target: string;
  delta: number;
}

export interface EventEffect {
  food_delta?: number;
  energy_delta?: number;
  materials_delta?: number;
  population_delta?: number;
  technology_delta?: number;
  stability_delta?: number;
  relationship_deltas?: RelationshipDelta[];
}

export interface EventInput {
  id: string;
  name: string;
  description?: string;
  target_faction_id?: string;
  trigger_type: 'scheduled' | 'conditional';
  scheduled_tick?: number;
  repeat_every?: number;
  one_time?: boolean;
  condition?: Condition;
  chance_basis_points?: number;
  effects: EventEffect;
  enabled: boolean;
}

export interface TimelineEvent extends EventInput {
  description: string;
  target_faction_id: string;
  status: 'pending' | 'executed' | 'missed' | 'disabled';
  execution_ticks: number[];
  execution_count: number;
  created_at: string;
  updated_at: string;
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_timeline_id: string | null;
  fork_tick: number;
  base_tick: number;
  name: string;
  description: string;
  current_tick: number;
  config: Rules;
  status: 'active' | 'archived';
  archived_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface Universe {
  id: string;
  owner_id: string;
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  archived_at: string | null;
  created_at: string;
  updated_at: string;
  rules: Rules;
}

export interface UniverseDetail {
  universe: Universe;
  factions: Faction[];
  relationships: Relationship[];
  timelines: Timeline[];
}

export interface FactionState {
  id: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: Modifiers;
  consumption_modifiers: Modifiers;
}

export interface RelationshipState {
  source: string;
  target: string;
  score: number;
  status: string;
}

export interface EngineState {
  tick: number;
  rng_state: string;
  factions: FactionState[];
  relationships: RelationshipState[];
}

export interface Snapshot {
  tick: number;
  state?: EngineState;
  state_hash: string;
  created_at: string;
}

export interface SnapshotList {
  timeline_id: string;
  current_tick: number;
  snapshots: Snapshot[];
}

export type JobStatus = 'queued' | 'running' | 'completed' | 'cancelled' | 'failed' | 'interrupted';

export interface Job {
  id: string;
  timeline_id: string;
  universe_id: string;
  owner_id: string;
  status: JobStatus;
  start_tick: number;
  end_tick: number;
  ticks_requested: number;
  ticks_completed: number;
  error_message: string;
  cancel_requested: boolean;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
  updated_at: string;
}

export interface Share {
  id: string;
  universe_id: string;
  label: string;
  created_at: string;
  revoked_at: string | null;
}

export interface CreateShareResponse {
  share: Share;
  token: string;
  path: string;
}

export interface CreateUniversePayload {
  name: string;
  description: string;
  seed: number;
  rules: Rules;
  factions: FactionInput[];
  relationships: RelationshipInput[];
  events?: EventInput[];
}

export interface ReplayResult {
  timeline_id: string;
  from_tick: number;
  to_tick: number;
  checked_ticks: number;
  matches: boolean;
  mismatches: Array<{ tick: number; expected_hash: string; replayed_hash: string }>;
  final_hash: string;
}

export interface MetricDelta {
  baseline: number;
  other: number;
  absolute_difference: number;
  percentage_difference: number | null;
}

export interface Metrics {
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

export interface ComparePoint {
  tick: number;
  metrics: Metrics;
  executed_events: number;
}

export interface CompareFaction {
  id: string;
  name: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

export interface CompareTimelineSummary {
  timeline_id: string;
  universe_id: string;
  name: string;
  parent_timeline_id: string | null;
  fork_tick: number;
  current_tick: number;
  compare_tick: number;
  at_compare_tick: ComparePoint;
  current: ComparePoint;
  factions: CompareFaction[];
}

export interface ComparePointDiff {
  baseline_tick: number;
  other_tick: number;
  metrics: Record<string, MetricDelta>;
  common_events: number;
}

export interface EntityMetricDiff {
  baseline: number | null;
  other: number | null;
  absolute_difference: number | null;
  percentage_difference: number | null;
}

export interface EntityDiff {
  faction_id: string;
  name_baseline: string | null;
  name_other: string | null;
  metrics: Record<string, EntityMetricDiff>;
}

export interface CompareExecution {
  event_id: string;
  tick: number;
}

export interface ComparePair {
  baseline_timeline_id: string;
  timeline_id: string;
  at_compare_tick: ComparePointDiff;
  current: ComparePointDiff;
  divergence_tick: number | null;
  executions_only_in_baseline: CompareExecution[];
  executions_only_in_other: CompareExecution[];
  entity_differences: EntityDiff[];
}

export interface CompareSeriesPoint {
  tick: number;
  metrics: Record<string, Metrics>;
}

export interface CompareResponse {
  compare_tick: number;
  timelines: CompareTimelineSummary[];
  comparisons: ComparePair[];
  divergence_points: Array<{ baseline_timeline_id: string; timeline_id: string; tick: number }>;
  series: CompareSeriesPoint[];
}

export interface ApiErrorDetail {
  code: string;
  message: string;
  details?: Array<{ field: string; message: string }>;
}
