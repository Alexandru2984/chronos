import type { ConditionalRule, Faction, Rules } from '../types';
import { defaultPredicate, EffectsEditor, PredicateEditor } from './ExpressionEditor';
import { Field, Panel } from './ui';

interface Props {
  rules: Rules;
  onChange: (rules: Rules) => void;
  factions: Faction[];
  disabled?: boolean;
}

const ruleFields: Array<{ key: keyof Rules; label: string; hint?: string; max?: number }> = [
  { key: 'food_production_per_population', label: 'Food production per population' },
  { key: 'food_consumption_per_population', label: 'Food consumption per population' },
  { key: 'energy_production_per_population', label: 'Energy production per population' },
  { key: 'energy_consumption_per_population', label: 'Energy consumption per population' },
  { key: 'materials_production_per_ten_population', label: 'Materials per 10 population' },
  { key: 'population_growth_basis_points', label: 'Growth (bps)', hint: '100 bps = 1% per tick' },
  { key: 'shortage_population_decline_basis_points', label: 'Shortage decline (bps)', hint: '200 bps = 2% per tick' },
  { key: 'shortage_stability_penalty', label: 'Shortage stability penalty' },
  { key: 'normal_stability_recovery', label: 'Normal stability recovery' },
  { key: 'technology_production_bonus_per_point_bps', label: 'Tech production bonus (bps/point)', max: 10 },
  { key: 'technology_stability_bonus_per_point_bps', label: 'Tech stability bonus (bps/point)', max: 10 },
];

export function RulesEditor({ rules, onChange, factions, disabled }: Props) {
  const setField = (key: keyof Rules, value: number) => {
    onChange({ ...rules, [key]: value });
  };
  const conditional = rules.conditional_rules ?? [];
  const updateRule = (idx: number, patch: Partial<ConditionalRule>) => {
    onChange({ ...rules, conditional_rules: conditional.map((r, i) => (i === idx ? { ...r, ...patch } : r)) });
  };

  return (
    <div className="space-y-5">
      <Panel>
        <h2 className="text-lg font-bold mb-4">Core simulation rules</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {ruleFields.map(({ key, label, hint, max }) => (
            <Field key={key} label={label} hint={hint} htmlFor={`rule-${key}`}>
              <input
                id={`rule-${key}`}
                type="number"
                min={0}
                max={max ?? 100000}
                className="ch-input"
                value={Number(rules[key])}
                disabled={disabled}
                onChange={(e) => setField(key, Math.max(0, Math.min(max ?? 100000, Math.trunc(Number(e.target.value) || 0))))}
              />
            </Field>
          ))}
        </div>
      </Panel>

      <div className="flex items-center justify-between">
        <h2 className="text-lg font-bold">Conditional rules</h2>
        {!disabled && (
          <button type="button"
            className="ch-btn ch-btn-primary text-xs"
            onClick={() => onChange({
              ...rules,
              conditional_rules: [...conditional, {
                id: `rule-${conditional.length + 1}`,
                name: `Conditional rule ${conditional.length + 1}`,
                priority: (conditional.length + 1) * 10,
                once: true,
                predicate: defaultPredicate(),
                effects: [{ target_faction_id: factions[0]?.id ?? '', resource: 'stability', delta: 10 }],
              }],
            })}
            disabled={conditional.length >= 64}
          >
            + Add conditional rule
          </button>
        )}
      </div>
      {conditional.map((cr, idx) => (
        <Panel key={idx}>
          <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
            <span className="font-semibold">Rule #{idx + 1}</span>
            {!disabled && (
              <button type="button" className="ch-btn ch-btn-danger text-xs" onClick={() => onChange({ ...rules, conditional_rules: conditional.filter((_, i) => i !== idx) })}>
                Remove
              </button>
            )}
          </div>
          <div className="grid gap-3 sm:grid-cols-4 mb-3">
            <Field label="Stable ID" htmlFor={`cr-id-${idx}`}>
              <input id={`cr-id-${idx}`} className="ch-input" value={cr.id} disabled={disabled} onChange={(e) => updateRule(idx, { id: e.target.value })} />
            </Field>
            <Field label="Name" htmlFor={`cr-name-${idx}`}>
              <input id={`cr-name-${idx}`} className="ch-input" value={cr.name} disabled={disabled} onChange={(e) => updateRule(idx, { name: e.target.value })} />
            </Field>
            <Field label="Priority" htmlFor={`cr-prio-${idx}`}>
              <input id={`cr-prio-${idx}`} type="number" className="ch-input" value={cr.priority} disabled={disabled} onChange={(e) => updateRule(idx, { priority: Math.trunc(Number(e.target.value) || 0) })} />
            </Field>
            <Field label="Execution" htmlFor={`cr-once-${idx}`}>
              <select id={`cr-once-${idx}`} className="ch-select" value={cr.once ? 'once' : 'every'} disabled={disabled} onChange={(e) => updateRule(idx, { once: e.target.value === 'once' })}>
                <option value="once">Once</option>
                <option value="every">Every matching tick</option>
              </select>
            </Field>
          </div>
          <div className="space-y-3">
            <PredicateEditor prefix={`cr-pred-${idx}`} value={cr.predicate} factions={factions} onChange={(p) => updateRule(idx, { predicate: p })} />
            <EffectsEditor effects={cr.effects ?? []} factions={factions} onChange={(effects) => updateRule(idx, { effects })} />
          </div>
        </Panel>
      ))}
    </div>
  );
}
