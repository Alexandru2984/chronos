import { useCallback, useEffect, useState } from 'react';
import { api, ApiError } from '../../api/client';
import type { EventDefinition, Timeline, Trigger, Universe } from '../../api/types';
import { ConditionEditor } from '../../components/ConditionEditor';
import { EffectEditor } from '../../components/EffectEditor';
import { Badge, EmptyState, ErrorState, Modal, Spinner } from '../../components/ui';

interface Draft {
  id: string;
  name: string;
  description: string;
  trigger: Trigger;
  effects: EventDefinition['effects'];
  enabled: boolean;
}

const emptyDraft = (): Draft => ({
  id: '',
  name: '',
  description: '',
  trigger: { kind: 'scheduled', at_tick: 1 },
  effects: [],
  enabled: true,
});

export function EventsTab({ universe, timelines, readOnly }: { universe: Universe; timelines: Timeline[]; readOnly: boolean }) {
  const [timelineId, setTimelineId] = useState(timelines[0]?.id ?? '');
  const [events, setEvents] = useState<EventDefinition[] | null>(null);
  const [error, setError] = useState('');
  const [draft, setDraft] = useState<Draft | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!timelineId) {
      setEvents([]);
      return;
    }
    try {
      const res = await api.listEvents(timelineId);
      setEvents(res.events);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to load events');
      setEvents([]);
    }
  }, [timelineId]);

  useEffect(() => {
    void load();
  }, [load]);

  const saveDraft = async () => {
    if (!draft || !timelineId) return;
    setError('');
    if (!draft.name.trim()) {
      setError('Event name is required.');
      return;
    }
    if (draft.trigger.kind === 'scheduled' && (!draft.trigger.at_tick || draft.trigger.at_tick < 1)) {
      setError('Scheduled events require a future tick of at least 1.');
      return;
    }
    if (draft.trigger.kind === 'conditional' && (!draft.trigger.conditions || draft.trigger.conditions.length === 0)) {
      setError('Conditional events need at least one condition.');
      return;
    }
    if (draft.effects.length === 0) {
      setError('Add at least one effect.');
      return;
    }
    try {
      const payload = {
        id: draft.id || undefined,
        name: draft.name.trim(),
        description: draft.description,
        trigger: draft.trigger,
        effects: draft.effects,
        enabled: draft.enabled,
      };
      if (editingId) {
        await api.updateEvent(timelineId, editingId, payload);
      } else {
        await api.createEvent(timelineId, payload);
      }
      setDraft(null);
      setEditingId(null);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Save failed');
    }
  };

  const remove = async (eventId: string) => {
    setError('');
    try {
      await api.deleteEvent(timelineId, eventId);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Delete failed');
    }
  };

  const updateTrigger = (patch: Partial<Trigger>) => {
    if (!draft) return;
    setDraft({ ...draft, trigger: { ...draft.trigger, ...patch } });
  };

  return (
    <div className="flex flex-col gap-4">
      <div className="card flex flex-wrap items-center gap-3">
        <div className="min-w-[220px] flex-1">
          <label className="label" htmlFor="event-timeline">Timeline</label>
          <select id="event-timeline" className="input" value={timelineId} onChange={(e) => setTimelineId(e.target.value)} disabled={readOnly && timelines.length === 0}>
            {timelines.map((t) => (
              <option key={t.id} value={t.id}>{t.name} (tick {t.current_tick})</option>
            ))}
          </select>
        </div>
        {!readOnly ? (
          <button className="btn-primary mt-5" onClick={() => { setDraft(emptyDraft()); setEditingId(null); }}>
            + New event
          </button>
        ) : null}
      </div>

      {error ? <ErrorState message={error} /> : null}
      {!events ? <Spinner label="Loading events" /> : null}
      {events && events.length === 0 ? (
        <EmptyState title="No events on this timeline" hint="Scheduled events fire at an exact tick; conditional events fire when their predicate becomes true." />
      ) : null}

      {events && events.length > 0 ? (
        <div className="card overflow-x-auto">
          <table className="w-full min-w-[640px] border-collapse">
            <thead>
              <tr className="border-b border-slate-200 dark:border-ink-800">
                <th className="th">Name</th>
                <th className="th">Trigger</th>
                <th className="th">Effects</th>
                <th className="th">Status</th>
                <th className="th">Execution</th>
                {!readOnly ? <th className="th" /> : null}
              </tr>
            </thead>
            <tbody>
              {events.map((ev) => (
                <tr key={ev.id} className="border-b border-slate-100 dark:border-ink-800/60">
                  <td className="td">
                    <div className="font-medium text-slate-800 dark:text-slate-100">{ev.name}</div>
                    <div className="text-xs text-slate-500 dark:text-slate-400">{ev.description}</div>
                  </td>
                  <td className="td text-xs">
                    {ev.trigger.kind === 'scheduled'
                      ? `at tick ${ev.trigger.at_tick}`
                      : `when ${ev.trigger.match_any ? 'any' : 'all'} conditions hold${ev.trigger.once ? ' (once)' : ''}`}
                  </td>
                  <td className="td text-xs">{ev.effects.length}</td>
                  <td className="td">
                    <Badge tone={ev.status === 'executed' ? 'green' : ev.status === 'pending' ? 'blue' : 'slate'}>{ev.status}</Badge>
                  </td>
                  <td className="td text-xs">{ev.execution_tick ?? '—'}</td>
                  {!readOnly ? (
                    <td className="td text-right">
                      <button
                        className="btn-ghost px-2 py-1 text-xs"
                        onClick={() => {
                          setDraft({
                            id: ev.id,
                            name: ev.name,
                            description: ev.description,
                            trigger: ev.trigger,
                            effects: ev.effects,
                            enabled: ev.enabled,
                          });
                          setEditingId(ev.id);
                        }}
                      >
                        Edit
                      </button>
                      <button className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={() => void remove(ev.id)}>
                        Delete
                      </button>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      <Modal open={draft !== null} onClose={() => { setDraft(null); setEditingId(null); }} title={editingId ? 'Edit event' : 'New event'} wide>
        {draft ? (
          <div className="flex flex-col gap-3">
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
              <div>
                <label className="label">Identifier (optional)</label>
                <input aria-label="Event identifier" className="input font-mono" value={draft.id} onChange={(e) => setDraft({ ...draft, id: e.target.value })} placeholder="generated" />
              </div>
              <div>
                <label className="label">Name</label>
                <input aria-label="Event name" className="input" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
              </div>
            </div>
            <div>
              <label className="label">Description</label>
              <input aria-label="Event description" className="input" value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
            </div>
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <div>
                <label className="label">Trigger kind</label>
                <select
                  className="input"
                  value={draft.trigger.kind}
                  onChange={(e) => {
                    const kind = e.target.value as Trigger['kind'];
                    setDraft({ ...draft, trigger: kind === 'scheduled' ? { kind, at_tick: 1 } : { kind, once: true, match_any: false, conditions: [] } });
                  }}
                >
                  <option value="scheduled">Scheduled</option>
                  <option value="conditional">Conditional</option>
                </select>
              </div>
              {draft.trigger.kind === 'scheduled' ? (
                <div>
                  <label className="label">At tick</label>
                  <input
                    type="number"
                    aria-label="Scheduled tick"
                    className="input font-mono"
                    min={1}
                    value={draft.trigger.at_tick ?? 1}
                    onChange={(e) => updateTrigger({ at_tick: Math.max(1, Number(e.target.value)) })}
                  />
                </div>
              ) : (
                <>
                  <label className="flex items-center gap-2 pt-6 text-sm text-slate-600 dark:text-slate-300">
                    <input type="checkbox" checked={Boolean(draft.trigger.once)} onChange={(e) => updateTrigger({ once: e.target.checked })} />
                    One-time
                  </label>
                  <label className="flex items-center gap-2 pt-6 text-sm text-slate-600 dark:text-slate-300">
                    <input type="checkbox" checked={Boolean(draft.trigger.match_any)} onChange={(e) => updateTrigger({ match_any: e.target.checked })} />
                    Match any (OR)
                  </label>
                </>
              )}
            </div>

            {draft.trigger.kind === 'conditional' ? (
              <div>
                <label className="label">Conditions</label>
                <div className="flex flex-col gap-2">
                  {(draft.trigger.conditions ?? []).map((cond, i) => (
                    <ConditionEditor
                      key={i}
                      condition={cond}
                      factions={universe.config.factions}
                      onChange={(next) => {
                        const conditions = [...(draft.trigger.conditions ?? [])];
                        conditions[i] = next;
                        updateTrigger({ conditions });
                      }}
                      onRemove={() => updateTrigger({ conditions: (draft.trigger.conditions ?? []).filter((_, idx) => idx !== i) })}
                    />
                  ))}
                  <button
                    className="btn-ghost self-start px-2 py-1 text-xs"
                    onClick={() =>
                      updateTrigger({
                        conditions: [...(draft.trigger.conditions ?? []), { field: 'population', operator: 'gt', value: 0 }],
                      })
                    }
                  >
                    + Condition
                  </button>
                </div>
              </div>
            ) : null}

            <div>
              <label className="label">Effects</label>
              <div className="flex flex-col gap-2">
                {draft.effects.map((effect, i) => (
                  <EffectEditor
                    key={i}
                    effect={effect}
                    factions={universe.config.factions}
                    onChange={(next) => setDraft({ ...draft, effects: draft.effects.map((ef, idx) => (idx === i ? next : ef)) })}
                    onRemove={() => setDraft({ ...draft, effects: draft.effects.filter((_, idx) => idx !== i) })}
                  />
                ))}
                <button
                  className="btn-ghost self-start px-2 py-1 text-xs"
                  onClick={() =>
                    setDraft({
                      ...draft,
                      effects: [...draft.effects, { kind: 'resource', resource: 'food', amount: 1, source_faction_id: universe.config.factions[0]?.id }],
                    })
                  }
                >
                  + Effect
                </button>
              </div>
            </div>

            <label className="flex items-center gap-2 text-sm text-slate-600 dark:text-slate-300">
              <input type="checkbox" checked={draft.enabled} onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })} />
              Enabled
            </label>
            {error ? <p className="text-sm text-rose-600 dark:text-rose-400" role="alert">{error}</p> : null}
            <div className="flex justify-end gap-2">
              <button className="btn-secondary" onClick={() => { setDraft(null); setEditingId(null); }}>Cancel</button>
              <button className="btn-primary" onClick={() => void saveDraft()}>Save event</button>
            </div>
          </div>
        ) : null}
      </Modal>
    </div>
  );
}
