import { useState } from 'react';
import { api } from '../api/client';
import type { Faction, TimelineEvent } from '../types';
import { defaultEvent } from '../utils/defaults';
import { defaultPredicate, EffectsEditor, PredicateEditor } from './ExpressionEditor';
import { Alert, Field, Panel } from './ui';

interface Props {
  timelineId: string;
  events: TimelineEvent[];
  factions: Faction[];
  readOnly: boolean;
  onChanged: () => void;
}

export function EventEditor({ timelineId, events, factions, readOnly, onChanged }: Props) {
  const [draft, setDraft] = useState<TimelineEvent>(() => defaultEvent(factions[0]?.id ?? ''));
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const save = async () => {
    setError('');
    setBusy(true);
    try {
      await api.addEvent(timelineId, draft);
      setDraft(defaultEvent(factions[0]?.id ?? ''));
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not create event');
    } finally {
      setBusy(false);
    }
  };

  const remove = async (event: TimelineEvent) => {
    setError('');
    try {
      await api.deleteEvent(timelineId, event.id);
      onChanged();
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not delete event');
    }
  };

  return (
    <div className="space-y-5">
      {error && <Alert kind="error">{error}</Alert>}
      <div className="space-y-3">
        <h2 className="text-lg font-bold">Configured events ({events.length})</h2>
        {events.length === 0 && <p className="text-sm" style={{ color: 'var(--muted)' }}>No events defined. Add a scheduled or conditional event below.</p>}
        {events.map((ev) => (
          <Panel key={ev.id}>
            <div className="flex flex-wrap items-center justify-between gap-2 mb-2">
              <div>
                <span className="font-semibold">{ev.name}</span>
                <span className="ch-tag ml-2">{ev.trigger.type === 'scheduled' ? `Tick ${ev.trigger.tick}` : 'Conditional'}</span>
                {ev.status === 'executed' && <span className="ch-tag ml-2">Executed @ {ev.execution_tick}</span>}
              </div>
              {!readOnly && ev.status !== 'executed' && (
                <button className="ch-btn ch-btn-danger text-xs" onClick={() => void remove(ev)}>Delete</button>
              )}
            </div>
            <div className="text-xs ch-mono" style={{ color: 'var(--muted)' }}>{ev.id} — {ev.effects.map((e) => `${e.resource} ${e.delta >= 0 ? '+' : ''}${e.delta}`).join(', ')}</div>
          </Panel>
        ))}
      </div>

      {!readOnly && (
        <Panel>
          <h3 className="text-base font-bold mb-4">Add event</h3>
          <div className="grid gap-3 sm:grid-cols-3 mb-3">
            <Field label="Stable ID" htmlFor="ev-id">
              <input id="ev-id" className="ch-input" value={draft.id} onChange={(e) => setDraft({ ...draft, id: e.target.value })} />
            </Field>
            <Field label="Name" htmlFor="ev-name">
              <input id="ev-name" className="ch-input" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
            </Field>
            <Field label="Trigger" htmlFor="ev-trigger">
              <select
                id="ev-trigger"
                className="ch-select"
                value={draft.trigger.type}
                onChange={(e) =>
                  setDraft({
                    ...draft,
                    trigger: e.target.value === 'scheduled'
                      ? { type: 'scheduled', tick: Math.max(1, draft.trigger.tick ?? 1) }
                      : { type: 'conditional', predicate: defaultPredicate(), once: true },
                  })
                }
              >
                <option value="scheduled">Scheduled tick</option>
                <option value="conditional">Conditional (once)</option>
              </select>
            </Field>
          </div>
          <Field label="Description" htmlFor="ev-desc">
            <input id="ev-desc" className="ch-input" value={draft.description ?? ''} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
          </Field>
          <div className="mt-3">
            {draft.trigger.type === 'scheduled' ? (
              <Field label="Execution tick" htmlFor="ev-tick">
                <input
                  id="ev-tick"
                  type="number"
                  min={1}
                  className="ch-input w-32"
                  value={draft.trigger.tick ?? 1}
                  onChange={(e) => setDraft({ ...draft, trigger: { ...draft.trigger, tick: Math.max(1, Math.trunc(Number(e.target.value) || 1)) } })}
                />
              </Field>
            ) : (
              <PredicateEditor
                prefix="ev-pred"
                value={draft.trigger.predicate ?? defaultPredicate()}
                factions={factions}
                onChange={(predicate) => setDraft({ ...draft, trigger: { ...draft.trigger, type: 'conditional', predicate, once: true } })}
              />
            )}
          </div>
          <div className="mt-3">
            <EffectsEditor effects={draft.effects} factions={factions} onChange={(effects) => setDraft({ ...draft, effects })} />
          </div>
          <div className="mt-4 flex justify-end">
            <button className="ch-btn ch-btn-primary" onClick={() => void save()} disabled={busy || draft.id === '' || draft.name === ''}>
              {busy ? 'Saving…' : 'Create event'}
            </button>
          </div>
        </Panel>
      )}
    </div>
  );
}
