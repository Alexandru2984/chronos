export type User = { id: string; email: string; display_name: string; created_at: string };

export type Universe = {
  id: string; owner_id: string; name: string; description: string; seed: number;
  schema_version: number; initial_state: SimulationState; rules: RulesWrapper;
  archived_at?: string | null; created_at: string; updated_at: string; permission?: string;
};

export type Faction = {
  id: string; name: string; population: number; food: number; energy: number; materials: number;
  technology: number; stability: number;
  food_prod_bp?: number; food_cons_bp?: number; energy_prod_bp?: number; energy_cons_bp?: number; materials_prod_bp?: number;
};

export type Relationship = { source_faction_id: string; target_faction_id: string; score: number };

export type SimulationState = { tick: number; factions: Faction[]; relationships: Relationship[] };

export type Rules = {
  food_prod_per_pop: number; food_cons_per_pop: number;
  energy_prod_per_pop: number; energy_cons_per_pop: number;
  materials_prod_div_pop: number; pop_growth_bp: number; pop_decline_bp: number;
  shortage_stability_pen: number; normal_stability_recovery: number; technology_modifier_bp: number;
};

export type ConditionalRule = { id: string; name: string; priority: number; condition: any; overrides: Partial<Rules>; enabled: boolean };
export type RulesWrapper = { base: Rules; conditional: ConditionalRule[] };

export type Timeline = {
  id: string; universe_id: string; parent_timeline_id?: string | null; fork_tick: number;
  name: string; description: string; current_tick: number; status: string; seed: number;
  rules: RulesWrapper; created_at: string; updated_at: string;
};

export type SimEvent = {
  id: string; timeline_id: string; name: string; description: string; kind: 'scheduled'|'conditional';
  trigger_tick?: number | null; condition?: any; effects: any[]; status: string; priority: number;
  one_time: boolean; executed_at_tick?: number | null; created_at: string;
};

export type Snapshot = { id: string; timeline_id: string; tick: number; state: SimulationState; state_hash: string; created_at: string };

export type Job = { id: string; timeline_id: string; requested_by: string; status: string; total_ticks: number; completed_ticks: number; error: string; created_at: string; updated_at: string; started_at?: string; finished_at?: string };
