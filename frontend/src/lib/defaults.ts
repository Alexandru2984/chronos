import type { Rules } from '../api/types';

export function defaultRules(): Rules {
  return {
    food_production_per_pop: 2,
    food_consumption_per_pop: 1,
    energy_production_per_pop: 1,
    energy_consumption_per_pop: 1,
    materials_per_ten_pop: 1,
    growth_basis_points: 100,
    decline_basis_points: 200,
    shortage_stability_penalty: 20,
    normal_stability_recovery: 5,
    tech_growth_basis_points: 0,
    conditional_rules: [],
  };
}

export const DEFAULT_RULES = defaultRules();
