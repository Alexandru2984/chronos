import { Plus, RotateCcw, Save, Scale, Trash2 } from 'lucide-react';
import {
  DEFAULT_BASE_RULES,
  RULE_PARAMETERS,
  type BaseRules,
  type ConditionalRule,
  type FactionState,
  type RuleModifierAction,
  type RuleSet,
} from '../types/models';
import { ConditionBuilder } from './ConditionBuilder';

interface RuleEditorPanelProps {
  rules: RuleSet;
  factions?: FactionState[];
  readOnly?: boolean;
  scopeLabel?: string;
  onChange: (next: RuleSet) => void;
  onSave?: () => Promise<void>;
  saving?: boolean;
}

export function RuleEditorPanel({
  rules,
  factions = [],
  readOnly = false,
  scopeLabel = 'Simulation Laws & Declarative Rules',
  onChange,
  onSave,
  saving = false,
}: RuleEditorPanelProps) {
  const updateBase = (key: keyof BaseRules, val: number) => {
    onChange({
      ...rules,
      base_rules: {
        ...rules.base_rules,
        [key]: Math.trunc(val),
      },
    });
  };

  const resetDefaults = () => {
    onChange({
      ...rules,
      base_rules: { ...DEFAULT_BASE_RULES },
    });
  };

  const addConditionalRule = () => {
    const idx = rules.conditional_rules.length + 1;
    let id = `rule-${idx}`;
    let n = idx;
    while (rules.conditional_rules.some((r) => r.id === id)) {
      n++;
      id = `rule-${n}`;
    }
    const created: ConditionalRule = {
      id,
      name: `Declarative Law ${idx}`,
      description: '',
      priority: idx * 10,
      enabled: true,
      condition: {
        field: 'stability',
        operator: 'gte',
        value: 750,
      },
      actions: [
        {
          parameter: 'population_growth_bps',
          operation: 'add',
          value: 50,
        },
      ],
    };
    onChange({
      ...rules,
      conditional_rules: [...rules.conditional_rules, created],
    });
  };

  const updateConditionalRule = (idx: number, patch: Partial<ConditionalRule>) => {
    const next = rules.conditional_rules.map((cr, i) => (i === idx ? { ...cr, ...patch } : cr));
    onChange({ ...rules, conditional_rules: next });
  };

  const removeConditionalRule = (idx: number) => {
    onChange({
      ...rules,
      conditional_rules: rules.conditional_rules.filter((_, i) => i !== idx),
    });
  };

  const updateAction = (ruleIdx: number, actionIdx: number, patch: Partial<RuleModifierAction>) => {
    const cr = rules.conditional_rules[ruleIdx];
    const nextActions = cr.actions.map((a, i) => (i === actionIdx ? { ...a, ...patch } : a));
    updateConditionalRule(ruleIdx, { actions: nextActions });
  };

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
          <div>
            <h3 className="text-base font-semibold flex items-center gap-2">
              <Scale className="w-4 h-4 text-sky-500" />
              {scopeLabel}
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              10,000 bps = 1.00 resource unit per population unit per tick (or 100% rate). 100 bps = 1.00%.
            </p>
          </div>
          {!readOnly && (
            <button
              type="button"
              onClick={resetDefaults}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            >
              <RotateCcw className="w-3.5 h-3.5" />
              Reset Section 8.1 Defaults
            </button>
          )}
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
          <RateInput
            label="Food Production (bps)"
            hint={`${(rules.base_rules.food_production_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.food_production_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('food_production_bps', Math.max(0, v))}
          />
          <RateInput
            label="Food Consumption (bps)"
            hint={`${(rules.base_rules.food_consumption_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.food_consumption_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('food_consumption_bps', Math.max(0, v))}
          />
          <RateInput
            label="Energy Production (bps)"
            hint={`${(rules.base_rules.energy_production_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.energy_production_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('energy_production_bps', Math.max(0, v))}
          />
          <RateInput
            label="Energy Consumption (bps)"
            hint={`${(rules.base_rules.energy_consumption_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.energy_consumption_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('energy_consumption_bps', Math.max(0, v))}
          />
          <RateInput
            label="Materials Production (bps)"
            hint={`${(rules.base_rules.materials_production_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.materials_production_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('materials_production_bps', Math.max(0, v))}
          />
          <RateInput
            label="Materials Consumption (bps)"
            hint={`${(rules.base_rules.materials_consumption_bps / 10000).toFixed(2)} units/pop/tick`}
            value={rules.base_rules.materials_consumption_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('materials_consumption_bps', Math.max(0, v))}
          />
          <RateInput
            label="Population Growth (bps)"
            hint={`+${(rules.base_rules.population_growth_bps / 100).toFixed(2)}% per normal tick`}
            value={rules.base_rules.population_growth_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('population_growth_bps', Math.max(0, Math.min(10000, v)))}
          />
          <RateInput
            label="Shortage Population Decline (bps)"
            hint={`-${(rules.base_rules.shortage_population_decline_bps / 100).toFixed(2)}% per shortage tick`}
            value={rules.base_rules.shortage_population_decline_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('shortage_population_decline_bps', Math.max(0, Math.min(10000, v)))}
          />
          <RateInput
            label="Shortage Stability Penalty"
            hint="Points lost per shortage tick"
            value={rules.base_rules.shortage_stability_penalty}
            disabled={readOnly}
            onChange={(v) => updateBase('shortage_stability_penalty', Math.max(0, Math.min(1000, v)))}
          />
          <RateInput
            label="Normal Stability Recovery"
            hint="Points gained per normal tick"
            value={rules.base_rules.normal_stability_recovery}
            disabled={readOnly}
            onChange={(v) => updateBase('normal_stability_recovery', Math.max(0, Math.min(1000, v)))}
          />
          <RateInput
            label="Tech Production Modifier (bps/tech)"
            hint="Production bonus bps per technology point"
            value={rules.base_rules.tech_production_modifier_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('tech_production_modifier_bps', Math.max(-10000, Math.min(10000, v)))}
          />
          <RateInput
            label="Tech Consumption Reduction (bps/tech)"
            hint="Consumption reduction bps per technology point"
            value={rules.base_rules.tech_consumption_reduction_bps}
            disabled={readOnly}
            onChange={(v) => updateBase('tech_consumption_reduction_bps', Math.max(-10000, Math.min(10000, v)))}
          />
        </div>
      </div>

      {/* Prioritized Declarative Conditional Rules */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
          <div>
            <h3 className="text-base font-semibold">
              Prioritized Declarative Conditional Rules ({rules.conditional_rules.length})
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Evaluated deterministically in ascending priority order (tie-broken by stable rule ID).
            </p>
          </div>
          {!readOnly && (
            <button
              type="button"
              onClick={addConditionalRule}
              data-testid="add-conditional-rule-btn"
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm font-semibold bg-indigo-600 hover:bg-indigo-500 text-white"
            >
              <Plus className="w-4 h-4" />
              Add Conditional Rule
            </button>
          )}
        </div>

        {rules.conditional_rules.length === 0 ? (
          <div className="text-sm text-slate-500 dark:text-slate-400 py-4 text-center border border-dashed border-slate-300 dark:border-slate-700 rounded-lg">
            No conditional rules defined. Base rules apply uniformly every tick.
          </div>
        ) : (
          <div className="space-y-4">
            {rules.conditional_rules.map((cr, idx) => (
              <div
                key={cr.id}
                className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 space-y-3 bg-slate-50/50 dark:bg-slate-950/40"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2 flex-1">
                    <span className="text-xs font-mono px-2 py-0.5 rounded bg-slate-200 dark:bg-slate-800">
                      {cr.id}
                    </span>
                    <input
                      type="text"
                      disabled={readOnly}
                      aria-label={`Rule ${cr.id} name`}
                      value={cr.name}
                      onChange={(e) => updateConditionalRule(idx, { name: e.target.value })}
                      className="px-2.5 py-1 rounded-md text-sm font-semibold border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                    />
                    <label className="flex items-center gap-1 text-xs font-medium">
                      Priority:
                      <input
                        type="number"
                        disabled={readOnly}
                        aria-label={`Rule ${cr.id} priority`}
                        value={cr.priority}
                        onChange={(e) => updateConditionalRule(idx, { priority: Number(e.target.value) || 0 })}
                        className="w-20 px-2 py-1 rounded-md text-xs border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                      />
                    </label>
                    <label className="flex items-center gap-1.5 text-xs font-medium">
                      <input
                        type="checkbox"
                        disabled={readOnly}
                        checked={cr.enabled}
                        onChange={(e) => updateConditionalRule(idx, { enabled: e.target.checked })}
                      />
                      Enabled
                    </label>
                  </div>
                  {!readOnly && (
                    <button
                      type="button"
                      aria-label={`Delete rule ${cr.name}`}
                      onClick={() => removeConditionalRule(idx)}
                      className="p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40 rounded-lg"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  )}
                </div>

                <ConditionBuilder
                  value={cr.condition}
                  factions={factions}
                  onChange={(nextCond) => updateConditionalRule(idx, { condition: nextCond })}
                />

                <div className="space-y-2">
                  <div className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                    Then Modify Rule Parameters
                  </div>
                  {cr.actions.map((act, aIdx) => (
                    <div key={aIdx} className="grid grid-cols-1 sm:grid-cols-12 gap-2">
                      <select
                        disabled={readOnly}
                        aria-label="Rule action parameter"
                        value={act.parameter}
                        onChange={(e) =>
                          updateAction(idx, aIdx, { parameter: e.target.value as keyof BaseRules })
                        }
                        className="sm:col-span-6 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                      >
                        {RULE_PARAMETERS.map((p) => (
                          <option key={p.value} value={p.value}>
                            {p.label}
                          </option>
                        ))}
                      </select>
                      <select
                        disabled={readOnly}
                        aria-label="Rule action operation"
                        value={act.operation}
                        onChange={(e) =>
                          updateAction(idx, aIdx, { operation: e.target.value as 'add' | 'set' })
                        }
                        className="sm:col-span-3 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                      >
                        <option value="add">Add (+/-)</option>
                        <option value="set">Set (=)</option>
                      </select>
                      <input
                        type="number"
                        disabled={readOnly}
                        aria-label="Rule action value"
                        value={act.value}
                        onChange={(e) => updateAction(idx, aIdx, { value: Number(e.target.value) || 0 })}
                        className="sm:col-span-3 px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                      />
                    </div>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {onSave && !readOnly && (
        <div className="flex justify-end">
          <button
            type="button"
            disabled={saving}
            onClick={() => void onSave()}
            data-testid="save-rules-btn"
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50 shadow-sm"
          >
            <Save className="w-4 h-4" />
            {saving ? 'Saving Rules...' : 'Save Timeline Simulation Rules'}
          </button>
        </div>
      )}
    </div>
  );
}

function RateInput({
  label,
  hint,
  value,
  disabled,
  onChange,
}: {
  label: string;
  hint: string;
  value: number;
  disabled?: boolean;
  onChange: (v: number) => void;
}) {
  return (
    <div className="p-3 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/50">
      <label className="block text-xs font-semibold text-slate-700 dark:text-slate-200">{label}</label>
      <input
        type="number"
        aria-label={label}
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(Number(e.target.value) || 0)}
        className="mt-1.5 w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
      />
      <div className="mt-1 text-[11px] text-slate-500 dark:text-slate-400">{hint}</div>
    </div>
  );
}
