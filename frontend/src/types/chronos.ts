export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  created_at: string;
  updated_at: string;
}

export interface SimConfig {
  food_prod_per_pop: number;
  food_cons_per_pop: number;
  energy_prod_per_pop: number;
  energy_cons_per_pop: number;
  materials_prod_bp: number;
  pop_growth_bp: number;
  pop_decline_bp: number;
  shortage_stability_penalty: number;
  normal_stability_recovery: number;
  tech_modifier_bp: number;
}

export const DEFAULT_SIM_CONFIG: SimConfig = {
  food_prod_per_pop: 2,
  food_cons_per_pop: 1,
  energy_prod_per_pop: 1,
  energy_cons_per_pop: 1,
  materials_prod_bp: 1000,
  pop_growth_bp: 100,
  pop_decline_bp: 200,
  shortage_stability_penalty: 20,
  normal_stability_recovery: 5,
  tech_modifier_bp: 0,
};

export interface ProductionModifiers {
  food_bp: number;
  energy_bp: number;
  materials_bp: number;
}

export interface ConsumptionModifiers {
  food_bp: number;
  energy_bp: number;
}

export interface Faction {
  id?: string;
  stable_key: string;
  name: string;
  description?: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: ProductionModifiers;
  consumption_modifiers: ConsumptionModifiers;
}

export interface Relationship {
  id?: string;
  source_faction_key: string;
  target_faction_key: string;
  score: number;
  status: 'allied' | 'cooperative' | 'neutral' | 'tense' | 'hostile' | string;
}

export interface Condition {
  combinator?: 'AND' | 'OR' | '';
  children?: Condition[];
  scope?: 'faction' | 'relationship' | 'global';
  target_key?: string;
  field?: string;
  operator?: 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'neq';
  value: number;
}

export interface RuleEffects {
  food_prod_per_pop_delta?: number;
  food_cons_per_pop_delta?: number;
  energy_prod_per_pop_delta?: number;
  energy_cons_per_pop_delta?: number;
  materials_prod_bp_delta?: number;
  pop_growth_bp_delta?: number;
  pop_decline_bp_delta?: number;
  shortage_stability_penalty_delta?: number;
  normal_stability_recovery_delta?: number;
  tech_modifier_bp_delta?: number;
  tech_delta?: number;
}

export interface Rule {
  id?: string;
  stable_key: string;
  name: string;
  description?: string;
  priority: number;
  enabled: boolean;
  condition?: Condition | null;
  effects: RuleEffects;
}

export interface RelationshipEffect {
  source_faction_key: string;
  target_faction_key: string;
  score_delta: number;
  new_status?: string;
}

export interface EventEffects {
  target_faction_key?: string;
  population_delta?: number;
  food_delta?: number;
  energy_delta?: number;
  materials_delta?: number;
  technology_delta?: number;
  stability_delta?: number;
  relationship_changes?: RelationshipEffect[];
}

export interface ScheduledEvent {
  id: string;
  timeline_id: string;
  stable_key: string;
  name: string;
  description: string;
  trigger_tick: number;
  effects: EventEffects;
  status: 'pending' | 'executed' | 'cancelled';
  execution_tick?: number | null;
}

export interface ConditionalEvent {
  id: string;
  timeline_id: string;
  stable_key: string;
  name: string;
  description: string;
  condition: Condition;
  effects: EventEffects;
  one_time: boolean;
  status: 'pending' | 'executed' | 'cancelled';
  execution_tick?: number | null;
}

export interface EventExecution {
  id: string;
  event_kind: 'scheduled' | 'conditional';
  event_stable_key: string;
  event_name: string;
  execution_tick: number;
  applied_effects: EventEffects;
}

export interface Universe {
  id: string;
  owner_id: string;
  owner_username?: string;
  access_role: 'owner' | 'read';
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  initial_config: SimConfig;
  archived: boolean;
  timeline_count: number;
  root_timeline_id?: string | null;
  created_at: string;
  updated_at: string;
}

export interface UniverseShare {
  id: string;
  universe_id: string;
  shared_with_user_id: string;
  username: string;
  email: string;
  permission: 'read';
  created_at: string;
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_timeline_id?: string | null;
  fork_tick: number;
  name: string;
  description: string;
  is_root: boolean;
  current_tick: number;
  simulation_config: SimConfig;
  status: 'active' | 'archived';
  created_at: string;
  updated_at: string;
}

export interface TimelineDetail {
  timeline: Timeline;
  factions: Faction[];
  relationships: Relationship[];
  rules: Rule[];
  access_role: 'owner' | 'read';
}

export interface SnapshotSummary {
  total_population: number;
  total_food: number;
  total_energy: number;
  total_materials: number;
  avg_technology: number;
  avg_stability: number;
  faction_count: number;
  shortage_count: number;
}

export interface SnapshotState {
  tick: number;
  seed: number;
  rng_state: number;
  config: SimConfig;
  factions: Faction[];
  relationships: Relationship[];
  rules: Rule[];
  fired_one_time_events: string[];
}

export interface Snapshot {
  id: string;
  timeline_id: string;
  tick: number;
  state_hash: string;
  rng_state: number;
  state_data: SnapshotState;
  summary: SnapshotSummary;
  created_at: string;
}

export interface SimulationJob {
  id: string;
  timeline_id: string;
  start_tick: number;
  target_ticks: number;
  completed_ticks: number;
  status: 'queued' | 'running' | 'completed' | 'cancelled' | 'failed';
  error_message?: string | null;
  cancel_requested: boolean;
  created_at: string;
  updated_at: string;
  completed_at?: string | null;
}

export interface ReplayVerification {
  timeline_id: string;
  start_tick: number;
  end_tick: number;
  ticks_verified: number;
  consistent: boolean;
  mismatch_tick?: number | null;
  stored_hash?: string;
  replayed_hash?: string;
  final_state_hash: string;
}

export interface MetricDelta {
  baseline_value: number;
  compare_value: number;
  absolute_diff: number;
  percentage_diff: number | null;
}

export interface ComparisonResult {
  baseline_timeline_id: string;
  timelines: Array<{
    timeline_id: string;
    name: string;
    parent_timeline_id?: string | null;
    fork_tick: number;
    current_tick: number;
    latest_hash: string;
    latest_summary: SnapshotSummary;
    executed_events: EventExecution[];
  }>;
  summary_diffs: Array<{
    timeline_id: string;
    name: string;
    current_tick: MetricDelta;
    executed_events: MetricDelta;
    population: MetricDelta;
    food: MetricDelta;
    energy: MetricDelta;
    materials: MetricDelta;
    avg_technology: MetricDelta;
    avg_stability: MetricDelta;
  }>;
  faction_comparisons: Array<{
    stable_key: string;
    name: string;
    by_timeline: Record<string, Faction | undefined>;
    deltas: Record<string, {
      population: MetricDelta;
      food: MetricDelta;
      energy: MetricDelta;
      materials: MetricDelta;
      technology: MetricDelta;
      stability: MetricDelta;
    }>;
  }>;
  divergence_points: Array<{
    timeline_a: string;
    timeline_b: string;
    structural_fork_tick?: number | null;
    first_state_diff_tick?: number | null;
    reason: string;
  }>;
  chart_series: Array<{
    tick: number;
    values: Record<string, SnapshotSummary>;
  }>;
}
