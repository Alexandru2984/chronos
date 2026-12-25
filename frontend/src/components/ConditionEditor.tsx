import type { Condition, ConditionOperator, RuleEffects, Rules, ConditionalRule } from '../api/types';
import { Button, Checkbox, Input, Select } from './ui';

const operatorLabels: Record<ConditionOperator, string> = {
  gt: '> greater than',
  gte: '>= greater than or equal',
  lt: '< less than',
  lte: '<= less than or equal',
  eq: '= equal',
  neq: '!= not equal',
};

const factionMetrics = [
  ['population', 'Population'],
  ['food', 'Food'],
  ['energy', 'Energy'],
  ['materials', 'Materials'],
  ['technology', 'Technology'],
  ['stability', 'Stability'],
] as const;

const aggregateMetrics = [
  ['total_population', 'Total population'],
  ['total_food', 'Total food'],
  ['total_energy', 'Total energy'],
  ['total_materials', 'Total materials'],
  ['avg_stability', 'Average stability'],
  ['min_stability', 'Minimum stability'],
  ['max_stability', 'Maximum stability'],
] as const;

export function defaultCondition(factionId = '*'): Condition {
  return { type: 'comparison', metric: 'food', faction_id: factionId, operator: 'gte', value: 100 };
}

function conditionSummary(c: Condition): string {
  if (c.type === 'group') {
    const op = c.operator === 'or' ? 'OR' : 'AND';
    return `(${(c.conditions ?? []).map(conditionSummary).join(` ${op} `)})`;
  }
  const metric = c.metric === 'relationship_score' ? `${c.source}→${c.target} score` : `${c.faction_id === '*' || !c.faction_id ? 'any' : c.faction_id} ${c.metric}`;
  return `${metric} ${c.operator} ${c.value}`;
}

export { conditionSummary };

