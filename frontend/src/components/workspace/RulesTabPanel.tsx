import React, { useEffect, useState } from 'react';
import { Plus, Save, Trash2 } from 'lucide-react';
import { api, ApiError } from '../../api/client';
import type { Condition, RuleConfig, RuleEffect, SimulationRule, Timeline } from '../../types/chronos';
import { slugifyKey } from '../../utils/format';
import { RuleConfigEditor } from '../RuleConfigEditor';
import { ConditionBuilder } from '../ConditionBuilder';

interface RulesTabPanelProps {
  timeline: Timeline;
  factionKeys: string[];
  readOnly: boolean;
  onUpdated: () => Promise<void>;
}

export function RulesTabPanel({ timeline, factionKeys, readOnly, onUpdated }: RulesTabPanelProps) {
  const [config, setConfig] = useState<RuleConfig>(timeline.config);
  const [rules, setRules] = useState<SimulationRule[]>([]);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  // New declarative rule state
  const [ruleName, setRuleName] = useState('');
  const [ruleKey, setRuleKey] = useState('');
  const [ruleDesc, setRuleDesc] = useState('');
  const [priority, setPriority] = useState(100);
  const [condition, setCondition] = useState<Condition>({ field: 'stability', op: 'gte', value: 700 });
  const [effect, setEffect] = useState<RuleEffect>({
    target_faction_key: 'all',
    food_production_bps_delta: 0,
    energy_production_bps_delta: 0,
    population_growth_bps_delta: 50,
    technology_delta: 0,
  });

  const loadRules = async () => {
    try {
      const res = await api.listRules(timeline.id);
      setRules(res.rules || []);
    } catch {
      setRules([]);
    }
  };

  useEffect(() => {
    setConfig(timeline.config);
    void loadRules();
  }, [timeline.id, timeline.config]);

  const handleSaveConfig = async () => {
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await api.updateTimeline(timeline.id, {
        name: timeline.name,
        description: timeline.description,
        config,
      });
      await onUpdated();
      setNotice('Timeline simulation laws saved.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to save rule configuration');
    } finally {
      setBusy(false);
    }
  };

  const handleCreateRule = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setNotice('');
    setBusy(true);
    try {
      await api.createRule(timeline.id, {
        key: slugifyKey(ruleKey || ruleName),
        name: ruleName.trim(),
        description: ruleDesc.trim(),
        priority,
        enabled: true,
        condition,
        effect,
      });
      setRuleName('');
      setRuleKey('');
      setRuleDesc('');
      await loadRules();
      setNotice('Declarative rule added to this timeline.');
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Invalid rule specification');
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteRule = async (ruleId: string) => {
    setError('');
    try {
      await api.deleteRule(timeline.id, ruleId);
      await loadRules();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to delete rule');
    }
  };

  return (
    <div className="space-y-6">
      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}
      {notice && (
        <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-700 dark:text-emerald-300">
          {notice}
        </div>
      )}

      <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h3 className="text-base font-semibold text-slate-900 dark:text-white">
            Timeline Simulation Rates ({timeline.name})
          </h3>
          {!readOnly && (
            <button
              type="button"
              disabled={busy}
              onClick={handleSaveConfig}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
            >
              <Save className="w-3.5 h-3.5" />
              Save Timeline Laws
            </button>
          )}
        </div>
        <RuleConfigEditor value={config} onChange={setConfig} disabled={readOnly} />
      </section>

      <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <h3 className="text-base font-semibold text-slate-900 dark:text-white">
          Declarative Conditional Rules ({rules.length})
        </h3>

        {rules.length === 0 ? (
          <p className="text-sm text-slate-500">No conditional rules defined on this timeline yet.</p>
        ) : (
          <div className="space-y-2.5">
            {rules.map((r) => (
              <div
                key={r.id || r.key}
                className="flex flex-wrap items-start justify-between gap-3 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/60 p-3.5"
              >
                <div className="space-y-1">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold text-sm">{r.name}</span>
                    <span className="text-xs font-mono text-slate-500">{r.key}</span>
                    <span className="text-[11px] px-2 py-0.5 rounded bg-cosmos-500/15 text-cosmos-600 dark:text-cosmos-300 font-mono">
                      Priority {r.priority}
                    </span>
                  </div>
                  {r.description && <p className="text-xs text-slate-500">{r.description}</p>}
                  <p className="text-[11px] font-mono text-slate-600 dark:text-slate-400">
                    Condition: {JSON.stringify(r.condition)}
                  </p>
                  <p className="text-[11px] font-mono text-emerald-700 dark:text-emerald-400">
                    Effect: {JSON.stringify(r.effect)}
                  </p>
                </div>
                {!readOnly && r.id && (
                  <button
                    type="button"
                    onClick={() => handleDeleteRule(r.id!)}
                    aria-label={`Delete rule ${r.name}`}
                    className="p-1.5 text-slate-400 hover:text-rose-500"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}

        {!readOnly && (
          <form onSubmit={handleCreateRule} className="pt-4 border-t border-slate-200 dark:border-slate-800 space-y-4">
            <h4 className="text-sm font-semibold">Add Conditional Rule</h4>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <label className="block space-y-1">
                <span className="text-xs font-medium">Rule Name *</span>
                <input
                  type="text"
                  required
                  value={ruleName}
                  onChange={(e) => setRuleName(e.target.value)}
                  placeholder="e.g. Golden Age Bonus"
                  className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-xs font-medium">Stable Key</span>
                <input
                  type="text"
                  value={ruleKey}
                  onChange={(e) => setRuleKey(e.target.value)}
                  placeholder="auto-from-name"
                  className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm font-mono"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-xs font-medium">Priority (lower runs first)</span>
                <input
                  type="number"
                  min={0}
                  max={100000}
                  value={priority}
                  onChange={(e) => setPriority(parseInt(e.target.value, 10) || 100)}
                  className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm font-mono"
                />
              </label>
            </div>

            <div className="space-y-1.5">
              <span className="text-xs font-medium">Declarative Predicate</span>
              <ConditionBuilder value={condition} onChange={setCondition} factionKeys={factionKeys} />
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-5 gap-3">
              <label className="block space-y-1">
                <span className="text-[11px] text-slate-500">Target Faction</span>
                <select
                  value={effect.target_faction_key || 'all'}
                  onChange={(e) => setEffect({ ...effect, target_faction_key: e.target.value })}
                  className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1.5 text-xs"
                >
                  <option value="all">All Factions</option>
                  {factionKeys.map((k) => (
                    <option key={k} value={k}>
                      {k}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block space-y-1">
                <span className="text-[11px] text-slate-500">Food Prod Delta (bps)</span>
                <input
                  type="number"
                  value={effect.food_production_bps_delta || 0}
                  onChange={(e) => setEffect({ ...effect, food_production_bps_delta: parseInt(e.target.value, 10) || 0 })}
                  className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1.5 text-xs font-mono"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-[11px] text-slate-500">Energy Prod Delta (bps)</span>
                <input
                  type="number"
                  value={effect.energy_production_bps_delta || 0}
                  onChange={(e) => setEffect({ ...effect, energy_production_bps_delta: parseInt(e.target.value, 10) || 0 })}
                  className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1.5 text-xs font-mono"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-[11px] text-slate-500">Pop Growth Delta (bps)</span>
                <input
                  type="number"
                  value={effect.population_growth_bps_delta || 0}
                  onChange={(e) => setEffect({ ...effect, population_growth_bps_delta: parseInt(e.target.value, 10) || 0 })}
                  className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1.5 text-xs font-mono"
                />
              </label>
              <label className="block space-y-1">
                <span className="text-[11px] text-slate-500">Tech Delta / Tick</span>
                <input
                  type="number"
                  value={effect.technology_delta || 0}
                  onChange={(e) => setEffect({ ...effect, technology_delta: parseInt(e.target.value, 10) || 0 })}
                  className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1.5 text-xs font-mono"
                />
              </label>
            </div>

            <button
              type="submit"
              disabled={busy || !ruleName.trim()}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
            >
              <Plus className="w-3.5 h-3.5" />
              Add Conditional Rule
            </button>
          </form>
        )}
      </section>
    </div>
  );
}
