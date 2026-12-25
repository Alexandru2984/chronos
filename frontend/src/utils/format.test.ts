import { describe, expect, it } from 'vitest';
import { defaultEvent, defaultFaction, defaultRules, defaultUniverseDefinition } from './defaults';
import { statusForScore } from '../components/RelationshipEditor';

describe('default builders', () => {
  it('creates valid default rules matching the reference scenario', () => {
    const rules = defaultRules();
    expect(rules.food_production_per_population).toBe(2);
    expect(rules.food_consumption_per_population).toBe(1);
    expect(rules.population_growth_basis_points).toBe(100);
    expect(rules.shortage_population_decline_basis_points).toBe(200);
    expect(rules.shortage_stability_penalty).toBe(20);
    expect(rules.normal_stability_recovery).toBe(5);
    expect(rules.conditional_rules).toEqual([]);
  });

  it('creates stable, unique faction and event identifiers', () => {
    expect(defaultFaction(1).id).toBe('faction-1');
    expect(defaultFaction(1).population).toBe(100);
    expect(defaultEvent('faction-1').id).not.toBe(defaultEvent('faction-1').id);
    expect(defaultUniverseDefinition().seed).toBe(42);
  });

  it('derives relationship status from score sign', () => {
    expect(statusForScore(10)).toBe('cooperation');
    expect(statusForScore(-5)).toBe('hostility');
    expect(statusForScore(0)).toBe('neutral');
  });
});
