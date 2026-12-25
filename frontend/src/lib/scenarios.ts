import type { Effect, EventDefinition, Params } from '../api/types';
import { uniqueKey } from './format';

export type Scenario = 'same' | 'cooperative' | 'isolationist' | 'scarcity';

export const SCENARIOS: { id: Scenario; label: string; help: string }[] = [
  { id: 'same', label: 'Same laws', help: 'An identical copy until you change something.' },
  { id: 'cooperative', label: 'Cooperative future', help: 'Allies boost each other and every relationship improves.' },
  { id: 'isolationist', label: 'Isolationist future', help: 'Relationships turn hostile, which erodes stability, and growth slows.' },
  { id: 'scarcity', label: 'Resource scarcity', help: 'Food and energy production fall sharply.' },
];

/**
 * Turns a scenario into ordinary parameters and events. Nothing is special-cased
 * by the engine; the user can edit both before branching.
 */
export function applyScenario(
  scenario: Scenario,
  base: Params,
  factions: string[],
  forkTick: number,
  takenIds: string[] = [],
): { params: Params; events: EventDefinition[] } {
  const percent = (value: number, share: number) => Math.round((value * share) / 100);
  const shiftRelations = (name: string, delta: number): EventDefinition[] => {
    const effects: Effect[] = factions.flatMap((source) =>
      factions.filter((t) => t !== source).map((target): Effect => ({ type: 'relationship', source, target, delta })),
    );
    const events: EventDefinition[] = [];
    // An event holds at most 20 effects.
    for (let i = 0; i < effects.length && events.length < 100; i += 20) {
      events.push({
        id: uniqueKey(name, [...takenIds, ...events.map((e) => e.id)]),
        name,
        description: '',
        trigger: { type: 'scheduled', tick: forkTick + 1 },
        effects: effects.slice(i, i + 20),
        chanceBp: 10_000,
      });
    }
    return events;
  };

  switch (scenario) {
    case 'cooperative':
      return { params: { ...base, cooperationBonusBp: 1000 }, events: shiftRelations('Global accord', 60) };
    case 'isolationist':
      return {
        params: {
          ...base,
          cooperationBonusBp: 0,
          // Diplomacy only matters to the engine through these parameters.
          hostilityStabilityPenalty: Math.max(base.hostilityStabilityPenalty, 3),
          populationGrowthBp: percent(base.populationGrowthBp, 60),
        },
        events: shiftRelations('Closing of borders', -60),
      };
    case 'scarcity':
      return {
        params: {
          ...base,
          foodProductionRate: percent(base.foodProductionRate, 45),
          energyProductionRate: percent(base.energyProductionRate, 80),
        },
        events: [],
      };
    default:
      return { params: { ...base }, events: [] };
  }
}

/** Only the parameters that differ are sent, to be merged over the inherited ones. */
export function changedParams(base: Params, next: Params): Partial<Params> {
  return Object.fromEntries(
    (Object.keys(next) as (keyof Params)[]).filter((k) => next[k] !== base[k]).map((k) => [k, next[k]]),
  );
}
