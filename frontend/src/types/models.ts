export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  theme: 'dark' | 'light';
  created_at: string;
  updated_at: string;
}

export interface AuthResponse {
  user: User;
  csrf_token: string;
}

export interface ResourceModifiers {
  food_bps: number;
  energy_bps: number;
  materials_bps: number;
}

export interface FactionState {
  id: string;
  name: string;
  description?: string;
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
  shortage?: boolean;
  production_modifiers: ResourceModifiers;
  consumption_modifiers: ResourceModifiers;
}

export type RelationshipStatus = 'cooperative' | 'neutral' | 'hostile';

export interface RelationshipState {
  source_faction_id: string;
  target_faction_id: string;
  score: number;
  status: RelationshipStatus;
}

export interface BaseRules {
  food_production_bps: number;
  food_consumption_bps: number;
  energy_production_bps: number;
  energy_consumption_bps: number;
  materials_production_bps: number;
  materials_consumption_bps: number;
  population_growth_bps: number;
  shortage_population_decline_bps: number;
  shortage_stability_penalty: number;
  normal_stability_recovery: number;
  tech_production_modifier_bps: number;
  tech_consumption_reduction_bps: number;
}

export type CompareOperator = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'neq';

export interface ConditionNode {
  logical_op?: 'AND' | 'OR';
  conditions?: ConditionNode[];
  field?: string;
  operator?: CompareOperator;
  value?: number;
  faction_id?: string;
}

export interface RuleModifierAction {
  parameter: keyof BaseRules;
  operation: 'add' | 'set';
  value: number;
}

export interface ConditionalRule {
  id: string;
  name: string;
  description?: string;
  priority: number;
  enabled: boolean;
  condition: ConditionNode;
  actions: RuleModifierAction[];
}

export interface RuleSet {
  base_rules: BaseRules;
  conditional_rules: ConditionalRule[];
}

export interface InitialUniverseConfig {
  factions: FactionState[];
  relationships: RelationshipState[];
  rules: RuleSet;
}

export interface Universe {
  id: string;
  owner_id: string;
  owner_username?: string;
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  is_archived: boolean;
  is_shared_public: boolean;
  initial_config: InitialUniverseConfig;
  timeline_count: number;
  access_role?: 'owner' | 'viewer';
  created_at: string;
  updated_at: string;
}

export interface UniverseShare {
  id: string;
  universe_id: string;
  shared_with_user_id: string;
  shared_with_email?: string;
  shared_with_username?: string;
  permission: 'readonly';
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
  rules: RuleSet;
  status: 'active' | 'archived';
  latest_state_hash?: string;
  created_at: string;
  updated_at: string;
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
  target_faction_id?: string;
  source_faction_id?: string;
  delta: number;
  random_variance?: number;
}

export interface EventTrigger {
  target_tick?: number;
  min_tick?: number;
  one_time: boolean;
  condition?: ConditionNode;
}

export interface TimelineEvent {
  id: string;
  record_id?: string;
  timeline_id?: string;
  name: string;
  description: string;
  event_type: 'scheduled' | 'conditional';
  trigger: EventTrigger;
  effects: EventEffect[];
  status?: 'pending' | 'executed' | 'cancelled';
  executed_tick?: number | null;
  created_at?: string;
}

export interface EventExecutionRecord {
  id: string;
  timeline_id: string;
  event_id: string;
  event_name: string;
  event_type: 'scheduled' | 'conditional';
  executed_tick: number;
  effects: EventEffect[];
  created_at: string;
}

export interface CanonicalWorldState {
  schema_version: number;
  tick: number;
  seed: number;
  factions: FactionState[];
  relationships: RelationshipState[];
  executed_event_ids: string[];
}

export interface Snapshot {
  id: string;
  timeline_id: string;
  tick: number;
  state: CanonicalWorldState;
  state_hash: string;
  created_at: string;
}

export interface SnapshotSummary {
  tick: number;
  state_hash: string;
  total_population: number;
  total_food: number;
  total_energy: number;
  total_materials: number;
  average_technology: number;
  average_stability: number;
  shortage_count: number;
  executed_events: number;
}

