import { describe, expect, it } from 'vitest';
import type { Comparison, Timeline } from '../api/types';
import { statusForScore } from '../components/RelationshipEditor';
import { layoutTimelines, ROW } from '../components/TimelineGraph';
import { describeCondition } from '../components/ConditionBuilder';
import { mergeSeries } from '../pages/ComparePage';
import { DEFAULT_PARAMS, pruneReferences, exampleDefinition } from './definition';
import { formatPercent, uniqueKey } from './format';
import { applyScenario, changedParams } from './scenarios';

describe('formatting', () => {
  it('never prints NaN or Infinity', () => {
    expect(formatPercent(null)).toBe('n/a');
    expect(formatPercent(Infinity)).toBe('n/a');
    expect(formatPercent(NaN)).toBe('n/a');
    expect(formatPercent(12.5)).toBe('+12.50%');
  });

  it('builds valid unique identifiers', () => {
    expect(uniqueKey('Ember Empire!', [])).toBe('ember-empire');
    expect(uniqueKey('Ember Empire', ['ember-empire'])).toBe('ember-empire-2');
    expect(uniqueKey('***', [])).toBe('item');
  });
});

describe('definitions', () => {
  it('drops relationships to removed factions', () => {
    const def = exampleDefinition();
    const pruned = pruneReferences({ ...def, factions: def.factions.slice(0, 2) });
    expect(pruned.relationships).toEqual([expect.objectContaining({ source: 'aurora', target: 'basalt' })]);
  });

  it('derives relationship status from the score', () => {
    expect([statusForScore(25), statusForScore(0), statusForScore(-25)]).toEqual(['cooperative', 'neutral', 'hostile']);
  });

  it('describes nested conditions', () => {
    expect(
      describeCondition({ or: [{ field: 'food', operator: 'lt', value: 5, faction: 'a' }, { field: 'tick', operator: 'gte', value: 3 }] }, { a: 'Aurora' }),
    ).toBe('(Aurora food < 5 OR tick ≥ 3)');
  });
});

describe('scenarios', () => {
  it('sends only the parameters that differ', () => {
    const { params, events } = applyScenario('scarcity', DEFAULT_PARAMS, ['a', 'b'], 100);
    expect(changedParams(DEFAULT_PARAMS, params)).toEqual({ foodProductionRate: 900, energyProductionRate: 800 });
    expect(events).toEqual([]);
  });

  it('gives the isolationist preset effects the engine reacts to', () => {
    const { params, events } = applyScenario('isolationist', DEFAULT_PARAMS, ['a', 'b'], 10);
    expect(changedParams(DEFAULT_PARAMS, params)).toEqual({ hostilityStabilityPenalty: 3, populationGrowthBp: 60 });
    expect(events[0]!.effects).toContainEqual({ type: 'relationship', source: 'a', target: 'b', delta: -60 });
  });

  it('schedules diplomatic shifts after the fork, within effect limits', () => {
    const factions = ['a', 'b', 'c', 'd', 'e', 'f'];
    const { events } = applyScenario('cooperative', DEFAULT_PARAMS, factions, 40);
    expect(events).toHaveLength(2); // 30 ordered pairs, 20 effects per event
    expect(events.every((e) => e.trigger.tick === 41 && e.effects.length <= 20)).toBe(true);
    expect(new Set(events.map((e) => e.id)).size).toBe(events.length);
  });
});

const timeline = (id: string, parentId: string | null, forkTick: number) => ({ id, parentId, forkTick, name: id }) as Timeline;

describe('timeline layout', () => {
  it('places children below and right of their parents without overlap', () => {
    const { nodes, edges } = layoutTimelines([timeline('root', null, 0), timeline('late', 'root', 9), timeline('early', 'root', 3), timeline('nested', 'early', 4)]);
    expect(nodes.map((n) => n.id)).toEqual(['root', 'early', 'nested', 'late']);
    expect(nodes.map((n) => n.position.y)).toEqual([0, ROW, 2 * ROW, 3 * ROW]);
    expect(nodes[2]!.position.x).toBeGreaterThan(nodes[1]!.position.x);
    expect(edges.map((e) => e.label)).toEqual(['t 3', 't 4', 't 9']);
  });
});

describe('comparison series', () => {
  it('aligns timelines by tick and leaves gaps', () => {
    const totals = (population: number) => ({ population, food: 0, energy: 0, materials: 0, technology: 0, stability: 0 });
    const comparison = {
      timelines: [
        { series: [{ tick: 0, hash: '', totals: totals(1) }, { tick: 1, hash: '', totals: totals(2) }] },
        { series: [{ tick: 1, hash: '', totals: totals(3) }] },
      ],
    } as unknown as Comparison;
    expect(mergeSeries(comparison, 'population')).toEqual([{ tick: 0, t0: 1 }, { tick: 1, t0: 2, t1: 3 }]);
  });
});
