import { useState } from 'react';
import { api } from '../api/client';
import type { EventDefinition, EventInfo, EventList, Timeline } from '../api/types';
import { useLoad } from '../lib/useLoad';
import { describeCondition, type FactionOption } from './ConditionBuilder';
import { EventFields, newEvent } from './EventEditor';
import { ExecutionList, factionName } from './StateView';
import { Badge, Button, EmptyState, ErrorBanner, Loading } from './ui';

function describeEvent(event: EventInfo, names: Record<string, string>): string {
  const when =
    event.trigger.type === 'scheduled'
      ? `At tick ${event.trigger.tick}`
      : `${event.trigger.once === false ? 'Each time' : 'Once when'} ${event.trigger.condition ? describeCondition(event.trigger.condition, names) : ''}`;
  const what = event.effects
    .map((e) =>
      e.type === 'relationship'
        ? `${names[e.source ?? ''] ?? e.source} → ${names[e.target ?? ''] ?? e.target} relationship ${e.delta >= 0 ? '+' : ''}${e.delta}`
        : `${e.faction === '*' ? 'all factions' : (names[e.faction ?? ''] ?? e.faction)} ${e.type} ${e.delta >= 0 ? '+' : ''}${e.delta}`,
    )
    .join(', ');
  const chance = event.chanceBp < 10_000 ? ` (${event.chanceBp / 100}% chance)` : '';
  return `${when}: ${what}${chance}`;
}

interface Props {
  timeline: Timeline;
  factions: FactionOption[];
  canEdit: boolean;
}

export function EventsPanel({ timeline, factions, canEdit }: Props) {
  const events = useLoad(`events:${timeline.id}:${timeline.currentTick}`, (signal) =>
    api.get<EventList>(`/timelines/${timeline.id}/events`, signal),
  );
  const [draft, setDraft] = useState<EventDefinition>();
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const names = Object.fromEntries(factions.map((f) => [f.key, f.name]));
  const running = Boolean(timeline.activeJobId);

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      await action();
      events.reload();
      return true;
    } catch (failure) {
      setError(failure);
      return false;
    } finally {
      setBusy(false);
    }
  };

  if (events.error) return <ErrorBanner error={events.error} onRetry={events.reload} />;
  if (!events.data) return <Loading />;

  return (
    <div className="space-y-4">
      {canEdit && !draft && (
        <Button
          variant="primary"
          disabled={running}
          onClick={() => setDraft(newEvent('New event', events.data!.events.map((e) => e.id), timeline.currentTick + 5))}
        >
          Add event
        </Button>
      )}
      {canEdit && running && <p className="text-sm text-muted">Events can be changed once the running simulation ends.</p>}
      {draft && (
        <form
          className="card space-y-3"
          aria-label="New event"
          onSubmit={async (e) => {
            e.preventDefault();
            const taken = events.data!.events.map((x) => x.id);
            const event = { ...draft, id: newEvent(draft.name || 'event', taken).id };
            if (await run(() => api.post(`/timelines/${timeline.id}/events`, event))) setDraft(undefined);
          }}
        >
          <EventFields event={draft} factions={factions} onChange={setDraft} minTick={timeline.currentTick + 1} />
          <p className="text-xs text-muted">The event takes effect from tick {timeline.currentTick + 1}. Recorded history does not change.</p>
          <div className="flex justify-end gap-2">
            <Button onClick={() => setDraft(undefined)}>Discard</Button>
            <Button type="submit" variant="primary" busy={busy} disabled={!draft.name.trim()}>
              Save event
            </Button>
          </div>
        </form>
      )}
      <ErrorBanner error={error} />
      {events.data.events.length === 0 && <EmptyState title="No events on this timeline" />}
      <ul className="space-y-2">
        {events.data.events.map((event) => (
          <li key={event.id} className="card flex flex-wrap items-center justify-between gap-2">
            <div className="min-w-0 flex-1">
              <p className="flex flex-wrap items-center gap-2 font-medium">
                {event.name}
                <Badge tone={event.status === 'executed' ? 'good' : event.status === 'cancelled' ? 'danger' : 'neutral'}>{event.status}</Badge>
                {event.executionCount > 0 && (
                  <Badge>
                    ran {event.executionCount}× · last at tick {event.lastExecutionTick}
                  </Badge>
                )}
              </p>
              <p className="text-sm break-words text-muted">{describeEvent(event, names)}</p>
            </div>
            {canEdit && (event.status === 'pending' || event.status === 'armed') && (
              <Button small variant="danger" disabled={running || busy} onClick={() => run(() => api.delete(`/timelines/${timeline.id}/events/${event.id}`))} aria-label={`Cancel ${event.name}`}>
                Cancel
              </Button>
            )}
          </li>
        ))}
      </ul>
      <section>
        <h3 className="mb-2 font-medium">Execution history</h3>
        <ExecutionList
          executions={[...events.data.history].reverse().slice(0, 100)}
          names={Object.fromEntries(factions.map((f) => [f.key, { name: factionName(timeline.factions ?? {}, f.key), description: '' }]))}
          empty="No event has run yet."
        />
      </section>
    </div>
  );
}