export interface SimulationJob {
  id: string;
  timeline_id: string;
  universe_id: string;
  created_by: string;
  start_tick: number;
  target_tick: number;
  current_tick: number;
  requested_ticks: number;
  completed_ticks: number;
  status: 'queued' | 'running' | 'completed' | 'cancelled' | 'failed';
  error_message?: string;
  started_at?: string | null;
  finished_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface JobProgressEvent {
  event_type: 'progress' | 'completed' | 'cancelled' | 'failed';
  job: SimulationJob;
  state_hash?: string;
}

export interface ReplayVerification {
  timeline_id: string;
  from_tick: number;
  to_tick: number;
  verified_ticks: number;
  deterministic: boolean;
  mismatch_tick?: number | null;
  expected_hash?: string;
  recomputed_hash?: string;
  final_state_hash: string;
}

export interface MetricDelta {
  baseline: number;
  value: number;
  absolute_diff: number;
  percentage_diff: number | null;
  percentage_defined: boolean;
}

export interface TimelineComparisonEntry {
  timeline_id: string;
  timeline_name: string;
  parent_timeline_id: string | null;
  fork_tick: number;
  current_tick: number;
  inspected_tick: number;
  state_hash: string;
  divergence_tick: number | null;
  divergence_reason?: string;
  population: MetricDelta;
  food: MetricDelta;
  energy: MetricDelta;
  materials: MetricDelta;
  technology: MetricDelta;
  stability: MetricDelta;
  executed_events: MetricDelta;
  current_tick_delta: MetricDelta;
  recent_executions: EventExecutionRecord[];
  factions: Record<string, FactionState>;
}

export interface FactionTimelineComparison {
  timeline_id: string;
  present: boolean;
  shortage: boolean;
  population: MetricDelta;
  food: MetricDelta;
  energy: MetricDelta;
  materials: MetricDelta;
  technology: MetricDelta;
  stability: MetricDelta;
}

export interface FactionSideBySide {
  faction_id: string;
  faction_name: string;
  per_timeline: FactionTimelineComparison[];
}

export interface ComparisonTimeSeriesPoint {
  tick: number;
  population: Record<string, number>;
  food: Record<string, number>;
  energy: Record<string, number>;
  materials: Record<string, number>;
  technology: Record<string, number>;
  stability: Record<string, number>;
}

export interface ComparisonResult {
  baseline_timeline_id: string;
  requested_tick?: number | null;
  timelines: TimelineComparisonEntry[];
  faction_comparisons: FactionSideBySide[];
  series: ComparisonTimeSeriesPoint[];
}

export interface UniverseExportDocument {
  format: string;
  schema_version: number;
  universe: {
    name: string;
    description: string;
    seed: number;
  };
  initial_config: InitialUniverseConfig;
  timelines: unknown[];
}

export const DEFAULT_BASE_RULES: BaseRules = {
  food_production_bps: 20000,
  food_consumption_bps: 10000,
  energy_production_bps: 10000,
  energy_consumption_bps: 10000,
  materials_production_bps: 1000,
  materials_consumption_bps: 0,
  population_growth_bps: 100,
  shortage_population_decline_bps: 200,
  shortage_stability_penalty: 20,
  normal_stability_recovery: 5,
  tech_production_modifier_bps: 0,
  tech_consumption_reduction_bps: 0,
};

export const DEFAULT_RULE_SET: RuleSet = {
  base_rules: { ...DEFAULT_BASE_RULES },
  conditional_rules: [],
};

export function deriveRelationshipStatus(score: number): RelationshipStatus {
  if (score >= 25) return 'cooperative';
  if (score <= -25) return 'hostile';
  return 'neutral';
}

export const CONDITION_FIELDS: { value: string; label: string }[] = [
  { value: 'population', label: 'Faction Population' },
  { value: 'food', label: 'Faction Food' },
  { value: 'energy', label: 'Faction Energy' },
  { value: 'materials', label: 'Faction Materials' },
  { value: 'technology', label: 'Faction Technology' },
  { value: 'stability', label: 'Faction Stability' },
  { value: 'allies_count', label: 'Cooperative Allies Count' },
  { value: 'hostiles_count', label: 'Hostile Rivals Count' },
  { value: 'tick', label: 'Simulation Tick' },
  { value: 'total_population', label: 'Global Total Population' },
  { value: 'total_food', label: 'Global Total Food' },
  { value: 'total_energy', label: 'Global Total Energy' },
  { value: 'total_materials', label: 'Global Total Materials' },
  { value: 'average_stability', label: 'Global Average Stability' },
  { value: 'average_technology', label: 'Global Average Technology' },
];

export const COMPARE_OPERATORS: { value: CompareOperator; label: string }[] = [
  { value: 'gt', label: '> (greater than)' },
  { value: 'gte', label: '>= (greater than or equal)' },
  { value: 'lt', label: '< (less than)' },
  { value: 'lte', label: '<= (less than or equal)' },
  { value: 'eq', label: '== (equal)' },
  { value: 'neq', label: '!= (not equal)' },
];

export const RULE_PARAMETERS: { value: keyof BaseRules; label: string }[] = [
  { value: 'food_production_bps', label: 'Food Production (bps)' },
  { value: 'food_consumption_bps', label: 'Food Consumption (bps)' },
  { value: 'energy_production_bps', label: 'Energy Production (bps)' },
  { value: 'energy_consumption_bps', label: 'Energy Consumption (bps)' },
  { value: 'materials_production_bps', label: 'Materials Production (bps)' },
  { value: 'materials_consumption_bps', label: 'Materials Consumption (bps)' },
  { value: 'population_growth_bps', label: 'Population Growth (bps)' },
  { value: 'shortage_population_decline_bps', label: 'Shortage Population Decline (bps)' },
  { value: 'shortage_stability_penalty', label: 'Shortage Stability Penalty' },
  { value: 'normal_stability_recovery', label: 'Normal Stability Recovery' },
  { value: 'tech_production_modifier_bps', label: 'Tech Production Modifier (bps)' },
  { value: 'tech_consumption_reduction_bps', label: 'Tech Consumption Reduction (bps)' },
];