export function ConditionEditor({
  value,
  onChange,
  factionIds,
  depth = 0,
  disabled = false,
}: {
  value: Condition;
  onChange: (next: Condition) => void;
  factionIds: string[];
  depth?: number;
  disabled?: boolean;
}) {
  if (value.type === 'group') {
    const op = value.operator === 'or' ? 'or' : 'and';
    const children = value.conditions ?? [];
    return (
      <div className="rounded-lg border bg-slate-50 p-3 dark:bg-slate-900/50">
        <div className="flex flex-wrap items-end gap-2">
          <Select
            label="Logical operator"
            value={op}
            disabled={disabled}
            onChange={(e) =>
              onChange({ type: 'group', operator: e.target.value === 'or' ? 'or' : 'and', conditions: children })
            }
            containerClassName="w-40"
          >
            <option value="and">AND (all true)</option>
            <option value="or">OR (any true)</option>
          </Select>
          {!disabled && depth < 3 && (
            <>
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  onChange({
                    type: 'group',
                    operator: op,
                    conditions: [...children, { type: 'comparison', metric: 'food', faction_id: '*', operator: 'gte', value: 0 }],
                  })
                }
              >
                + Condition
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  onChange({
                    type: 'group',
                    operator: op,
                    conditions: [...children, { type: 'group', operator: 'and', conditions: [{ type: 'comparison', metric: 'stability', faction_id: '*', operator: 'gte', value: 0 }] }],
                  })
                }
              >
                + Group
              </Button>
            </>
          )}
        </div>
        <div className="mt-3 space-y-2">
          {children.length === 0 && (
            <p className="text-xs text-rose-600 dark:text-rose-400">A group needs at least one condition.</p>
          )}
          {children.map((child, index) => (
            <div key={index} className="relative rounded-lg border bg-white p-2 dark:bg-slate-950/60">
              <div className="mb-1 flex items-center justify-between">
                <span className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">Condition {index + 1}</span>
                {!disabled && (
                  <button
                    type="button"
                    className="text-xs text-rose-600 hover:underline dark:text-rose-400"
                    onClick={() =>
                      onChange({ type: 'group', operator: op, conditions: children.filter((_, i) => i !== index) })
                    }
                  >
                    Remove
                  </button>
                )}
              </div>
              <ConditionEditor
                value={child}
                factionIds={factionIds}
                depth={depth + 1}
                disabled={disabled}
                onChange={(next) => {
                  const copy = [...children];
                  copy[index] = next;
                  onChange({ type: 'group', operator: op, conditions: copy });
                }}
              />
            </div>
          ))}
        </div>
      </div>
    );
  }

  const metric = value.metric ?? 'food';
  const isRelationship = metric === 'relationship_score';
  const isAggregate = aggregateMetrics.some(([m]) => m === metric);
  const operator = (value.operator as ConditionOperator | undefined) ?? 'gte';

  const update = (patch: Partial<Condition>) => {
    const next: Condition = {
      type: 'comparison',
      metric: patch.metric ?? metric,
      operator: patch.operator ?? operator,
      value: patch.value ?? value.value ?? 0,
    };
    const nextMetric = next.metric ?? 'food';
    if (nextMetric === 'relationship_score') {
      next.source = patch.source ?? value.source ?? factionIds[0] ?? 'alpha';
      next.target = patch.target ?? value.target ?? factionIds[1] ?? factionIds[0] ?? 'alpha';
    } else if (!aggregateMetrics.some(([m]) => m === nextMetric)) {
      next.faction_id = patch.faction_id ?? value.faction_id ?? '*';
      next.quantifier = patch.quantifier ?? value.quantifier ?? 'any';
    }
    onChange(next);
  };

  return (
    <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
      <Select
        label="Metric"
        value={metric}
        disabled={disabled}
        onChange={(e) => update({ metric: e.target.value })}
      >
        <optgroup label="Faction metrics">
          {factionMetrics.map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </optgroup>
        <optgroup label="Universe metrics">
          {aggregateMetrics.map(([id, label]) => (
            <option key={id} value={id}>
              {label}
            </option>
          ))}
        </optgroup>
        <option value="relationship_score">Relationship score</option>
      </Select>

      {isRelationship ? (
        <>
          <Select
            label="Source faction"
            value={value.source ?? factionIds[0] ?? ''}
            disabled={disabled}
            onChange={(e) => update({ source: e.target.value })}
          >
            {factionIds.map((id) => (
              <option key={id} value={id}>
                {id}
              </option>
            ))}
          </Select>
          <Select
            label="Target faction"
            value={value.target ?? factionIds[1] ?? factionIds[0] ?? ''}
            disabled={disabled}
            onChange={(e) => update({ target: e.target.value })}
          >
            {factionIds.map((id) => (
              <option key={id} value={id}>
                {id}
              </option>
            ))}
          </Select>
        </>
      ) : isAggregate ? (
        <div className="hidden lg:block" />
      ) : (
        <>
          <Select
            label="Faction"
            value={value.faction_id ?? '*'}
            disabled={disabled}
            onChange={(e) => update({ faction_id: e.target.value })}
          >
            <option value="*">All / any faction</option>
            {factionIds.map((id) => (
              <option key={id} value={id}>
                {id}
              </option>
            ))}
          </Select>
          {(value.faction_id ?? '*') === '*' && (
            <Select
              label="Quantifier"
              value={value.quantifier ?? 'any'}
              disabled={disabled}
              onChange={(e) => update({ quantifier: e.target.value === 'all' ? 'all' : 'any' })}
            >
              <option value="any">At least one (any)</option>
              <option value="all">All factions</option>
            </Select>
          )}
        </>
      )}

      <Select
        label="Operator"
        value={operator}
        disabled={disabled}
        onChange={(e) => update({ operator: e.target.value as ConditionOperator })}
      >
        {(Object.keys(operatorLabels) as ConditionOperator[]).map((op) => (
          <option key={op} value={op}>
            {operatorLabels[op]}
          </option>
        ))}
      </Select>
      <Input
        label="Value"
        type="number"
        value={value.value ?? 0}
        disabled={disabled}
        onChange={(e) => update({ value: Number(e.target.value) || 0 })}
      />
    </div>
  );
}

export const ruleEffectFields: Array<{ key: keyof RuleEffects; label: string; hint?: string }> = [
  { key: 'food_production_bonus', label: 'Food production bonus', hint: 'Flat units per tick' },
  { key: 'energy_production_bonus', label: 'Energy production bonus', hint: 'Flat units per tick' },
  { key: 'materials_production_bonus', label: 'Materials production bonus', hint: 'Flat units per tick' },
  { key: 'food_consumption_delta', label: 'Food consumption delta', hint: 'Flat units per tick' },
  { key: 'energy_consumption_delta', label: 'Energy consumption delta', hint: 'Flat units per tick' },
  { key: 'technology_delta', label: 'Technology delta', hint: '-1000 to 1000 per tick' },
  { key: 'stability_delta', label: 'Stability delta', hint: '-1000 to 1000 per tick' },
  { key: 'growth_basis_points_delta', label: 'Growth rate delta', hint: 'Basis points' },
  { key: 'decline_basis_points_delta', label: 'Decline rate delta', hint: 'Basis points' },
];

export const baseRateFields: Array<{ key: keyof Rules; label: string; hint: string }> = [
  { key: 'food_production_per_pop', label: 'Food production / population', hint: 'Units per population per tick' },
  { key: 'food_consumption_per_pop', label: 'Food consumption / population', hint: 'Units per population per tick' },
  { key: 'energy_production_per_pop', label: 'Energy production / population', hint: 'Units per population per tick' },
  { key: 'energy_consumption_per_pop', label: 'Energy consumption / population', hint: 'Units per population per tick' },
  { key: 'materials_per_ten_pop', label: 'Materials per 10 population', hint: 'floor(population / 10) × rate' },
  { key: 'growth_basis_points', label: 'Population growth', hint: 'Basis points (100 = 1%)' },
  { key: 'decline_basis_points', label: 'Shortage population decline', hint: 'Basis points (200 = 2%)' },
  { key: 'shortage_stability_penalty', label: 'Shortage stability penalty', hint: 'Points per tick' },
  { key: 'normal_stability_recovery', label: 'Normal stability recovery', hint: 'Points per tick' },
  { key: 'tech_growth_basis_points', label: 'Technology growth', hint: 'Basis points per tick' },
];

