export interface FactionState {
  population: number;
  food: number;
  energy: number;
  materials: number;
  technology: number;
  stability: number;
}

export const emptyFactionState = (): FactionState => ({
  population: 0,
  food: 0,
  energy: 0,
  materials: 0,
  technology: 0,
  stability: 0,
});

export type ConditionField =
  | 'population'
  | 'food'
  | 'energy'
  | 'materials'
  | 'technology'
  | 'stability'
  | 'tick'
  | 'relationship_score';

export type ConditionOperator = 'gt' | 'gte' | 'lt' | 'lte' | 'eq' | 'neq';

export interface Condition {
  faction_id?: string;
  target_faction_id?: string;
  field: ConditionField;
  operator: ConditionOperator;
  value: number;
}

export type EffectKind = 'resource' | 'population' | 'technology' | 'stability' | 'relationship';
export type ResourceKind = 'food' | 'energy' | 'materials';

export interface Effect {
  kind: EffectKind;
  resource?: ResourceKind;
  amount?: number;
  source_faction_id?: string;
  target_faction_id?: string;
  score_delta?: number;
}

export interface Trigger {
  kind: 'scheduled' | 'conditional';
  at_tick?: number;
  once?: boolean;
  match_any?: boolean;
  conditions?: Condition[];
}

export interface ConditionalRule {
  id: string;
  name: string;
  description: string;
  priority: number;
  match_any?: boolean;
  conditions: Condition[];
  effects: Effect[];
}

export interface Rules {
  food_production_per_population: number;
  food_consumption_per_population: number;
  energy_production_per_population: number;
  energy_consumption_per_population: number;
  materials_production_divisor: number;
  population_growth_basis_points: number;
  population_decline_basis_points: number;
  shortage_stability_penalty: number;
  stability_recovery: number;
  technology_growth_basis_points: number;
  conditional_rules?: ConditionalRule[];
}

export interface Settings {
  max_ticks_per_job: number;
}

export interface FactionConfig {
  id: string;
  name: string;
  description: string;
  initial_state: FactionState;
  production_modifiers?: Record<string, number> | null;
  consumption_modifiers?: Record<string, number> | null;
}

export interface RelationshipConfig {
  id: string;
  source_faction_id: string;
  target_faction_id: string;
  score: number;
}

export interface SimulationConfig {
  schema_version: number;
  seed: number;
  factions: FactionConfig[];
  relationships: RelationshipConfig[];
  rules: Rules;
  settings: Settings;
}

export interface EventDefinition {
  id: string;
  name: string;
  description: string;
  trigger: Trigger;
  effects: Effect[];
  enabled: boolean;
  status?: string;
  execution_tick?: number | null;
}

export interface User {
  id: string;
  email: string;
  username: string;
  display_name: string;
  created_at: string;
}

export interface Universe {
  id: string;
  owner_id: string;
  name: string;
  description: string;
  seed: number;
  schema_version: number;
  config: SimulationConfig;
  status: string;
  access?: string;
  root_timeline_id?: string;
  created_at: string;
  updated_at: string;
}

export interface Timeline {
  id: string;
  universe_id: string;
  parent_id: string | null;
  fork_tick: number;
  name: string;
  description: string;
  seed: number;
  config?: SimulationConfig;
  current_tick: number;
  state_hash?: string | null;
  status: string;
  access?: string;
  created_at: string;
  updated_at: string;
}

export interface SnapshotInfo {
  tick: number;
  state_hash: string;
  created_at: string;
}

export interface State {
  tick: number;
  factions: Array<{ id: string; state: FactionState }>;
  relationships: Array<{ source_id: string; target_id: string; score: number }>;
}

export interface Snapshot extends SnapshotInfo {
  timeline_id: string;
  state: State;
  verified: boolean;
}

export interface Job {
  id: string;
  timeline_id: string;
  requested_ticks: number;
  status: 'pending' | 'running' | 'completed' | 'failed' | 'cancelled';
  current_tick: number;
  error: string;
  cancel_requested: boolean;
  created_at: string;
  started_at?: string | null;
  finished_at?: string | null;
}

export interface ExportDocument {
  format: string;
  version: number;
  exported_at: string;
  universe: Omit<Universe, 'access'>;
  timelines: Array<Omit<Timeline, 'access'>>;
  snapshots: Array<{ timeline_id: string; tick: number; state: State; state_hash: string }>;
  events: Array<EventDefinition & { timeline_id: string }>;
  executions: Array<{ timeline_id: string; event_id: string; tick: number }>;
  shares: Array<{ grantee_email: string; permission: string }>;
}

export interface CompareEntity {
  faction_id: string;
  name: string;
  values: Record<string, FactionState | null>;
  diffs_from_first: Record<string, { absolute: FactionState; percentage: Record<string, number | null> } | null>;
}

export interface CompareResponse {
  tick: number;
  timelines: Array<{
    id: string;
    name: string;
    universe_id: string;
    current_tick: number;
    state_hash: string;
    status: string;
    relationships: State['relationships'];
  }>;
  entities: CompareEntity[];
  events: Array<{ timeline_id: string; events: Array<{ event_id: string; name: string; tick: number }> }>;
  series: Array<{ timeline_id: string; points: Array<{ tick: number; total_population: number; total_food: number; average_stability: number }> }>;
  divergence_tick: number | null;
}

export const defaultRules = (): Rules => ({
  food_production_per_population: 2,
  food_consumption_per_population: 1,
  energy_production_per_population: 1,
  energy_consumption_per_population: 1,
  materials_production_divisor: 10,
  population_growth_basis_points: 100,
  population_decline_basis_points: 200,
  shortage_stability_penalty: 20,
  stability_recovery: 5,
  technology_growth_basis_points: 0,
  conditional_rules: [],
});

export const defaultSettings = (): Settings => ({ max_ticks_per_job: 1000 });

export const defaultConfig = (seed: number): SimulationConfig => ({
  schema_version: 1,
  seed,
  factions: [],
  relationships: [],
  rules: defaultRules(),
  settings: defaultSettings(),
});
