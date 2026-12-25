import { useState, type FormEvent } from 'react';
import type { Faction, Modifiers } from '../api/types';
import { newFaction } from '../lib/definition';
import { Button, EmptyState, IntField, TextAreaField, TextField } from './ui';

const RESOURCES: (keyof Modifiers)[] = ['food', 'energy', 'materials'];

function ModifierFields({ legend, value, onChange }: { legend: string; value: Modifiers; onChange: (value: Modifiers) => void }) {
  return (
    <fieldset>
      <legend className="mb-1 text-sm font-medium">{legend} (%)</legend>
      <div className="grid grid-cols-3 gap-2">
        {RESOURCES.map((resource) => (
          <IntField
            key={resource}
            label={resource[0]!.toUpperCase() + resource.slice(1)}
            value={Math.round(value[resource] / 100)}
            max={1000}
            onChange={(percent) => onChange({ ...value, [resource]: percent * 100 })}
          />
        ))}
      </div>
    </fieldset>
  );
}

export function FactionEditor({ factions, onChange }: { factions: Faction[]; onChange: (factions: Faction[]) => void }) {
  const [name, setName] = useState('');

  const add = (event: FormEvent) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) return;
    onChange([...factions, newFaction(trimmed, factions)]);
    setName('');
  };
  const update = (index: number, changes: Partial<Faction>) =>
    onChange(factions.map((f, i) => (i === index ? { ...f, ...changes } : f)));

  return (
    <div className="space-y-3">
      <form onSubmit={add} className="flex flex-wrap items-end gap-2">
        <TextField label="New faction name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} wrapperClassName="flex-1 min-w-48" />
        <Button type="submit" variant="primary" disabled={!name.trim() || factions.length >= 50}>
          Add faction
        </Button>
      </form>
      {factions.length === 0 && <EmptyState title="No factions yet">Add the civilizations that inhabit this universe.</EmptyState>}
      {factions.map((faction, index) => (
        <details key={faction.key} className="card" open={factions.length <= 4}>
          <summary className="cursor-pointer font-medium">
            {faction.name || 'Unnamed faction'} <code className="ml-1 text-xs text-muted">{faction.key}</code>
          </summary>
          <div className="mt-4 space-y-4">
            <div className="grid gap-3 sm:grid-cols-2">
              <TextField label="Name" value={faction.name} maxLength={100} onChange={(e) => update(index, { name: e.target.value })} />
              <TextAreaField label="Description" value={faction.description} maxLength={2000} onChange={(e) => update(index, { description: e.target.value })} />
            </div>
            <fieldset>
              <legend className="mb-1 text-sm font-medium">Initial state</legend>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                <IntField label="Population" value={faction.population} onChange={(population) => update(index, { population })} />
                <IntField label="Food" value={faction.food} onChange={(food) => update(index, { food })} />
                <IntField label="Energy" value={faction.energy} onChange={(energy) => update(index, { energy })} />
                <IntField label="Materials" value={faction.materials} onChange={(materials) => update(index, { materials })} />
                <IntField label="Technology" hint="0–1000" max={1000} value={faction.technology} onChange={(technology) => update(index, { technology })} />
                <IntField label="Stability" hint="0–1000" max={1000} value={faction.stability} onChange={(stability) => update(index, { stability })} />
              </div>
            </fieldset>
            <div className="grid gap-3 md:grid-cols-2">
              <ModifierFields legend="Production modifiers" value={faction.productionModifiers} onChange={(productionModifiers) => update(index, { productionModifiers })} />
              <ModifierFields legend="Consumption modifiers" value={faction.consumptionModifiers} onChange={(consumptionModifiers) => update(index, { consumptionModifiers })} />
            </div>
            <div className="flex justify-end">
              <Button small variant="danger" onClick={() => onChange(factions.filter((_, i) => i !== index))} aria-label={`Remove ${faction.name}`}>
                Remove faction
              </Button>
            </div>
          </div>
        </details>
      ))}
    </div>
  );
}
