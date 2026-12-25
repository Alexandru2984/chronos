import { useState } from 'react';
import { api, ApiError } from '../../api/client';
import type { ConditionalRule, Universe } from '../../api/types';
import { ConditionEditor } from '../../components/ConditionEditor';
import { EffectEditor } from '../../components/EffectEditor';
import { ErrorState } from '../../components/ui';

export function RulesTab({
  universe,
  readOnly,
  onChanged,
}: {
  universe: Universe;
  readOnly: boolean;
  onChanged: (u: Universe) => void;
}) {
  const [rules, setRules] = useState(universe.config.rules);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  type NumericRuleKey = Exclude<keyof typeof rules, 'conditional_rules'>;
  const numericFields: Array<[NumericRuleKey, string]> = [
    ['food_production_per_population', 'Food production per population'],
    ['food_consumption_per_population', 'Food consumption per population'],
    ['energy_production_per_population', 'Energy production per population'],
    ['energy_consumption_per_population', 'Energy consumption per population'],
    ['materials_production_divisor', 'Materials divisor'],
    ['population_growth_basis_points', 'Population growth (basis points)'],
    ['population_decline_basis_points', 'Population decline (basis points)'],
    ['shortage_stability_penalty', 'Shortage stability penalty'],
    ['stability_recovery', 'Stability recovery'],
    ['technology_growth_basis_points', 'Technology growth (basis points)'],
  ];

  const updateRule = (index: number, patch: Partial<ConditionalRule>) => {
    setRules({ ...rules, conditional_rules: (rules.conditional_rules ?? []).map((r, i) => (i === index ? { ...r, ...patch } : r)) });
  };

  const save = async () => {
    setError('');
    setNotice('');
    if (rules.materials_production_divisor < 1) {
      setError('Materials divisor must be at least 1.');
      return;
    }
    for (const cr of rules.conditional_rules ?? []) {
      if (!cr.name.trim()) {
        setError('Every conditional rule needs a name.');
        return;
      }
      if (cr.conditions.length === 0 || cr.effects.length === 0) {
        setError(`Conditional rule "${cr.name}" needs at least one condition and one effect.`);
        return;
      }
    }
    setBusy(true);
    try {
      const config = { ...universe.config, rules };
      const res = await api.patchUniverse(universe.id, { config });
      onChanged(res.universe);
      setNotice('Rules saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Save failed');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <section className="card flex flex-col gap-3">
        <h2 className="text-base font-semibold text-slate-900 dark:text-white">Simulation laws</h2>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {numericFields.map(([key, label]) => (
            <div key={key}>
              <label className="label">{label}</label>
              <input
                type="number"
                aria-label={label}
                className="input font-mono"
                value={rules[key]}
                min={0}
                disabled={readOnly}
                onChange={(e) =>
                  setRules({ ...rules, [key]: Math.max(0, Number.isFinite(Number(e.target.value)) ? Number(e.target.value) : 0) })
                }
              />
            </div>
          ))}
        </div>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          One basis point equals 0.01%. Shortages reduce population and stability; otherwise population grows and stability recovers.
        </p>
      </section>

      <section className="card flex flex-col gap-3">
        <div className="flex items-center justify-between">
          <h2 className="text-base font-semibold text-slate-900 dark:text-white">Conditional rules</h2>
          {!readOnly ? (
            <button
              className="btn-secondary px-3 py-1.5 text-xs"
              onClick={() =>
                setRules({
                  ...rules,
                  conditional_rules: [
                    ...(rules.conditional_rules ?? []),
                    {
                      id: `rule_${Date.now().toString(36)}`,
                      name: '',
                      description: '',
                      priority: 0,
                      conditions: [],
                      effects: [],
                    },
                  ],
                })
              }
            >
              + Add rule
            </button>
          ) : null}
        </div>
        {(rules.conditional_rules ?? []).length === 0 ? (
          <p className="text-sm text-slate-500 dark:text-slate-400">
            No conditional rules. These apply their effects after stability updates whenever their predicate holds.
          </p>
        ) : null}
        {(rules.conditional_rules ?? []).map((rule, index) => (
          <div key={index} className="flex flex-col gap-2 rounded-lg border border-slate-200 p-3 dark:border-ink-700">
            <div className="flex flex-wrap items-end gap-2">
              <div className="min-w-[180px] flex-1">
                <label className="label">Name</label>
                <input aria-label="Rule name" className="input" value={rule.name} disabled={readOnly} onChange={(e) => updateRule(index, { name: e.target.value })} />
              </div>
              <div>
                <label className="label">Priority</label>
                <input
                  type="number"
                  aria-label="Rule priority"
                  className="input w-24 font-mono"
                  value={rule.priority}
                  disabled={readOnly}
                  onChange={(e) => updateRule(index, { priority: Number(e.target.value) })}
                />
              </div>
              <label className="flex items-center gap-2 pb-2 text-sm text-slate-600 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={Boolean(rule.match_any)}
                  disabled={readOnly}
                  onChange={(e) => updateRule(index, { match_any: e.target.checked })}
                />
                Match any condition (OR)
              </label>
              {!readOnly ? (
                <button
                  className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400"
                  onClick={() => setRules({ ...rules, conditional_rules: (rules.conditional_rules ?? []).filter((_, i) => i !== index) })}
                >
                  Delete rule
                </button>
              ) : null}
            </div>
            <div>
              <label className="label">Conditions (AND unless OR is selected)</label>
              <div className="flex flex-col gap-2">
                {rule.conditions.map((cond, ci) => (
                  <ConditionEditor
                    key={ci}
                    condition={cond}
                    factions={universe.config.factions}
                    onChange={(next) => updateRule(index, { conditions: rule.conditions.map((c, i) => (i === ci ? next : c)) })}
                    onRemove={() => updateRule(index, { conditions: rule.conditions.filter((_, i) => i !== ci) })}
                  />
                ))}
                {!readOnly ? (
                  <button
                    className="btn-ghost self-start px-2 py-1 text-xs"
                    onClick={() =>
                      updateRule(index, {
                        conditions: [...rule.conditions, { field: 'population', operator: 'gt', value: 0 }],
                      })
                    }
                  >
                    + Condition
                  </button>
                ) : null}
              </div>
            </div>
            <div>
              <label className="label">Effects</label>
              <div className="flex flex-col gap-2">
                {rule.effects.map((effect, ei) => (
                  <EffectEditor
                    key={ei}
                    effect={effect}
                    factions={universe.config.factions}
                    onChange={(next) => updateRule(index, { effects: rule.effects.map((ef, i) => (i === ei ? next : ef)) })}
                    onRemove={() => updateRule(index, { effects: rule.effects.filter((_, i) => i !== ei) })}
                  />
                ))}
                {!readOnly ? (
                  <button
                    className="btn-ghost self-start px-2 py-1 text-xs"
                    onClick={() =>
                      updateRule(index, {
                        effects: [...rule.effects, { kind: 'resource', resource: 'food', amount: 1, source_faction_id: universe.config.factions[0]?.id }],
                      })
                    }
                  >
                    + Effect
                  </button>
                ) : null}
              </div>
            </div>
          </div>
        ))}
      </section>

      {error ? <ErrorState message={error} /> : null}
      {notice ? <p className="text-sm text-emerald-600 dark:text-emerald-400">{notice}</p> : null}
      {!readOnly ? (
        <div className="flex justify-end">
          <button className="btn-primary" onClick={() => void save()} disabled={busy}>
            {busy ? 'Saving…' : 'Save rules'}
          </button>
        </div>
      ) : null}
    </div>
  );
}
