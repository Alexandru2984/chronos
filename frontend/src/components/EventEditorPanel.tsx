import React, { useState } from 'react';
import { CalendarClock, CheckCircle2, Clock, Plus, Sparkles, Trash2, Zap } from 'lucide-react';
import type {
  ConditionNode,
  EventEffect,
  EventEffectType,
  EventExecutionRecord,
  FactionState,
  TimelineEvent,
} from '../types/models';
import { ConditionBuilder } from './ConditionBuilder';

interface EventEditorPanelProps {
  currentTick: number;
  factions: FactionState[];
  events: TimelineEvent[];
  executions: EventExecutionRecord[];
  readOnly?: boolean;
  onCreateEvent: (ev: TimelineEvent) => Promise<void>;
  onDeleteEvent: (eventId: string) => Promise<void>;
}

const EFFECT_TYPES: { value: EventEffectType; label: string }[] = [
  { value: 'food_delta', label: 'Food Delta (+/-)' },
  { value: 'energy_delta', label: 'Energy Delta (+/-)' },
  { value: 'materials_delta', label: 'Materials Delta (+/-)' },
  { value: 'population_delta', label: 'Population Delta (+/-)' },
  { value: 'technology_delta', label: 'Technology Delta (+/-)' },
  { value: 'stability_delta', label: 'Stability Delta (+/-)' },
  { value: 'relationship_delta', label: 'Diplomatic Relationship Score Delta' },
];

