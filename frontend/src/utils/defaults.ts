import type { Faction, Rules, TimelineEvent, UniverseDefinition } from '../types';

export const ZERO_MODIFIERS = { food: 0, energy: 0, materials: 0 };

export function emptyModifiers() {
  return { ...ZERO_MODIFIERS };
}

export function defaultRules(): Rules {
  return {
    food_production_per_population: 2,
    food_consumption_per_population: 1,
    energy_production_per_population: 1,
    energy_consumption_per_population: 1,
    materials_production_per_ten_population: 1,
    population_growth_basis_points: 100,
    shortage_population_decline_basis_points: 200,
    shortage_stability_penalty: 20,
    normal_stability_recovery: 5,
    technology_production_bonus_per_point_bps: 0,
    technology_stability_bonus_per_point_bps: 0,
    conditional_rules: [],
  };
}

export function defaultFaction(index = 1): Faction {
  return {
    id: `faction-${index}`,
    name: `Civilization ${index}`,
    description: '',
    population: 100,
    food: 100,
    energy: 100,
    materials: 100,
    technology: 10,
    stability: 500,
    production_modifiers: emptyModifiers(),
    consumption_modifiers: emptyModifiers(),
  };
}

export function defaultUniverseDefinition(): UniverseDefinition {
  return {
    name: '',
    description: '',
    seed: 42,
    factions: [defaultFaction(1), { ...defaultFaction(2), name: 'Civilization 2', id: 'faction-2' }],
    relationships: [],
    rules: defaultRules(),
    events: [],
  };
}

let eventCounter = 0;

export function defaultEvent(factionId: string): TimelineEvent {
  eventCounter += 1;
  return {
    id: `event-${eventCounter}`,
    name: 'New Event',
    description: '',
    trigger: { type: 'scheduled', tick: 1 },
    effects: [{ target_faction_id: factionId, resource: 'food', delta: 50 }],
    status: 'pending',
  };
}
