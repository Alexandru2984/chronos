import { useState, type FormEvent } from 'react';
import type { Effect, EffectType, EventDefinition } from '../api/types';
import { uniqueKey } from '../lib/format';
import { ConditionBuilder, newComparison, type FactionOption } from './ConditionBuilder';
import { Button, EmptyState, IntField, SelectField, TextAreaField, TextField } from './ui';

const EFFECT_TYPES: EffectType[] = ['food', 'energy', 'materials', 'population', 'technology', 'stability', 'relationship'];

export function newEvent(name: string, taken: string[], tick = 10): EventDefinition {
  return {
    id: uniqueKey(name, taken),
    name: name.trim(),
    description: '',
    trigger: { type: 'scheduled', tick },
    effects: [{ type: 'food', faction: '*', delta: -100 }],
    chanceBp: 10_000,
  };
}

interface FormProps {
  event: EventDefinition;
  factions: FactionOption[];
  onChange: (event: EventDefinition) => void;
  /** Earliest tick a scheduled event may run. */
  minTick?: number;
}

/** Fields of a single event. */
export function EventFields({ event, factions, onChange, minTick = 1 }: FormProps) {
  const { trigger } = event;
  const setEffects = (effects: Effect[]) => onChange({ ...event, effects });
  const factionOptions = factions.map((f) => (
    <option key={f.key} value={f.key}>
      {f.name}
    </option>
  ));

  const changeEffectType = (index: number, type: EffectType) =>
    setEffects(
      event.effects.map((effect, i): Effect => {
        if (i !== index) return effect;
        if (type !== 'relationship') return { type, faction: effect.faction ?? '*', delta: effect.delta };
        return { type, source: factions[0]?.key ?? '', target: factions[1]?.key ?? '', delta: Math.max(-200, Math.min(200, effect.delta)) };
      }),
    );

  return (
    <div className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <TextField label="Event name" value={event.name} maxLength={100} onChange={(e) => onChange({ ...event, name: e.target.value })} />
        <TextAreaField label="Event description" value={event.description} maxLength={2000} onChange={(e) => onChange({ ...event, description: e.target.value })} />
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <SelectField
          label="Trigger"
          value={trigger.type}
          onChange={(e) =>
            onChange({
              ...event,
              trigger:
                e.target.value === 'scheduled'
                  ? { type: 'scheduled', tick: minTick }
                  : { type: 'conditional', once: true, condition: newComparison(factions[0]?.key) },
            })
          }
        >
          <option value="scheduled">Scheduled at a tick</option>
          <option value="conditional">When a condition becomes true</option>
        </SelectField>
        {trigger.type === 'scheduled' ? (
          <IntField label="Tick" min={minTick} value={trigger.tick ?? minTick} onChange={(tick) => onChange({ ...event, trigger: { ...trigger, tick } })} />
        ) : (
          <SelectField
            label="Repeats"
            value={trigger.once === false ? 'repeat' : 'once'}
            onChange={(e) => onChange({ ...event, trigger: { ...trigger, once: e.target.value === 'once' } })}
          >
            <option value="once">Only once</option>
            <option value="repeat">Each time it becomes true</option>
          </SelectField>
        )}
        <IntField
          label="Chance (%)"
          hint="Seeded and reproducible"
          min={1}
          max={100}
          value={Math.max(1, Math.round(event.chanceBp / 100))}
          onChange={(percent) => onChange({ ...event, chanceBp: percent * 100 })}
        />
      </div>
      {trigger.type === 'conditional' && trigger.condition && (
        <ConditionBuilder value={trigger.condition} factions={factions} requireFaction onChange={(condition) => onChange({ ...event, trigger: { ...trigger, condition } })} />
      )}
      <div className="space-y-2">
        <p className="text-sm font-medium">Effects</p>
        {event.effects.map((effect, index) => {
          const patch = (changes: Partial<Effect>) => setEffects(event.effects.map((e, i) => (i === index ? { ...e, ...changes } : e)));
          const relationship = effect.type === 'relationship';
          return (
            <div key={index} className="grid items-end gap-2 sm:grid-cols-[repeat(auto-fit,minmax(8rem,1fr))]">
              <SelectField label="Affects" value={effect.type} onChange={(e) => changeEffectType(index, e.target.value as EffectType)}>
                {EFFECT_TYPES.map((type) => (
                  <option key={type} value={type} disabled={type === 'relationship' && factions.length < 2}>
                    {type}
                  </option>
                ))}
              </SelectField>
              {relationship ? (
                <>
                  <SelectField label="From" value={effect.source ?? ''} onChange={(e) => patch({ source: e.target.value })}>
                    {factionOptions}
                  </SelectField>
                  <SelectField label="Toward" value={effect.target ?? ''} onChange={(e) => patch({ target: e.target.value })}>
                    {factionOptions}
                  </SelectField>
                </>
              ) : (
                <SelectField label="Faction" value={effect.faction ?? '*'} onChange={(e) => patch({ faction: e.target.value })}>
                  <option value="*">All factions</option>
                  {factionOptions}
                </SelectField>
              )}
              <IntField label="Change by" min={relationship ? -200 : -1e15} max={relationship ? 200 : 1e15} value={effect.delta} onChange={(delta) => patch({ delta })} />
              <Button small variant="ghost" disabled={event.effects.length === 1} onClick={() => setEffects(event.effects.filter((_, i) => i !== index))} aria-label="Remove effect">
                Remove
              </Button>
            </div>
          );
        })}
        <Button small onClick={() => setEffects([...event.effects, { type: 'stability', faction: '*', delta: -10 }])}>
          Add effect
        </Button>
      </div>
    </div>
  );
}

interface ListProps {
  events: EventDefinition[];
  factions: FactionOption[];
  onChange: (events: EventDefinition[]) => void;
  minTick?: number;
}

export function EventListEditor({ events, factions, onChange, minTick = 1 }: ListProps) {
  const [name, setName] = useState('');
  const add = (e: FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    onChange([...events, newEvent(name, events.map((x) => x.id), Math.max(10, minTick))]);
    setName('');
  };
  return (
    <div className="space-y-3">
      <form onSubmit={add} className="flex flex-wrap items-end gap-2">
        <TextField label="New event name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} wrapperClassName="flex-1 min-w-48" />
        <Button type="submit">Add event</Button>
      </form>
      {events.length === 0 && <EmptyState title="No events">History will unfold from resources and rules alone.</EmptyState>}
      {events.map((event, index) => (
        <fieldset key={event.id} className="card">
          <legend className="px-1 font-medium">
            {event.name || 'Unnamed event'} <code className="text-xs text-muted">{event.id}</code>
          </legend>
          <EventFields event={event} factions={factions} minTick={minTick} onChange={(next) => onChange(events.map((x, i) => (i === index ? next : x)))} />
          <div className="mt-3 flex justify-end">
            <Button small variant="danger" onClick={() => onChange(events.filter((_, i) => i !== index))} aria-label={`Remove event ${event.name}`}>
              Remove event
            </Button>
          </div>
        </fieldset>
      ))}
    </div>
  );
}
