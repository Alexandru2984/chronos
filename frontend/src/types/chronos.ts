export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  created_at: string;
  updated_at: string;
}

export interface ProductionModifiers {
  food_bps: number;
  energy_bps: number;
  materials_bps: number;
}

export interface ConsumptionModifiers {
  food_bps: number;
  energy_bps: number;
}

export interface RuleConfig {
  food_production_per_pop: number;
  food_consumption_per_pop: number;
  energy_production_per_pop: number;
  energy_consumption_per_pop: number;
  materials_production_num: number;
  materials_production_den: number;
  population_growth_bps: number;
  shortage_population_decline_bps: number;
  shortage_stability_penalty: number;
  normal_stability_recovery: number;
  tech_production_bonus_bps: number;
  tech_consumption_modifier_bps: number;
}

export const DEFAULT_RULE_CONFIG: RuleConfig = {
  food_production_per_pop: 2,
  food_consumption_per_pop: 1,
  energy_production_per_pop: 1,
  energy_consumption_per_pop: 1,
  materials_production_num: 1,
  materials_production_den: 10,
  population_growth_bps: 100,
  shortage_population_decline_bps: 200,
  shortage_stability_penalty: 20,
  normal_stability_recovery: 5,
  tech_production_bonus_bps: 0,
  tech_consumption_modifier_bps: 0,
};

export interface Universe {
  id: string;
  owner_id: string;
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  initial_config: RuleConfig;
  is_archived: boolean;
  created_at: string;
  updated_at: string;
  access_role?: 'owner' | 'read';
}

export interface UniverseShare {
  id: string;
  universe_id: string;
  shared_with_user_id?: string;
  shared_with_email?: string;
  shared_with_name?: string;
  share_token?: string;
  label: string;
  permission: 'read';
  created_by: string;
  created_at: string;
  revoked_at?: string;
}

export interface FactionInput {
  id?: string;
  key: string;
  name: string;
  description: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: ProductionModifiers;
  consumption_modifiers: ConsumptionModifiers;
}

export type RelationshipStatus = 'allied' | 'cooperative' | 'neutral' | 'tense' | 'hostile';

export interface RelationshipInput {
  id?: string;
  source_faction_key: string;
  target_faction_key: string;
  score: number;
  status: RelationshipStatus;
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_timeline_id?: string | null;
  fork_tick: number;
  name: string;
  description: string;
  current_tick: number;
  config: RuleConfig;
  status: 'active' | 'archived';
  is_root: boolean;
  created_at: string;
  updated_at: string;
}

export type ConditionField =
  | 'population'
  | 'food'
  | 'energy'
  | 'materials'
  | 'technology'
  | 'stability'
  | 'tick'
  | 'shortage'
  | 'relationship_score'
  | 'total_population'
  | 'faction_count';

export type ConditionOp = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'neq';

export interface Condition {
  logic?: 'and' | 'or';
  children?: Condition[];
  field?: ConditionField;
  op?: ConditionOp;
  value?: number;
  faction_key?: string;
  target_faction_key?: string;
}

export interface RuleEffect {
  target_faction_key?: string;
  food_production_bps_delta?: number;
  energy_production_bps_delta?: number;
  materials_production_bps_delta?: number;
  food_consumption_bps_delta?: number;
  energy_consumption_bps_delta?: number;
  population_growth_bps_delta?: number;
  shortage_decline_bps_delta?: number;
  stability_penalty_delta?: number;
  stability_recovery_delta?: number;
  technology_delta?: number;
}

export interface SimulationRule {
  id?: string;
  universe_id?: string;
  timeline_id?: string;
  key: string;
  name: string;
  description: string;
  priority: number;
  enabled: boolean;
  condition: Condition;
  effect: RuleEffect;
  created_at?: string;
  updated_at?: string;
}

export type EventEffectType =
  | 'food_delta'
  | 'energy_delta'
  | 'materials_delta'
  | 'population_delta'
  | 'technology_delta'
  | 'stability_delta'
  | 'relationship_delta';

