import React, { useEffect, useState } from 'react';
import { CalendarClock, Plus, Trash2, Zap } from 'lucide-react';
import { api, ApiError } from '../../api/client';
import type {
  Condition,
  EventEffect,
  EventEffectType,
  EventExecution,
  Timeline,
  TimelineEvent,
} from '../../types/chronos';
import { slugifyKey } from '../../utils/format';
import { ConditionBuilder } from '../ConditionBuilder';

interface EventsTabPanelProps {
  timeline: Timeline;
  factionKeys: string[];
  readOnly: boolean;
}

const EFFECT_TYPES: Array<{ value: EventEffectType; label: string }> = [
  { value: 'food_delta', label: 'Food Delta' },
  { value: 'energy_delta', label: 'Energy Delta' },
  { value: 'materials_delta', label: 'Materials Delta' },
  { value: 'population_delta', label: 'Population Delta' },
  { value: 'technology_delta', label: 'Technology Delta' },
  { value: 'stability_delta', label: 'Stability Delta' },
  { value: 'relationship_delta', label: 'Relationship Score Delta' },
];

export function EventsTabPanel({ timeline, factionKeys, readOnly }: EventsTabPanelProps) {
  const [events, setEvents] = useState<TimelineEvent[]>([]);
  const [executions, setExecutions] = useState<EventExecution[]>([]);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const [name, setName] = useState('');
  const [key, setKey] = useState('');
  const [description, setDescription] = useState('');
  const [eventType, setEventType] = useState<'scheduled' | 'conditional'>('scheduled');
  const [scheduledTick, setScheduledTick] = useState(timeline.current_tick + 1);
  const [oneTime, setOneTime] = useState(true);
  const [condition, setCondition] = useState<Condition>({ field: 'food', op: 'lt', value: 50 });
  const [effects, setEffects] = useState<EventEffect[]>([
    { type: 'food_delta', target_faction_key: factionKeys[0] || 'all', value: -100 },
  ]);

  const load = async () => {
    try {
      const res = await api.listEvents(timeline.id);
      setEvents(res.events || []);
      setExecutions(res.executions || []);
    } catch {
      setEvents([]);
      setExecutions([]);
    }
  };

  useEffect(() => {
    setScheduledTick(timeline.current_tick + 1);
    void load();
  }, [timeline.id, timeline.current_tick]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setBusy(true);
    try {
      await api.createEvent(timeline.id, {
        key: slugifyKey(key || name),
        name: name.trim(),
        description: description.trim(),
        event_type: eventType,
        scheduled_tick: eventType === 'scheduled' ? scheduledTick : null,
        condition: eventType === 'conditional' ? condition : null,
        one_time: oneTime,
        priority: 100,
        effects,
      });
      setName('');
      setKey('');
      setDescription('');
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to create event');
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (eventId: string) => {
    setError('');
    try {
      await api.deleteEvent(timeline.id, eventId);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to delete event');
    }
  };

  return (
    <div className="space-y-6">
      {error && (
        <div role="alert" className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}

      {!readOnly && (
        <form
          onSubmit={handleCreate}
          className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4"
        >
          <h3 className="text-base font-semibold text-slate-900 dark:text-white">
            Schedule or Configure Event ({timeline.name})
          </h3>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <label className="block space-y-1">
              <span className="text-xs font-medium">Event Name *</span>
              <input
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. Solar Flare Disruption"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-xs font-medium">Stable Key</span>
              <input
                type="text"
                value={key}
                onChange={(e) => setKey(e.target.value)}
                placeholder="auto-from-name"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm font-mono"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-xs font-medium">Trigger Type</span>
              <select
                value={eventType}
                onChange={(e) => setEventType(e.target.value as 'scheduled' | 'conditional')}
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
              >
                <option value="scheduled">Scheduled (at specific tick)</option>
                <option value="conditional">Conditional (when predicate holds)</option>
              </select>
            </label>
          </div>

          <label className="block space-y-1">
            <span className="text-xs font-medium">Description</span>
            <input
              type="text"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Narrative context for historical log"
              className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
            />
          </label>

          {eventType === 'scheduled' ? (
            <label className="block max-w-xs space-y-1">
              <span className="text-xs font-medium">
                Execution Tick (must be &gt; {timeline.current_tick})
              </span>
              <input
                type="number"
                required
                min={timeline.current_tick + 1}
                value={scheduledTick}
                onChange={(e) => setScheduledTick(parseInt(e.target.value, 10) || timeline.current_tick + 1)}
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm font-mono"
              />
            </label>
          ) : (
            <div className="space-y-3">
              <ConditionBuilder value={condition} onChange={setCondition} factionKeys={factionKeys} />
              <label className="inline-flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={oneTime}
                  onChange={(e) => setOneTime(e.target.checked)}
                  className="accent-cosmos-600"
                />
                One-time conditional event (fires at most once; idempotent across replay/restart)
              </label>
            </div>
          )}

          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium">Event Effects</span>
              <button
                type="button"
                onClick={() =>
                  setEffects([
                    ...effects,
                    { type: 'stability_delta', target_faction_key: factionKeys[0] || 'all', value: -25 },
                  ])
                }
                className="inline-flex items-center gap-1 text-xs font-semibold text-cosmos-500 hover:underline"
              >
                <Plus className="w-3.5 h-3.5" />
                Add Effect
              </button>
            </div>
            {effects.map((eff, idx) => (
              <div
                key={idx}
                className="flex flex-wrap items-center gap-2 p-2.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950/60"
              >
                <select
                  aria-label="Effect type"
                  value={eff.type}
                  onChange={(e) => {
                    const nextType = e.target.value as EventEffectType;
                    setEffects(
                      effects.map((x, i) =>
                        i === idx
                          ? {
                              ...x,
                              type: nextType,
                              source_faction_key: nextType === 'relationship_delta' ? factionKeys[0] || '' : undefined,
                              target_faction_key:
                                nextType === 'relationship_delta'
                                  ? factionKeys[1] || factionKeys[0] || ''
                                  : x.target_faction_key || 'all',
                            }
                          : x
                      )
                    );
                  }}
                  className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs"
                >
                  {EFFECT_TYPES.map((t) => (
                    <option key={t.value} value={t.value}>
                      {t.label}
                    </option>
                  ))}
                </select>

                {eff.type === 'relationship_delta' && (
                  <select
                    aria-label="Source faction"
                    value={eff.source_faction_key || ''}
                    onChange={(e) =>
                      setEffects(effects.map((x, i) => (i === idx ? { ...x, source_faction_key: e.target.value } : x)))
                    }
                    className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs font-mono"
                  >
                    {factionKeys.map((k) => (
                      <option key={k} value={k}>
                        from: {k}
                      </option>
                    ))}
                  </select>
                )}

                <select
                  aria-label="Target faction"
                  value={eff.target_faction_key}
                  onChange={(e) =>
                    setEffects(effects.map((x, i) => (i === idx ? { ...x, target_faction_key: e.target.value } : x)))
                  }
                  className="rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs font-mono"
                >
                  {eff.type !== 'relationship_delta' && <option value="all">all factions</option>}
                  {factionKeys.map((k) => (
                    <option key={k} value={k}>
                      {k}
                    </option>
                  ))}
                </select>

                <input
                  type="number"
                  aria-label="Delta value"
                  value={eff.value}
                  onChange={(e) =>
                    setEffects(
                      effects.map((x, i) => (i === idx ? { ...x, value: parseInt(e.target.value, 10) || 0 } : x))
                    )
                  }
                  className="w-28 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 px-2.5 py-1.5 text-xs font-mono"
                />

                {effects.length > 1 && (
                  <button
                    type="button"
                    onClick={() => setEffects(effects.filter((_, i) => i !== idx))}
                    className="ml-auto p-1 text-slate-400 hover:text-rose-500"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>

          <button
            type="submit"
            disabled={busy || !name.trim()}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
          >
            <Plus className="w-3.5 h-3.5" />
            Add Event
          </button>
        </form>
      )}

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <h3 className="text-sm font-semibold flex items-center gap-2">
            <CalendarClock className="w-4 h-4 text-cosmos-500" />
            Configured Events ({events.length})
          </h3>
          {events.length === 0 ? (
            <p className="text-xs text-slate-500">No events configured on this timeline.</p>
          ) : (
            <div className="space-y-2.5">
              {events.map((ev) => (
                <div
                  key={ev.id || ev.key}
                  className="rounded-lg border border-slate-200 dark:border-slate-800 p-3 text-xs space-y-1"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span className="font-semibold text-sm">{ev.name}</span>
                      <span className="px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 font-mono">
                        {ev.event_type === 'scheduled' ? `tick ${ev.scheduled_tick}` : 'conditional'}
                      </span>
                      <span
                        className={`px-2 py-0.5 rounded-full font-medium capitalize ${
                          ev.status === 'executed'
                            ? 'bg-emerald-500/15 text-emerald-600 dark:text-emerald-300'
                            : 'bg-amber-500/15 text-amber-600 dark:text-amber-300'
                        }`}
                      >
                        {ev.status}
                        {ev.executed_tick ? ` @ t=${ev.executed_tick}` : ''}
                      </span>
                    </div>
                    {!readOnly && ev.id && (
                      <button
                        type="button"
                        onClick={() => handleDelete(ev.id!)}
                        className="p-1 text-slate-400 hover:text-rose-500"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    )}
                  </div>
                  <p className="font-mono text-[11px] text-slate-500">{JSON.stringify(ev.effects)}</p>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-3">
          <h3 className="text-sm font-semibold flex items-center gap-2">
            <Zap className="w-4 h-4 text-emerald-500" />
            Execution History ({executions.length})
          </h3>
          {executions.length === 0 ? (
            <p className="text-xs text-slate-500">No events have executed on this timeline yet.</p>
          ) : (
            <div className="space-y-2 max-h-80 overflow-y-auto">
              {executions.map((ex) => (
                <div
                  key={ex.id}
                  className="rounded-lg border border-slate-200 dark:border-slate-800 p-3 text-xs flex items-start justify-between gap-2"
                >
                  <div>
                    <div className="font-semibold">{ex.event_name}</div>
                    <div className="font-mono text-[11px] text-slate-500">
                      {ex.event_key} · {ex.event_type}
                    </div>
                  </div>
                  <span className="font-mono font-semibold text-cosmos-600 dark:text-cosmos-300">
                    t={ex.tick}
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
