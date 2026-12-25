import type { FactionConfig, FactionState } from '../api/types';
import { emptyFactionState } from '../api/types';

const stateFields: Array<{ key: keyof FactionState; label: string; max?: number }> = [
  { key: 'population', label: 'Population' },
  { key: 'food', label: 'Food' },
  { key: 'energy', label: 'Energy' },
  { key: 'materials', label: 'Materials' },
  { key: 'technology', label: 'Technology', max: 1000 },
  { key: 'stability', label: 'Stability', max: 1000 },
];

export function FactionListEditor({
  factions,
  onChange,
}: {
  factions: FactionConfig[];
  onChange: (next: FactionConfig[]) => void;
}) {
  const update = (index: number, patch: Partial<FactionConfig>) => {
    onChange(factions.map((f, i) => (i === index ? { ...f, ...patch } : f)));
  };
  const updateState = (index: number, key: keyof FactionState, value: number) => {
    onChange(
      factions.map((f, i) =>
        i === index ? { ...f, initial_state: { ...f.initial_state, [key]: Number.isFinite(value) ? value : 0 } } : f,
      ),
    );
  };

  return (
    <div className="flex flex-col gap-3">
      {factions.length === 0 ? (
        <p className="text-sm text-slate-500 dark:text-slate-400">No factions yet. A universe can start empty, but factions drive the simulation.</p>
      ) : null}
      {factions.map((faction, index) => (
        <div key={index} className="rounded-lg border border-slate-200 p-3 dark:border-ink-700">
          <div className="mb-2 flex items-center justify-between gap-2">
            <span className="text-sm font-semibold text-slate-700 dark:text-slate-200">Faction {index + 1}</span>
            <button
              type="button"
              className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400"
              onClick={() => onChange(factions.filter((_, i) => i !== index))}
            >
              Remove
            </button>
          </div>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <div>
              <label className="label">Identifier</label>
              <input
                className="input font-mono"
                aria-label="Faction identifier"
                value={faction.id}
                onChange={(e) => update(index, { id: e.target.value.trim() })}
                placeholder="faction_a"
              />
            </div>
            <div>
              <label className="label">Name</label>
              <input aria-label="Faction name" className="input" value={faction.name} onChange={(e) => update(index, { name: e.target.value })} />
            </div>
            <div>
              <label className="label">Description</label>
              <input aria-label="Faction description" className="input" value={faction.description} onChange={(e) => update(index, { description: e.target.value })} />
            </div>
          </div>
          <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
            {stateFields.map((field) => (
              <div key={field.key}>
                <label className="label">{field.label}</label>
                <input
                  type="number"
                  aria-label={`Faction ${field.label}`}
                  className="input font-mono"
                  value={faction.initial_state[field.key]}
                  min={0}
                  max={field.max}
                  onChange={(e) => updateState(index, field.key, Number(e.target.value))}
                />
              </div>
            ))}
          </div>
        </div>
      ))}
      <button
        type="button"
        className="btn-secondary self-start"
        onClick={() =>
          onChange([
            ...factions,
            {
              id: `faction_${factions.length + 1}`,
              name: `Faction ${factions.length + 1}`,
              description: '',
              initial_state: emptyFactionState(),
            },
          ])
        }
      >
        + Add faction
      </button>
    </div>
  );
}
