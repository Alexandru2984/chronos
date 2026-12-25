import { useState } from 'react';
import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Condition, Rules } from '../api/types';
import { ConditionEditor, RuleEditor, conditionSummary } from './ConditionEditor';
import { defaultRules } from '../lib/defaults';

describe('ConditionEditor', () => {
  it('builds AND/OR groups and removes conditions', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const value: Condition = {
      type: 'group',
      operator: 'and',
      conditions: [{ type: 'comparison', metric: 'food', faction_id: 'alpha', operator: 'gte', value: 100 }],
    };
    render(<ConditionEditor value={value} onChange={onChange} factionIds={['alpha', 'beta']} />);

    await user.click(screen.getByRole('button', { name: '+ Condition' }));
    const first = onChange.mock.calls[0]?.[0] as Condition;
    expect(first.type).toBe('group');
    expect(first.operator).toBe('and');
    expect(first.conditions).toHaveLength(2);

    await user.click(screen.getByRole('button', { name: '+ Group' }));
    const second = onChange.mock.calls[1]?.[0] as Condition;
    expect(second.conditions).toHaveLength(2);
    expect(second.conditions?.[1]?.type).toBe('group');

    await user.selectOptions(screen.getByLabelText('Logical operator'), 'or');
    const third = onChange.mock.calls[2]?.[0] as Condition;
    expect(third.operator).toBe('or');
  });

  it('changes comparison operator and quantifier', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const value: Condition = { type: 'comparison', metric: 'stability', faction_id: '*', operator: 'lt', value: 500 };
    render(<ConditionEditor value={value} onChange={onChange} factionIds={['alpha']} />);

    await user.selectOptions(screen.getByLabelText('Operator'), 'neq');
    expect((onChange.mock.calls[0]?.[0] as Condition).operator).toBe('neq');

    await user.selectOptions(screen.getByLabelText('Quantifier'), 'all');
    expect((onChange.mock.calls[1]?.[0] as Condition).quantifier).toBe('all');
  });

  it('summarizes nested conditions for display', () => {
    const c: Condition = {
      type: 'group',
      operator: 'or',
      conditions: [
        { type: 'comparison', metric: 'food', faction_id: 'alpha', operator: 'lt', value: 10 },
        { type: 'comparison', metric: 'relationship_score', source: 'alpha', target: 'beta', operator: 'eq', value: 50 },
      ],
    };
    expect(conditionSummary(c)).toBe('(alpha food lt 10 OR alpha→beta score eq 50)');
  });
});

describe('RuleEditor', () => {
  function Harness() {
    const [rules, setRules] = useState<Rules>(() => defaultRules());
    return (
      <div>
        <RuleEditor rules={rules} onChange={setRules} factionIds={['alpha', 'beta']} />
        <pre data-testid="rules-json">{JSON.stringify(rules)}</pre>
      </div>
    );
  }

  it('adds and removes conditional rules with stable identifiers and priorities', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    expect(screen.queryByLabelText('Rule ID')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: '+ Add conditional rule' }));
    const idInput = screen.getByLabelText('Rule ID');
    expect(idInput).toHaveValue('rule-1');

    const nameInput = screen.getByLabelText('Name');
    await user.clear(nameInput);
    await user.type(nameInput, 'Boom');

    const priorityInput = screen.getByLabelText('Priority');
    await user.clear(priorityInput);
    await user.type(priorityInput, '25');

    const json = JSON.parse(screen.getByTestId('rules-json').textContent ?? '{}') as Rules;
    expect(json.conditional_rules).toHaveLength(1);
    expect(json.conditional_rules?.[0]?.id).toBe('rule-1');
    expect(json.conditional_rules?.[0]?.name).toBe('Boom');
    expect(json.conditional_rules?.[0]?.priority).toBe(25);
    expect(json.conditional_rules?.[0]?.condition.type).toBe('comparison');

    await user.click(screen.getByRole('button', { name: 'Remove' }));
    expect(screen.queryByLabelText('Rule ID')).not.toBeInTheDocument();
  });

  it('edits base resource rates', async () => {
    const user = userEvent.setup();
    render(<Harness />);
    const foodProd = screen.getByLabelText('Food production / population');
    await user.clear(foodProd);
    await user.type(foodProd, '3');
    const json = JSON.parse(screen.getByTestId('rules-json').textContent ?? '{}') as Rules;
    expect(json.food_production_per_pop).toBe(3);
  });
});