export function EventEditorPanel({
  currentTick,
  factions,
  events,
  executions,
  readOnly = false,
  onCreateEvent,
  onDeleteEvent,
}: EventEditorPanelProps) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [eventType, setEventType] = useState<'scheduled' | 'conditional'>('scheduled');
  const [targetTick, setTargetTick] = useState<number>(currentTick + 5);
  const [minTick, setMinTick] = useState<number>(0);
  const [condition, setCondition] = useState<ConditionNode>({
    field: 'stability',
    operator: 'lt',
    value: 450,
    faction_id: factions[0]?.id ?? '',
  });
  const [effects, setEffects] = useState<EventEffect[]>([
    {
      type: 'food_delta',
      target_faction_id: '*',
      delta: 200,
      random_variance: 0,
    },
  ]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const addEffect = () => {
    setEffects([
      ...effects,
      { type: 'stability_delta', target_faction_id: factions[0]?.id ?? '*', delta: 25, random_variance: 0 },
    ]);
  };

  const updateEffect = (idx: number, patch: Partial<EventEffect>) => {
    setEffects(effects.map((ef, i) => (i === idx ? { ...ef, ...patch } : ef)));
  };

  const removeEffect = (idx: number) => {
    if (effects.length <= 1) return;
    setEffects(effects.filter((_, i) => i !== idx));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const trimmedName = name.trim();
    if (!trimmedName) {
      setError('Event name is required.');
      return;
    }

    const baseId = trimmedName
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 36) || 'evt';
    const uniqueId = `${baseId}-${events.length + 1}-${Date.now().toString(36).slice(-4)}`;

    const normalizedEffects: EventEffect[] = effects.map((ef) => {
      if (ef.type === 'relationship_delta') {
        const src = ef.source_faction_id || factions[0]?.id || '';
        const dst = ef.target_faction_id && ef.target_faction_id !== '*' ? ef.target_faction_id : factions[1]?.id || '';
        return {
          type: 'relationship_delta',
          source_faction_id: src,
          target_faction_id: dst,
          delta: Math.trunc(ef.delta),
          random_variance: Math.max(0, Math.trunc(ef.random_variance ?? 0)),
        };
      }
      return {
        type: ef.type,
        target_faction_id: ef.target_faction_id || '*',
        delta: Math.trunc(ef.delta),
        random_variance: Math.max(0, Math.trunc(ef.random_variance ?? 0)),
      };
    });

    const payload: TimelineEvent =
      eventType === 'scheduled'
        ? {
            id: uniqueId,
            name: trimmedName,
            description: description.trim(),
            event_type: 'scheduled',
            trigger: {
              target_tick: Math.max(currentTick + 1, Math.trunc(targetTick)),
              one_time: true,
            },
            effects: normalizedEffects,
          }
        : {
            id: uniqueId,
            name: trimmedName,
            description: description.trim(),
            event_type: 'conditional',
            trigger: {
              min_tick: Math.max(0, Math.trunc(minTick)),
              one_time: true,
              condition,
            },
            effects: normalizedEffects,
          };

    setSubmitting(true);
    try {
      await onCreateEvent(payload);
      setName('');
      setDescription('');
      setTargetTick(currentTick + 5);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create event');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="space-y-6">
      {!readOnly && (
        <form
          onSubmit={(e) => void handleSubmit(e)}
          className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4"
        >
          <div className="flex items-center gap-2">
            <Zap className="w-4 h-4 text-amber-500" />
            <h3 className="text-base font-semibold">Schedule or Define Conditional Timeline Event</h3>
          </div>

          {error && (
            <div className="p-3 rounded-lg text-sm bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
              {error}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-12 gap-3">
            <div className="sm:col-span-5">
              <label className="block text-xs font-medium mb-1">Event Name</label>
              <input
                type="text"
                placeholder="e.g. Solar Harvest Boom or Trade Treaty"
                aria-label="Event name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              />
            </div>
            <div className="sm:col-span-3">
              <label className="block text-xs font-medium mb-1">Trigger Mode</label>
              <select
                aria-label="Event trigger mode"
                value={eventType}
                onChange={(e) => setEventType(e.target.value as 'scheduled' | 'conditional')}
                className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              >
                <option value="scheduled">Scheduled (Exact Tick)</option>
                <option value="conditional">Conditional (One-Time Predicate)</option>
              </select>
            </div>
            <div className="sm:col-span-4">
              {eventType === 'scheduled' ? (
                <>
                  <label className="block text-xs font-medium mb-1">
                    Target Tick (must be &gt; {currentTick})
                  </label>
                  <input
                    type="number"
                    min={currentTick + 1}
                    aria-label="Scheduled target tick"
                    value={Math.max(currentTick + 1, targetTick)}
                    onChange={(e) => setTargetTick(Number(e.target.value) || currentTick + 1)}
                    className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                  />
                </>
              ) : (
                <>
                  <label className="block text-xs font-medium mb-1">Earliest Tick (min_tick)</label>
                  <input
                    type="number"
                    min={0}
                    aria-label="Conditional earliest tick"
                    value={minTick}
                    onChange={(e) => setMinTick(Number(e.target.value) || 0)}
                    className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                  />
                </>
              )}
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium mb-1">Description (Optional)</label>
            <input
              type="text"
              placeholder="Historical notes describing this event..."
              aria-label="Event description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full px-3 py-1.5 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
          </div>

          {eventType === 'conditional' && (
            <div>
              <label className="block text-xs font-medium mb-1.5">
                Conditional Trigger Predicate (One-Time Execution Guarantee)
              </label>
              <ConditionBuilder
                value={condition}
                onChange={setCondition}
                factions={factions}
                allowTargetFaction
              />
            </div>
          )}

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                Event Effects ({effects.length})
              </span>
              <button
                type="button"
                onClick={addEffect}
                className="inline-flex items-center gap-1 text-xs font-semibold text-sky-600 dark:text-sky-400 hover:underline"
              >
                <Plus className="w-3.5 h-3.5" />
                Add Effect
              </button>
            </div>

            {effects.map((ef, idx) => (
              <div
                key={idx}
                className="grid grid-cols-1 sm:grid-cols-12 gap-2 items-end p-2.5 rounded-lg border border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-950/50"
              >
                <div className="sm:col-span-4">
                  <label className="block text-[11px] font-medium mb-1">Effect Type</label>
                  <select
                    aria-label="Effect type"
                    value={ef.type}
                    onChange={(e) => updateEffect(idx, { type: e.target.value as EventEffectType })}
                    className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                  >
                    {EFFECT_TYPES.map((t) => (
                      <option key={t.value} value={t.value}>
                        {t.label}
                      </option>
                    ))}
                  </select>
                </div>

                {ef.type === 'relationship_delta' ? (
                  <>
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] font-medium mb-1">Source</label>
                      <select
                        aria-label="Effect source faction"
                        value={ef.source_faction_id ?? factions[0]?.id ?? ''}
                        onChange={(e) => updateEffect(idx, { source_faction_id: e.target.value })}
                        className="w-full px-2 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                      >
                        {factions.map((f) => (
                          <option key={f.id} value={f.id}>
                            {f.name}
                          </option>
                        ))}
                      </select>
                    </div>
                    <div className="sm:col-span-2">
                      <label className="block text-[11px] font-medium mb-1">Target</label>
                      <select
                        aria-label="Effect target faction"
                        value={ef.target_faction_id && ef.target_faction_id !== '*' ? ef.target_faction_id : factions[1]?.id ?? ''}
                        onChange={(e) => updateEffect(idx, { target_faction_id: e.target.value })}
                        className="w-full px-2 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                      >
                        {factions.map((f) => (
                          <option key={f.id} value={f.id}>
                            {f.name}
                          </option>
                        ))}
                      </select>
                    </div>
                  </>
                ) : (
                  <div className="sm:col-span-4">
                    <label className="block text-[11px] font-medium mb-1">Target Faction</label>
                    <select
                      aria-label="Effect target faction"
                      value={ef.target_faction_id ?? '*'}
                      onChange={(e) => updateEffect(idx, { target_faction_id: e.target.value })}
                      className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                    >
                      <option value="*">All Civilizations (*)</option>
                      {factions.map((f) => (
                        <option key={f.id} value={f.id}>
                          {f.name} ({f.id})
                        </option>
                      ))}
                    </select>
                  </div>
                )}

                <div className="sm:col-span-2">
                  <label className="block text-[11px] font-medium mb-1">Delta (+/-)</label>
                  <input
                    type="number"
                    aria-label="Effect delta"
                    value={ef.delta}
                    onChange={(e) => updateEffect(idx, { delta: Number(e.target.value) || 0 })}
                    className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                  />
                </div>

                <div className="sm:col-span-2 flex items-center gap-1">
                  <div className="flex-1">
                    <label className="block text-[11px] font-medium mb-1">Seed Jitter</label>
                    <input
                      type="number"
                      min={0}
                      aria-label="Deterministic random variance"
                      value={ef.random_variance ?? 0}
                      onChange={(e) => updateEffect(idx, { random_variance: Math.max(0, Number(e.target.value) || 0) })}
                      className="w-full px-2 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                    />
                  </div>
                  {effects.length > 1 && (
                    <button
                      type="button"
                      aria-label="Remove effect"
                      onClick={() => removeEffect(idx)}
                      className="p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40 rounded mt-4"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={submitting}
              data-testid="create-event-btn"
              className="inline-flex items-center gap-2 px-4 py-2 rounded-lg text-sm font-semibold bg-amber-600 hover:bg-amber-500 text-white disabled:opacity-50"
            >
              <Plus className="w-4 h-4" />
              {submitting ? 'Registering...' : 'Add Event to Timeline'}
            </button>
          </div>
        </form>
      )}

      {/* Registered Events List */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <h3 className="text-base font-semibold flex items-center gap-2 mb-3">
          <CalendarClock className="w-4 h-4 text-sky-500" />
          Configured Timeline Events ({events.length})
        </h3>
        {events.length === 0 ? (
          <div className="text-sm text-slate-500 dark:text-slate-400 py-4 text-center border border-dashed border-slate-300 dark:border-slate-700 rounded-lg">
            No scheduled or conditional events registered on this timeline.
          </div>
        ) : (
          <div className="divide-y divide-slate-200 dark:divide-slate-800">
            {events.map((ev) => (
              <div key={ev.id} className="py-3 flex flex-wrap items-center justify-between gap-2">
                <div className="space-y-0.5">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-semibold text-sm">{ev.name}</span>
                    <span className="text-xs font-mono px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800">
                      {ev.id}
                    </span>
                    <span className="text-xs px-2 py-0.5 rounded-full bg-indigo-100 text-indigo-800 dark:bg-indigo-950 dark:text-indigo-300 font-medium">
                      {ev.event_type === 'scheduled'
                        ? `Scheduled @ Tick ${ev.trigger.target_tick}`
                        : `Conditional (min tick ${ev.trigger.min_tick ?? 0})`}
                    </span>
                    {ev.status === 'executed' ? (
                      <span className="inline-flex items-center gap-1 text-xs px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300 font-semibold">
                        <CheckCircle2 className="w-3 h-3" />
                        Executed @ Tick {ev.executed_tick}
                      </span>
                    ) : (
                      <span className="inline-flex items-center gap-1 text-xs px-2 py-0.5 rounded-full bg-amber-100 text-amber-800 dark:bg-amber-950 dark:text-amber-300">
                        <Clock className="w-3 h-3" />
                        Pending
                      </span>
                    )}
                  </div>
                  {ev.description && <p className="text-xs text-slate-500">{ev.description}</p>}
                  <div className="text-xs text-slate-600 dark:text-slate-400">
                    Effects:{' '}
                    {ev.effects
                      .map(
                        (ef) =>
                          `${ef.type} (${ef.delta > 0 ? `+${ef.delta}` : ef.delta} -> ${
                            ef.target_faction_id ?? '*'
                          })`
                      )
                      .join(', ')}
                  </div>
                </div>

                {!readOnly && ev.status !== 'executed' && (
                  <button
                    type="button"
                    aria-label={`Delete event ${ev.name}`}
                    onClick={() => void onDeleteEvent(ev.id)}
                    className="p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40 rounded-lg"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Historical Event Execution Ledger */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <h3 className="text-base font-semibold flex items-center gap-2 mb-3">
          <Sparkles className="w-4 h-4 text-emerald-500" />
          Persisted Event Execution History ({executions.length})
        </h3>
        {executions.length === 0 ? (
          <div className="text-xs text-slate-500 dark:text-slate-400 italic">
            No events have executed on this timeline yet.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-sm text-left">
              <thead className="text-xs uppercase text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="py-2 pr-4">Tick</th>
                  <th className="py-2 pr-4">Event</th>
                  <th className="py-2 pr-4">Type</th>
                  <th className="py-2">Applied Effects</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {executions.map((ex) => (
                  <tr key={ex.id}>
                    <td className="py-2 pr-4 font-mono font-semibold">#{ex.executed_tick}</td>
                    <td className="py-2 pr-4 font-medium">
                      {ex.event_name} <span className="text-xs text-slate-400">({ex.event_id})</span>
                    </td>
                    <td className="py-2 pr-4 text-xs">{ex.event_type}</td>
                    <td className="py-2 text-xs text-slate-600 dark:text-slate-300">
                      {ex.effects
                        .map((ef) => `${ef.type}: ${ef.delta > 0 ? `+${ef.delta}` : ef.delta}`)
                        .join(', ')}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  );
}
