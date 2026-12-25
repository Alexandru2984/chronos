import type { Definition, Faction, Params } from '../api/types';
import { uniqueKey } from './format';

export const DEFAULT_PARAMS: Params = {
  foodProductionRate: 2000,
  foodConsumptionRate: 1000,
  energyProductionRate: 1000,
  energyConsumptionRate: 1000,
  materialsProductionRate: 100,
  materialsConsumptionRate: 0,
  populationGrowthBp: 100,
  shortageDeclineBp: 200,
  shortageStabilityPenalty: 20,
  stabilityRecovery: 5,
  technologyProductionBpPerLevel: 0,
  productionVarianceBp: 0,
  cooperationBonusBp: 0,
  hostilityStabilityPenalty: 0,
};

export const PARAM_INFO: Record<keyof Params, { label: string; help: string; max: number }> = {
  foodProductionRate: { label: 'Food production', help: 'Units per 1000 population per tick', max: 1_000_000 },
  foodConsumptionRate: { label: 'Food consumption', help: 'Units per 1000 population per tick', max: 1_000_000 },
  energyProductionRate: { label: 'Energy production', help: 'Units per 1000 population per tick', max: 1_000_000 },
  energyConsumptionRate: { label: 'Energy consumption', help: 'Units per 1000 population per tick', max: 1_000_000 },
  materialsProductionRate: { label: 'Materials production', help: 'Units per 1000 population per tick', max: 1_000_000 },
  materialsConsumptionRate: { label: 'Materials consumption', help: 'Units per 1000 population per tick', max: 1_000_000 },
  populationGrowthBp: { label: 'Population growth', help: 'Basis points per tick (100 = 1%)', max: 10_000 },
  shortageDeclineBp: { label: 'Shortage decline', help: 'Basis points per tick (100 = 1%)', max: 10_000 },
  shortageStabilityPenalty: { label: 'Shortage stability penalty', help: 'Points per tick', max: 1000 },
  stabilityRecovery: { label: 'Stability recovery', help: 'Points per tick without shortage', max: 1000 },
  technologyProductionBpPerLevel: { label: 'Technology bonus', help: 'Production basis points per technology level', max: 1000 },
  productionVarianceBp: { label: 'Production variance', help: 'Seeded ± basis points; 0 disables randomness', max: 5000 },
  cooperationBonusBp: { label: 'Cooperation bonus', help: 'Production basis points per cooperative ally', max: 10_000 },
  hostilityStabilityPenalty: { label: 'Hostility penalty', help: 'Stability points lost per hostile relation', max: 1000 },
};

export const PARAM_NAMES = Object.keys(PARAM_INFO) as (keyof Params)[];

export const emptyDefinition = (): Definition => ({
  factions: [],
  relationships: [],
  params: { ...DEFAULT_PARAMS },
  rules: [],
  events: [],
});

export function newFaction(name: string, existing: Faction[]): Faction {
  return {
    key: uniqueKey(name, existing.map((f) => f.key)),
    name,
    description: '',
    population: 100,
    food: 100,
    energy: 100,
    materials: 100,
    technology: 10,
    stability: 500,
    productionModifiers: { food: 10_000, energy: 10_000, materials: 10_000 },
    consumptionModifiers: { food: 10_000, energy: 10_000, materials: 10_000 },
  };
}

/** Synthetic starting point: three civilizations with different strengths. */
export function exampleDefinition(): Definition {
  const faction = (name: string, changes: Partial<Faction>): Faction => ({ ...newFaction(name, []), ...changes });
  return {
    params: { ...DEFAULT_PARAMS, technologyProductionBpPerLevel: 5 },
    factions: [
      faction('Aurora Concord', {
        key: 'aurora',
        description: 'Orbital farmers with advanced hydroponics.',
        population: 1200,
        food: 3000,
        energy: 900,
        technology: 140,
        stability: 620,
        productionModifiers: { food: 11_000, energy: 9_500, materials: 10_000 },
      }),
      faction('Basalt Clans', {
        key: 'basalt',
        description: 'Mountain miners, rich in materials and short on farmland.',
        population: 1800,
        food: 1200,
        energy: 2500,
        materials: 4000,
        technology: 60,
        productionModifiers: { food: 6_000, energy: 11_500, materials: 18_000 },
      }),
      faction('Cirrus League', {
        key: 'cirrus',
        description: 'Trading sky-cities with volatile energy supplies.',
        population: 800,
        food: 900,
        energy: 700,
        technology: 90,
        stability: 450,
        productionModifiers: { food: 9_500, energy: 8_800, materials: 9_000 },
      }),
    ],
    relationships: [
      { source: 'aurora', target: 'basalt', score: 30, status: 'cooperative' },
      { source: 'basalt', target: 'cirrus', score: -40, status: 'hostile' },
      { source: 'cirrus', target: 'aurora', score: 5, status: 'neutral' },
    ],
    rules: [
      {
        id: 'rationing',
        name: 'Rationing when food is scarce',
        priority: 10,
        condition: { field: 'food', operator: 'lt', value: 500 },
        actions: [{ parameter: 'foodConsumptionRate', operation: 'multiply', value: 8000 }],
      },
    ],
    events: [
      {
        id: 'solar-storm',
        name: 'Solar storm',
        description: 'A storm damages every power grid.',
        trigger: { type: 'scheduled', tick: 25 },
        effects: [{ type: 'energy', faction: '*', delta: -600 }],
        chanceBp: 10_000,
      },
      {
        id: 'aurora-breakthrough',
        name: 'Hydroponic breakthrough',
        description: 'A surplus funds research.',
        trigger: { type: 'conditional', once: true, condition: { field: 'food', faction: 'aurora', operator: 'gt', value: 20_000 } },
        effects: [{ type: 'technology', faction: 'aurora', delta: 50 }],
        chanceBp: 10_000,
      },
    ],
  };
}

/**
 * Removes references to factions that no longer exist, so deleting a faction
 * cannot leave the definition invalid.
 */
export function pruneReferences(def: Definition): Definition {
  const keys = new Set(def.factions.map((f) => f.key));
  return {
    ...def,
    relationships: def.relationships.filter((r) => keys.has(r.source) && keys.has(r.target)),
  };
}
