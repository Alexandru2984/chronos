import { useEffect, useState, type FormEvent } from 'react';
import { api } from '../api/client';
import type { EventDefinition, Params, Timeline } from '../api/types';
import { applyScenario, changedParams, SCENARIOS, type Scenario } from '../lib/scenarios';
import type { FactionOption } from './ConditionBuilder';
import { EventListEditor } from './EventEditor';
import { ParamsEditor } from './RulesEditor';
import { Button, ErrorBanner, IntField, Modal, SelectField, TextAreaField, TextField } from './ui';

interface Props {
  timeline: Timeline;
  factions: FactionOption[];
  /** Tick to branch from; the dialog is closed when undefined. */
  tick: number | undefined;
  onClose: () => void;
  onForked: (timeline: Timeline) => void;
}

export function ForkDialog({ timeline, factions, tick: initialTick, onClose, onForked }: Props) {
  const [tick, setTick] = useState(0);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [scenario, setScenario] = useState<Scenario>('same');
  const [params, setParams] = useState<Params>(timeline.params);
  const [events, setEvents] = useState<EventDefinition[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();

  useEffect(() => {
    if (initialTick === undefined) return;
    setTick(initialTick);
    setName('');
    setDescription('');
    setScenario('same');
    setParams(timeline.params);
    setEvents([]);
    setError(undefined);
  }, [initialTick, timeline.params]);

  const choose = (next: Scenario, at: number) => {
    const applied = applyScenario(next, timeline.params, factions.map((f) => f.key), at);
    setScenario(next);
    setParams(applied.params);
    setEvents(applied.events);
    if (next !== 'same' && !name.trim()) setName(SCENARIOS.find((s) => s.id === next)!.label);
  };
  const changeTick = (next: number) => {
    setTick(next);
    // Events added by the branch must lie after the fork.
    setEvents((list) =>
      list.map((e) => (e.trigger.type === 'scheduled' && (e.trigger.tick ?? 0) <= next ? { ...e, trigger: { ...e.trigger, tick: next + 1 } } : e)),
    );
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      const overrides = changedParams(timeline.params, params);
      const created = await api.post<Timeline>(`/timelines/${timeline.id}/fork`, {
        tick,
        name,
        description,
        ...(Object.keys(overrides).length > 0 ? { params: overrides } : {}),
        events,
      });
      onForked(created);
    } catch (failure) {
      setError(failure);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title={`Branch from ${timeline.name}`} open={initialTick !== undefined} onClose={onClose} wide>
      <form onSubmit={submit} className="space-y-4">
        <div className="grid gap-3 sm:grid-cols-[8rem_1fr]">
          <IntField label="Fork at tick" max={timeline.currentTick} value={tick} onChange={changeTick} />
          <TextField label="Branch name" required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        </div>
        <TextAreaField label="Description" maxLength={2000} value={description} onChange={(e) => setDescription(e.target.value)} />
        <SelectField label="Scenario" value={scenario} onChange={(e) => choose(e.target.value as Scenario, tick)} hint={SCENARIOS.find((s) => s.id === scenario)!.help}>
          {SCENARIOS.map((s) => (
            <option key={s.id} value={s.id}>
              {s.label}
            </option>
          ))}
        </SelectField>
        <details>
          <summary className="cursor-pointer text-sm font-medium">Change laws for this branch</summary>
          <div className="mt-3">
            <ParamsEditor value={params} baseline={timeline.params} onChange={setParams} />
          </div>
        </details>
        <details>
          <summary className="cursor-pointer text-sm font-medium">Events for this branch ({events.length})</summary>
          <div className="mt-3">
            <EventListEditor events={events} factions={factions} onChange={setEvents} minTick={tick + 1} />
          </div>
        </details>
        <ErrorBanner error={error} />
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button type="submit" variant="primary" busy={busy}>
            Create branch
          </Button>
        </div>
      </form>
    </Modal>
  );
}
