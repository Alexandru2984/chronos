import React, { useState } from 'react';
import { Plus, Save, ShieldCheck, Trash2 } from 'lucide-react';
import { api, APIClientError } from '../api/client';
import type {
  ConditionalEvent,
  Condition,
  EventEffects,
  Faction,
  Relationship,
  Rule,
  ScheduledEvent,
  SimConfig,
  Snapshot,
  Timeline,
} from '../types/chronos';
import { ConditionBuilder, defaultLeafCondition } from './ConditionBuilder';
import { Badge, Button, Card, InputField } from './ui';

export function FactionsTab({
  timeline,
  factions,
  relationships,
  canEdit,
  onRefresh,
  onError,
}: {
  timeline: Timeline;
  factions: Faction[];
  relationships: Relationship[];
  canEdit: boolean;
  onRefresh: () => Promise<void>;
  onError: (msg: string) => void;
}) {
  const [editing, setEditing] = useState<Faction>({
    stable_key: '',
    name: '',
    description: '',
    population: 100,
    food: 100,
    energy: 100,
    materials: 100,
    technology: 10,
    stability: 500,
    production_modifiers: { food_bp: 10000, energy_bp: 10000, materials_bp: 10000 },
    consumption_modifiers: { food_bp: 10000, energy_bp: 10000 },
  });
  const [relForm, setRelForm] = useState<Relationship>({
    source_faction_key: factions[0]?.stable_key || '',
    target_faction_key: factions[1]?.stable_key || '',
    score: 0,
    status: 'neutral',
  });

  const handleSaveFaction = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.upsertFaction(timeline.id, editing);
      setEditing({
        stable_key: '',
        name: '',
        description: '',
        population: 100,
        food: 100,
        energy: 100,
        materials: 100,
        technology: 10,
        stability: 500,
        production_modifiers: { food_bp: 10000, energy_bp: 10000, materials_bp: 10000 },
        consumption_modifiers: { food_bp: 10000, energy_bp: 10000 },
      });
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to save faction');
    }
  };

  const handleDeleteFaction = async (key: string) => {
    try {
      await api.deleteFaction(timeline.id, key);
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to delete faction');
    }
  };

  const handleSaveRel = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.upsertRelationship(timeline.id, relForm);
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to save relationship');
    }
  };

  const handleDeleteRel = async (id: string) => {
    try {
      await api.deleteRelationship(timeline.id, id);
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to delete relationship');
    }
  };

  return (
    <div className="space-y-6">
      <Card className="p-5 space-y-4">
        <h3 className="text-base font-semibold">Civilizations & Factions ({factions.length})</h3>
        {factions.length === 0 ? (
          <p className="text-sm text-slate-500">No factions configured on this timeline.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="text-xs uppercase text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="py-2 pr-3">Faction</th>
                  <th className="py-2 px-2 text-right">Pop</th>
                  <th className="py-2 px-2 text-right">Food</th>
                  <th className="py-2 px-2 text-right">Energy</th>
                  <th className="py-2 px-2 text-right">Materials</th>
                  <th className="py-2 px-2 text-right">Tech</th>
                  <th className="py-2 px-2 text-right">Stability</th>
                  {canEdit && <th className="py-2 pl-2 text-right">Actions</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800 font-mono text-xs">
                {factions.map((f) => (
                  <tr key={f.stable_key}>
                    <td className="py-2.5 pr-3 font-sans">
                      <div className="font-semibold text-sm">{f.name}</div>
                      <div className="text-xs text-slate-500 font-mono">{f.stable_key}</div>
                    </td>
                    <td className="py-2.5 px-2 text-right">{f.population}</td>
                    <td className="py-2.5 px-2 text-right">{f.food}</td>
                    <td className="py-2.5 px-2 text-right">{f.energy}</td>
                    <td className="py-2.5 px-2 text-right">{f.materials}</td>
                    <td className="py-2.5 px-2 text-right">{f.technology}</td>
                    <td className="py-2.5 px-2 text-right">{f.stability}</td>
                    {canEdit && (
                      <td className="py-2.5 pl-2 text-right font-sans">
                        <div className="inline-flex gap-1">
                          <Button size="sm" variant="ghost" onClick={() => setEditing({ ...f })}>
                            Edit
                          </Button>
                          <button
                            type="button"
                            onClick={() => void handleDeleteFaction(f.stable_key)}
                            className="p-1.5 text-rose-500 hover:bg-rose-500/10 rounded"
                            aria-label={`Delete ${f.name}`}
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                          </button>
                        </div>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}

        {canEdit && (
          <form onSubmit={handleSaveFaction} className="border-t border-slate-200 pt-4 space-y-3 dark:border-slate-800">
            <h4 className="text-sm font-semibold">Add or Update Faction</h4>
            <div className="grid gap-3 sm:grid-cols-3">
              <InputField
                label="Stable Key"
                required
                placeholder="solaris"
                value={editing.stable_key}
                onChange={(e) => setEditing({ ...editing, stable_key: e.target.value })}
              />
              <InputField
                label="Name"
                required
                placeholder="Solaris Republic"
                value={editing.name}
                onChange={(e) => setEditing({ ...editing, name: e.target.value })}
              />
              <InputField
                label="Description"
                value={editing.description || ''}
                onChange={(e) => setEditing({ ...editing, description: e.target.value })}
              />
            </div>
            <div className="grid gap-3 grid-cols-2 sm:grid-cols-3 lg:grid-cols-6">
              <InputField
                label="Population"
                type="number"
                min={0}
                value={editing.population}
                onChange={(e) => setEditing({ ...editing, population: Number(e.target.value) })}
              />
              <InputField
                label="Food"
                type="number"
                min={0}
                value={editing.food}
                onChange={(e) => setEditing({ ...editing, food: Number(e.target.value) })}
              />
              <InputField
                label="Energy"
                type="number"
                min={0}
                value={editing.energy}
                onChange={(e) => setEditing({ ...editing, energy: Number(e.target.value) })}
              />
              <InputField
                label="Materials"
                type="number"
                min={0}
                value={editing.materials}
                onChange={(e) => setEditing({ ...editing, materials: Number(e.target.value) })}
              />
              <InputField
                label="Tech (0-1000)"
                type="number"
                min={0}
                max={1000}
                value={editing.technology}
                onChange={(e) => setEditing({ ...editing, technology: Number(e.target.value) })}
              />
              <InputField
                label="Stability (0-1000)"
                type="number"
                min={0}
                max={1000}
                value={editing.stability}
                onChange={(e) => setEditing({ ...editing, stability: Number(e.target.value) })}
              />
            </div>
            <div className="grid gap-3 grid-cols-2 sm:grid-cols-5">
              <InputField
                label="Food Prod BP"
                type="number"
                min={0}
                value={editing.production_modifiers.food_bp}
                onChange={(e) =>
                  setEditing({
                    ...editing,
                    production_modifiers: { ...editing.production_modifiers, food_bp: Number(e.target.value) },
                  })
                }
              />
              <InputField
                label="Energy Prod BP"
                type="number"
                min={0}
                value={editing.production_modifiers.energy_bp}
                onChange={(e) =>
                  setEditing({
                    ...editing,
                    production_modifiers: { ...editing.production_modifiers, energy_bp: Number(e.target.value) },
                  })
                }
              />
              <InputField
                label="Materials Prod BP"
                type="number"
                min={0}
                value={editing.production_modifiers.materials_bp}
                onChange={(e) =>
                  setEditing({
                    ...editing,
                    production_modifiers: { ...editing.production_modifiers, materials_bp: Number(e.target.value) },
                  })
                }
              />
              <InputField
                label="Food Cons BP"
                type="number"
                min={0}
                value={editing.consumption_modifiers.food_bp}
                onChange={(e) =>
                  setEditing({
                    ...editing,
                    consumption_modifiers: { ...editing.consumption_modifiers, food_bp: Number(e.target.value) },
                  })
                }
              />
              <InputField
                label="Energy Cons BP"
                type="number"
                min={0}
                value={editing.consumption_modifiers.energy_bp}
                onChange={(e) =>
                  setEditing({
                    ...editing,
                    consumption_modifiers: { ...editing.consumption_modifiers, energy_bp: Number(e.target.value) },
                  })
                }
              />
            </div>
            <div className="flex justify-end">
              <Button type="submit" size="sm">
                <Save className="h-4 w-4" /> Save Faction
              </Button>
            </div>
          </form>
        )}
      </Card>

      <Card className="p-5 space-y-4">
        <h3 className="text-base font-semibold">Diplomatic Relationships ({relationships.length})</h3>
        {relationships.length === 0 ? (
          <p className="text-sm text-slate-500">No diplomatic relationships defined.</p>
        ) : (
          <div className="grid gap-2 sm:grid-cols-2">
            {relationships.map((r) => (
              <div
                key={`${r.source_faction_key}->${r.target_faction_key}`}
                className="flex items-center justify-between rounded-lg border border-slate-200 px-3 py-2 text-sm dark:border-slate-800"
              >
                <div>
                  <span className="font-medium font-mono">{r.source_faction_key}</span>
                  <span className="mx-2 text-slate-400">→</span>
                  <span className="font-medium font-mono">{r.target_faction_key}</span>
                </div>
                <div className="flex items-center gap-2">
                  <Badge
                    tone={
                      r.score >= 20 ? 'emerald' : r.score <= -20 ? 'rose' : 'slate'
                    }
                  >
                    {r.status} ({r.score})
                  </Badge>
                  {canEdit && r.id && (
                    <button
                      type="button"
                      onClick={() => void handleDeleteRel(r.id!)}
                      className="text-rose-500 hover:bg-rose-500/10 rounded p-1"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}

        {canEdit && factions.length >= 2 && (
          <form onSubmit={handleSaveRel} className="border-t border-slate-200 pt-4 grid gap-3 sm:grid-cols-4 items-end dark:border-slate-800">
            <div className="space-y-1">
              <label className="block text-xs font-medium">Source</label>
              <select
                value={relForm.source_faction_key || factions[0]?.stable_key}
                onChange={(e) => setRelForm({ ...relForm, source_faction_key: e.target.value })}
                className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
              >
                {factions.map((f) => (
                  <option key={f.stable_key} value={f.stable_key}>
                    {f.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="space-y-1">
              <label className="block text-xs font-medium">Target</label>
              <select
                value={relForm.target_faction_key || factions[1]?.stable_key}
                onChange={(e) => setRelForm({ ...relForm, target_faction_key: e.target.value })}
                className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
              >
                {factions.map((f) => (
                  <option key={f.stable_key} value={f.stable_key}>
                    {f.name}
                  </option>
                ))}
              </select>
            </div>
            <InputField
              label="Score (-100..100)"
              type="number"
              min={-100}
              max={100}
              value={relForm.score}
              onChange={(e) => setRelForm({ ...relForm, score: Number(e.target.value) })}
            />
            <Button type="submit" size="sm">
              <Plus className="h-4 w-4" /> Set Diplomacy
            </Button>
          </form>
        )}
      </Card>
    </div>
  );
}

export function RulesTab({
  timeline,
  factions,
  rules,
  canEdit,
  onRefresh,
  onError,
}: {
  timeline: Timeline;
  factions: Faction[];
  rules: Rule[];
  canEdit: boolean;
  onRefresh: () => Promise<void>;
  onError: (msg: string) => void;
}) {
  const [cfg, setCfg] = useState<SimConfig>(timeline.simulation_config);
  const [ruleKey, setRuleKey] = useState('');
  const [ruleName, setRuleName] = useState('');
  const [priority, setPriority] = useState(100);
  const [useCondition, setUseCondition] = useState(true);
  const [condition, setCondition] = useState<Condition>(() => defaultLeafCondition(factions, true));
  const [foodProdDelta, setFoodProdDelta] = useState(0);
  const [popGrowthDelta, setPopGrowthDelta] = useState(0);
  const [techDelta, setTechDelta] = useState(0);

  const handleSaveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.updateTimeline(timeline.id, { simulation_config: cfg });
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to save simulation config');
    }
  };

  const handleCreateRule = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.upsertRule(timeline.id, {
        stable_key: ruleKey,
        name: ruleName,
        priority,
        enabled: true,
        condition: useCondition ? condition : null,
        effects: {
          food_prod_per_pop_delta: foodProdDelta,
          pop_growth_bp_delta: popGrowthDelta,
          tech_delta: techDelta,
        },
      });
      setRuleKey('');
      setRuleName('');
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to save rule');
    }
  };

  const handleDeleteRule = async (key: string) => {
    try {
      await api.deleteRule(timeline.id, key);
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to delete rule');
    }
  };

  return (
    <div className="space-y-6">
      <Card className="p-5 space-y-4">
        <h3 className="text-base font-semibold">Timeline Resource & Simulation Laws</h3>
        <form onSubmit={handleSaveConfig} className="space-y-4">
          <div className="grid gap-3 grid-cols-2 sm:grid-cols-5">
            <InputField
              label="Food Prod / Pop"
              type="number"
              disabled={!canEdit}
              value={cfg.food_prod_per_pop}
              onChange={(e) => setCfg({ ...cfg, food_prod_per_pop: Number(e.target.value) })}
            />
            <InputField
              label="Food Cons / Pop"
              type="number"
              disabled={!canEdit}
              value={cfg.food_cons_per_pop}
              onChange={(e) => setCfg({ ...cfg, food_cons_per_pop: Number(e.target.value) })}
            />
            <InputField
              label="Energy Prod / Pop"
              type="number"
              disabled={!canEdit}
              value={cfg.energy_prod_per_pop}
              onChange={(e) => setCfg({ ...cfg, energy_prod_per_pop: Number(e.target.value) })}
            />
            <InputField
              label="Energy Cons / Pop"
              type="number"
              disabled={!canEdit}
              value={cfg.energy_cons_per_pop}
              onChange={(e) => setCfg({ ...cfg, energy_cons_per_pop: Number(e.target.value) })}
            />
            <InputField
              label="Materials Prod BP"
              type="number"
              disabled={!canEdit}
              value={cfg.materials_prod_bp}
              onChange={(e) => setCfg({ ...cfg, materials_prod_bp: Number(e.target.value) })}
            />
            <InputField
              label="Pop Growth BP"
              type="number"
              disabled={!canEdit}
              value={cfg.pop_growth_bp}
              onChange={(e) => setCfg({ ...cfg, pop_growth_bp: Number(e.target.value) })}
            />
            <InputField
              label="Shortage Decline BP"
              type="number"
              disabled={!canEdit}
              value={cfg.pop_decline_bp}
              onChange={(e) => setCfg({ ...cfg, pop_decline_bp: Number(e.target.value) })}
            />
            <InputField
              label="Shortage Stab Penalty"
              type="number"
              disabled={!canEdit}
              value={cfg.shortage_stability_penalty}
              onChange={(e) => setCfg({ ...cfg, shortage_stability_penalty: Number(e.target.value) })}
            />
            <InputField
              label="Stability Recovery"
              type="number"
              disabled={!canEdit}
              value={cfg.normal_stability_recovery}
              onChange={(e) => setCfg({ ...cfg, normal_stability_recovery: Number(e.target.value) })}
            />
            <InputField
              label="Tech Modifier BP"
              type="number"
              disabled={!canEdit}
              value={cfg.tech_modifier_bp}
              onChange={(e) => setCfg({ ...cfg, tech_modifier_bp: Number(e.target.value) })}
            />
          </div>
          {canEdit && (
            <div className="flex justify-end">
              <Button type="submit" size="sm">
                <Save className="h-4 w-4" /> Save Timeline Config
              </Button>
            </div>
          )}
        </form>
      </Card>

      <Card className="p-5 space-y-4">
        <h3 className="text-base font-semibold">Conditional Simulation Rules ({rules.length})</h3>
        {rules.length === 0 ? (
          <p className="text-sm text-slate-500">No declarative conditional rules configured.</p>
        ) : (
          <div className="space-y-2">
            {rules.map((r) => (
              <div
                key={r.stable_key}
                className="flex items-center justify-between rounded-lg border border-slate-200 p-3 text-sm dark:border-slate-800"
              >
                <div>
                  <div className="font-semibold">
                    {r.name} <span className="text-xs font-mono text-slate-500">({r.stable_key}, priority {r.priority})</span>
                  </div>
                  <div className="text-xs text-slate-500 font-mono mt-0.5">
                    Effects: {JSON.stringify(r.effects)}
                  </div>
                </div>
                {canEdit && (
                  <button
                    type="button"
                    onClick={() => void handleDeleteRule(r.stable_key)}
                    className="p-1.5 text-rose-500 hover:bg-rose-500/10 rounded"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}

        {canEdit && (
          <form onSubmit={handleCreateRule} className="border-t border-slate-200 pt-4 space-y-3 dark:border-slate-800">
            <h4 className="text-sm font-semibold">Add Declarative Rule</h4>
            <div className="grid gap-3 sm:grid-cols-3">
              <InputField
                label="Rule Key"
                required
                placeholder="agrarian_subsidy"
                value={ruleKey}
                onChange={(e) => setRuleKey(e.target.value)}
              />
              <InputField
                label="Rule Name"
                required
                placeholder="Agrarian Subsidy"
                value={ruleName}
                onChange={(e) => setRuleName(e.target.value)}
              />
              <InputField
                label="Priority"
                type="number"
                value={priority}
                onChange={(e) => setPriority(Number(e.target.value))}
              />
            </div>
            <label className="inline-flex items-center gap-2 text-xs font-medium cursor-pointer">
              <input
                type="checkbox"
                checked={useCondition}
                onChange={(e) => setUseCondition(e.target.checked)}
              />
              Apply condition predicate
            </label>
            {useCondition && (
              <ConditionBuilder value={condition} onChange={setCondition} factions={factions} allowSelf />
            )}
            <div className="grid gap-3 sm:grid-cols-3">
              <InputField
                label="Food Prod/Pop Delta"
                type="number"
                value={foodProdDelta}
                onChange={(e) => setFoodProdDelta(Number(e.target.value))}
              />
              <InputField
                label="Pop Growth BP Delta"
                type="number"
                value={popGrowthDelta}
                onChange={(e) => setPopGrowthDelta(Number(e.target.value))}
              />
              <InputField
                label="Tech Per-Tick Delta"
                type="number"
                value={techDelta}
                onChange={(e) => setTechDelta(Number(e.target.value))}
              />
            </div>
            <div className="flex justify-end">
              <Button type="submit" size="sm">
                <Plus className="h-4 w-4" /> Save Rule
              </Button>
            </div>
          </form>
        )}
      </Card>
    </div>
  );
}

export function EventsTab({
  timeline,
  factions,
  scheduledEvents,
  conditionalEvents,
  executions,
  canEdit,
  onRefresh,
  onError,
}: {
  timeline: Timeline;
  factions: Faction[];
  scheduledEvents: ScheduledEvent[];
  conditionalEvents: ConditionalEvent[];
  executions: Array<{
    id: string;
    event_kind: 'scheduled' | 'conditional';
    event_stable_key: string;
    event_name: string;
    execution_tick: number;
    applied_effects: EventEffects;
  }>;
  canEdit: boolean;
  onRefresh: () => Promise<void>;
  onError: (msg: string) => void;
}) {
  const [kind, setKind] = useState<'scheduled' | 'conditional'>('scheduled');
  const [stableKey, setStableKey] = useState('');
  const [name, setName] = useState('');
  const [triggerTick, setTriggerTick] = useState(timeline.current_tick + 1);
  const [oneTime, setOneTime] = useState(true);
  const [condition, setCondition] = useState<Condition>(() => defaultLeafCondition(factions, false));
  const [targetFaction, setTargetFaction] = useState(factions[0]?.stable_key || '*');
  const [foodDelta, setFoodDelta] = useState(0);
  const [energyDelta, setEnergyDelta] = useState(0);
  const [materialsDelta, setMaterialsDelta] = useState(0);
  const [popDelta, setPopDelta] = useState(0);
  const [techDelta, setTechDelta] = useState(0);
  const [stabDelta, setStabDelta] = useState(0);

  const handleCreateEvent = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await api.createEvent(timeline.id, {
        kind,
        stable_key: stableKey,
        name,
        ...(kind === 'scheduled' ? { trigger_tick: triggerTick } : { condition, one_time: oneTime }),
        effects: {
          target_faction_key: targetFaction,
          food_delta: foodDelta,
          energy_delta: energyDelta,
          materials_delta: materialsDelta,
          population_delta: popDelta,
          technology_delta: techDelta,
          stability_delta: stabDelta,
        },
      });
      setStableKey('');
      setName('');
      await onRefresh();
    } catch (err) {
      onError(err instanceof APIClientError ? err.message : 'Failed to create event');
    }
  };

  return (
    <div className="space-y-6">
      {canEdit && (
        <Card className="p-5 space-y-4">
          <h3 className="text-base font-semibold">Create Scheduled or Conditional Event</h3>
          <form onSubmit={handleCreateEvent} className="space-y-4">
            <div className="grid gap-3 sm:grid-cols-4">
              <div className="space-y-1">
                <label className="block text-xs font-medium">Event Type</label>
                <select
                  value={kind}
                  onChange={(e) => setKind(e.target.value as 'scheduled' | 'conditional')}
                  className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
                >
                  <option value="scheduled">Scheduled (at Tick)</option>
                  <option value="conditional">Conditional (Predicate)</option>
                </select>
              </div>
              <InputField
                label="Stable Key"
                required
                placeholder="harvest_boom"
                value={stableKey}
                onChange={(e) => setStableKey(e.target.value)}
              />
              <InputField
                label="Event Name"
                required
                placeholder="Harvest Boom"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              {kind === 'scheduled' ? (
                <InputField
                  label={`Trigger Tick (> ${timeline.current_tick})`}
                  type="number"
                  min={timeline.current_tick + 1}
                  value={triggerTick}
                  onChange={(e) => setTriggerTick(Number(e.target.value))}
                />
              ) : (
                <div className="flex items-end pb-2">
                  <label className="inline-flex items-center gap-2 text-xs font-medium cursor-pointer">
                    <input
                      type="checkbox"
                      checked={oneTime}
                      onChange={(e) => setOneTime(e.target.checked)}
                    />
                    One-time event
                  </label>
                </div>
              )}
            </div>

            {kind === 'conditional' && (
              <ConditionBuilder value={condition} onChange={setCondition} factions={factions} />
            )}

            <div className="grid gap-3 grid-cols-2 sm:grid-cols-4 lg:grid-cols-7">
              <div className="space-y-1">
                <label className="block text-xs font-medium">Target Faction</label>
                <select
                  value={targetFaction}
                  onChange={(e) => setTargetFaction(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 bg-white px-2 py-2 text-xs dark:border-slate-700 dark:bg-slate-950"
                >
                  <option value="*">All Factions (*)</option>
                  {factions.map((f) => (
                    <option key={f.stable_key} value={f.stable_key}>
                      {f.name}
                    </option>
                  ))}
                </select>
              </div>
              <InputField label="Pop Delta" type="number" value={popDelta} onChange={(e) => setPopDelta(Number(e.target.value))} />
              <InputField label="Food Delta" type="number" value={foodDelta} onChange={(e) => setFoodDelta(Number(e.target.value))} />
              <InputField label="Energy Delta" type="number" value={energyDelta} onChange={(e) => setEnergyDelta(Number(e.target.value))} />
              <InputField label="Mat Delta" type="number" value={materialsDelta} onChange={(e) => setMaterialsDelta(Number(e.target.value))} />
              <InputField label="Tech Delta" type="number" value={techDelta} onChange={(e) => setTechDelta(Number(e.target.value))} />
              <InputField label="Stab Delta" type="number" value={stabDelta} onChange={(e) => setStabDelta(Number(e.target.value))} />
            </div>

            <div className="flex justify-end">
              <Button type="submit" size="sm">
                <Plus className="h-4 w-4" /> Add Event
              </Button>
            </div>
          </form>
        </Card>
      )}

      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="p-5 space-y-3">
          <h3 className="text-base font-semibold">Configured Events ({scheduledEvents.length + conditionalEvents.length})</h3>
          {scheduledEvents.map((ev) => (
            <div key={ev.id} className="rounded-lg border border-slate-200 p-3 text-xs space-y-1 dark:border-slate-800">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-sm">{ev.name}</span>
                <Badge tone={ev.status === 'executed' ? 'emerald' : 'cyan'}>
                  Scheduled @ {ev.trigger_tick} ({ev.status})
                </Badge>
              </div>
              <div className="font-mono text-slate-500">Effects: {JSON.stringify(ev.effects)}</div>
            </div>
          ))}
          {conditionalEvents.map((ev) => (
            <div key={ev.id} className="rounded-lg border border-slate-200 p-3 text-xs space-y-1 dark:border-slate-800">
              <div className="flex items-center justify-between">
                <span className="font-semibold text-sm">{ev.name}</span>
                <Badge tone={ev.status === 'executed' ? 'emerald' : 'amber'}>
                  Conditional ({ev.status})
                </Badge>
              </div>
              <div className="font-mono text-slate-500">Effects: {JSON.stringify(ev.effects)}</div>
            </div>
          ))}
          {scheduledEvents.length + conditionalEvents.length === 0 && (
            <p className="text-sm text-slate-500">No events configured for this timeline.</p>
          )}
        </Card>

        <Card className="p-5 space-y-3">
          <h3 className="text-base font-semibold">Event Execution History ({executions.length})</h3>
          {executions.length === 0 ? (
            <p className="text-sm text-slate-500">No events have executed on this timeline yet.</p>
          ) : (
            <div className="space-y-2 max-h-80 overflow-y-auto">
              {executions.map((ex) => (
                <div key={ex.id} className="rounded-lg border border-slate-200 p-2.5 text-xs dark:border-slate-800">
                  <div className="flex items-center justify-between font-medium">
                    <span>{ex.event_name}</span>
                    <span className="font-mono text-cyan-600 dark:text-cyan-400">Tick {ex.execution_tick}</span>
                  </div>
                  <div className="text-slate-500 font-mono mt-0.5">
                    {ex.event_kind} · {ex.event_stable_key}
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}

export function SnapshotsTab({
  snapshots,
  selectedTick,
  onSelectTick,
}: {
  snapshots: Snapshot[];
  selectedTick: number;
  onSelectTick: (tick: number) => void;
}) {
  const snap = snapshots.find((s) => s.tick === selectedTick) || snapshots[snapshots.length - 1];
  if (!snap) {
    return <Card className="p-6 text-sm text-slate-500">No snapshots recorded yet.</Card>;
  }

  const minTick = snapshots[0].tick;
  const maxTick = snapshots[snapshots.length - 1].tick;

  return (
    <Card className="p-5 space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h3 className="text-base font-semibold">Historical Snapshot Inspector</h3>
          <p className="text-xs text-slate-500 font-mono flex items-center gap-1.5 mt-1">
            <ShieldCheck className="h-3.5 w-3.5 text-emerald-500" />
            SHA-256: {snap.state_hash}
          </p>
        </div>
        <div className="flex items-center gap-3">
          <label htmlFor="snap-tick-select" className="text-xs font-medium">
            Tick:
          </label>
          <input
            type="range"
            aria-label="Snapshot tick slider"
            min={minTick}
            max={maxTick}
            value={snap.tick}
            onChange={(e) => onSelectTick(Number(e.target.value))}
            className="w-40"
          />
          <select
            id="snap-tick-select"
            value={snap.tick}
            onChange={(e) => onSelectTick(Number(e.target.value))}
            className="rounded border border-slate-300 bg-white px-2 py-1 text-xs font-mono dark:border-slate-700 dark:bg-slate-950"
          >
            {snapshots.map((s) => (
              <option key={s.tick} value={s.tick}>
                Tick {s.tick}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-6 gap-2 text-xs">
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Population</div>
          <div className="text-base font-bold font-mono">{snap.summary.total_population}</div>
        </div>
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Food</div>
          <div className="text-base font-bold font-mono">{snap.summary.total_food}</div>
        </div>
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Energy</div>
          <div className="text-base font-bold font-mono">{snap.summary.total_energy}</div>
        </div>
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Materials</div>
          <div className="text-base font-bold font-mono">{snap.summary.total_materials}</div>
        </div>
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Avg Tech</div>
          <div className="text-base font-bold font-mono">{snap.summary.avg_technology}</div>
        </div>
        <div className="rounded-lg bg-slate-100 p-2.5 dark:bg-slate-800/70">
          <div className="text-slate-500">Avg Stability</div>
          <div className="text-base font-bold font-mono">{snap.summary.avg_stability}</div>
        </div>
      </div>

      <div className="overflow-x-auto">
        <table className="w-full text-xs text-left font-mono">
          <thead className="text-slate-500 uppercase border-b border-slate-200 dark:border-slate-800">
            <tr>
              <th className="py-2 pr-3">Faction</th>
              <th className="py-2 px-2 text-right">Population</th>
              <th className="py-2 px-2 text-right">Food</th>
              <th className="py-2 px-2 text-right">Energy</th>
              <th className="py-2 px-2 text-right">Materials</th>
              <th className="py-2 px-2 text-right">Technology</th>
              <th className="py-2 px-2 text-right">Stability</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
            {snap.state_data.factions.map((f) => (
              <tr key={f.stable_key}>
                <td className="py-2 pr-3 font-sans font-medium">{f.name}</td>
                <td className="py-2 px-2 text-right">{f.population}</td>
                <td className="py-2 px-2 text-right">{f.food}</td>
                <td className="py-2 px-2 text-right">{f.energy}</td>
                <td className="py-2 px-2 text-right">{f.materials}</td>
                <td className="py-2 px-2 text-right">{f.technology}</td>
                <td className="py-2 px-2 text-right">{f.stability}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}