export function RuleEditor({
  rules,
  onChange,
  disabled = false,
  factionIds = [],
}: {
  rules: Rules;
  onChange: (next: Rules) => void;
  disabled?: boolean;
  factionIds?: string[];
}) {
  const conditional = rules.conditional_rules ?? [];
  const updateRule = (index: number, next: ConditionalRule) => {
    const copy = [...conditional];
    copy[index] = next;
    onChange({ ...rules, conditional_rules: copy });
  };
  const addRule = () => {
    let n = conditional.length + 1;
    while (conditional.some((r) => r.id === `rule-${n}`)) n++;
    onChange({
      ...rules,
      conditional_rules: [
        ...conditional,
        {
          id: `rule-${n}`,
          name: `Conditional rule ${n}`,
          priority: (n - 1) * 10,
          enabled: true,
          condition: defaultCondition(factionIds[0] ?? '*'),
          effects: { stability_delta: 5 },
        },
      ],
    });
  };

  return (
    <div className="space-y-6">
      <div>
        <h3 className="text-sm font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
          Base simulation rates
        </h3>
        <div className="mt-3 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {baseRateFields.map((f) => (
            <Input
              key={f.key}
              label={f.label}
              type="number"
              min={0}
              value={rules[f.key] as number}
              disabled={disabled}
              hint={f.hint}
              onChange={(e) => onChange({ ...rules, [f.key]: Number(e.target.value) || 0 })}
            />
          ))}
        </div>
      </div>

      <div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 className="text-sm font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
              Conditional rules
            </h3>
            <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
              Evaluated each tick before production against the state after scheduled events, ordered by priority then ID.
            </p>
          </div>
          {!disabled && (
            <Button size="sm" variant="outline" onClick={addRule}>
              + Add conditional rule
            </Button>
          )}
        </div>
        {conditional.length === 0 && (
          <p className="mt-3 rounded-lg border border-dashed px-4 py-6 text-center text-sm text-slate-500 dark:text-slate-400">
            No conditional rules. Add one to make laws respond to the state of the world.
          </p>
        )}
        <div className="mt-3 space-y-4">
          {conditional.map((rule, index) => (
            <div key={index} className="rounded-xl border p-4">
              <div className="mb-3 flex flex-wrap items-end gap-3">
                <Input
                  label="Rule ID"
                  value={rule.id}
                  disabled={disabled}
                  containerClassName="w-40"
                  onChange={(e) => updateRule(index, { ...rule, id: e.target.value })}
                />
                <Input
                  label="Name"
                  value={rule.name}
                  disabled={disabled}
                  containerClassName="min-w-[180px] flex-1"
                  onChange={(e) => updateRule(index, { ...rule, name: e.target.value })}
                />
                <Input
                  label="Priority"
                  type="number"
                  value={rule.priority}
                  disabled={disabled}
                  containerClassName="w-28"
                  onChange={(e) => updateRule(index, { ...rule, priority: Number(e.target.value) || 0 })}
                />
                <div className="pb-2">
                  <Checkbox
                    label="Enabled"
                    checked={rule.enabled}
                    disabled={disabled}
                    onChange={(e) => updateRule(index, { ...rule, enabled: e.target.checked })}
                  />
                </div>
                {!disabled && (
                  <Button
                    size="sm"
                    variant="ghost"
                    className="mb-1 text-rose-600 dark:text-rose-400"
                    onClick={() => onChange({ ...rules, conditional_rules: conditional.filter((_, i) => i !== index) })}
                  >
                    Remove
                  </Button>
                )}
              </div>
              <div className="space-y-2">
                <h4 className="text-xs font-semibold uppercase tracking-wide text-slate-400">When</h4>
                <ConditionEditor
                  value={rule.condition}
                  factionIds={factionIds}
                  disabled={disabled}
                  onChange={(condition) => updateRule(index, { ...rule, condition })}
                />
              </div>
              <div className="mt-4 space-y-2">
                <h4 className="text-xs font-semibold uppercase tracking-wide text-slate-400">Then apply each tick</h4>
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {ruleEffectFields.map((f) => (
                    <Input
                      key={f.key}
                      label={f.label}
                      type="number"
                      value={rule.effects[f.key] ?? 0}
                      disabled={disabled}
                      hint={f.hint}
                      onChange={(e) =>
                        updateRule(index, {
                          ...rule,
                          effects: { ...rule.effects, [f.key]: Number(e.target.value) || 0 },
                        })
                      }
                    />
                  ))}
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