export interface EventEffect {
  type: EventEffectType;
  target_faction_key: string;
  source_faction_key?: string;
  value: number;
}

export interface TimelineEvent {
  id?: string;
  timeline_id?: string;
  key: string;
  name: string;
  description: string;
  event_type: 'scheduled' | 'conditional';
  scheduled_tick?: number | null;
  condition?: Condition | null;
  one_time: boolean;
  priority: number;
  effects: EventEffect[];
  status?: 'pending' | 'executed' | 'disabled';
  executed_tick?: number | null;
  created_at?: string;
}

export interface EventExecution {
  id: string;
  timeline_id: string;
  event_id: string;
  event_key: string;
  event_name: string;
  event_type: string;
  tick: number;
  effects_applied: EventEffect[];
  created_at: string;
}

export interface FactionState {
  key: string;
  name: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  production_modifiers: ProductionModifiers;
  consumption_modifiers: ConsumptionModifiers;
}

export interface RelationshipState {
  source_faction_key: string;
  target_faction_key: string;
  score: number;
  status: RelationshipStatus;
}

export interface SimulationState {
  schema_version: number;
  tick: number;
  seed: number;
  rng_state: number;
  factions: FactionState[];
  relationships: RelationshipState[];
  executed_event_keys: string[];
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
  events_executed: number;
}

export interface SnapshotMetadata {
  id: string;
  timeline_id: string;
  tick: number;
  state_hash: string;
  summary: SnapshotSummary;
  created_at: string;
}

export interface Snapshot extends SnapshotMetadata {
  state: SimulationState;
}

export interface UniverseDetails {
  universe: Universe;
  factions: FactionInput[];
  relationships: RelationshipInput[];
  timelines: Timeline[];
  rules: SimulationRule[];
}

export interface SimulationJob {
  id: string;
  timeline_id: string;
  user_id: string;
  start_tick: number;
  target_tick: number;
  current_tick: number;
  ticks_requested: number;
  status: 'queued' | 'running' | 'completed' | 'cancelled' | 'failed';
  error_message: string;
  cancel_requested: boolean;
  created_at: string;
  started_at?: string | null;
  completed_at?: string | null;
  updated_at: string;
}

export interface JobProgressEvent {
  type: string;
  job_id: string;
  timeline_id: string;
  status: SimulationJob['status'];
  start_tick: number;
  current_tick: number;
  target_tick: number;
  state_hash?: string;
  summary?: SnapshotSummary;
  error_message?: string;
}

export interface ReplayResult {
  timeline_id: string;
  from_tick: number;
  to_tick: number;
  ticks_verified: number;
  consistent: boolean;
  mismatch_tick?: number | null;
  final_hash: string;
}

export interface MetricDiff {
  base: number;
  target: number;
  absolute_diff: number;
  percent_diff: number | null;
}

export interface FactionComparison {
  key: string;
  name: string;
  population: MetricDiff;
  food: MetricDiff;
  energy: MetricDiff;
  materials: MetricDiff;
  technology: MetricDiff;
  stability: MetricDiff;
}

export interface TimelineSeriesPoint {
  tick: number;
  state_hash: string;
  total_population: number;
  total_food: number;
  total_energy: number;
  total_materials: number;
  avg_technology: number;
  avg_stability: number;
}

export interface ComparedTimelineData {
  timeline_id: string;
  name: string;
  current_tick: number;
  compared_tick: number;
  state_hash: string;
  summary: SnapshotSummary;
  state: SimulationState;
  series: TimelineSeriesPoint[];
  executed_events: EventExecution[];
}

export interface PairwiseComparison {
  base_timeline_id: string;
  target_timeline_id: string;
  divergence_tick: number | null;
  population: MetricDiff;
  food: MetricDiff;
  energy: MetricDiff;
  materials: MetricDiff;
  avg_technology: MetricDiff;
  avg_stability: MetricDiff;
  current_tick: MetricDiff;
  executed_events: MetricDiff;
  factions: FactionComparison[];
}

export interface ComparisonResult {
  timelines: ComparedTimelineData[];
  comparisons: PairwiseComparison[];
}
