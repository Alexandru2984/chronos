import type { Effect, FactionConfig } from '../api/types';

const effectKinds: Array<{ value: Effect['kind']; label: string }> = [
  { value: 'resource', label: 'Resource' },
  { value: 'population', label: 'Population' },
  { value: 'technology', label: 'Technology' },
  { value: 'stability', label: 'Stability' },
  { value: 'relationship', label: 'Relationship score' },
];

export function EffectEditor({
  effect,
  factions,
  onChange,
  onRemove,
}: {
  effect: Effect;
  factions: FactionConfig[];
  onChange: (next: Effect) => void;
  onRemove: () => void;
}) {
  const factionSelect = (value: string | undefined, key: 'source_faction_id' | 'target_faction_id') => (
    <div>
      <label className="label">{key === 'source_faction_id' ? 'Source' : 'Target'} faction</label>
      <select className="input" value={value ?? ''} onChange={(e) => onChange({ ...effect, [key]: e.target.value })}>
        <option value="">—</option>
        {factions.map((f) => <option key={f.id} value={f.id}>{f.name || f.id}</option>)}
      </select>
    </div>
  );

  return (
    <div className="flex flex-wrap items-end gap-2 rounded-lg border border-slate-200 p-2 dark:border-ink-700">
      <div>
        <label className="label">Effect</label>
        <select
          className="input"
          value={effect.kind}
          onChange={(e) => onChange({ ...effect, kind: e.target.value as Effect['kind'] })}
        >
          {effectKinds.map((k) => <option key={k.value} value={k.value}>{k.label}</option>)}
        </select>
      </div>
      {effect.kind === 'resource' ? (
        <div>
          <label className="label">Resource</label>
          <select
            className="input"
            value={effect.resource ?? 'food'}
            onChange={(e) => onChange({ ...effect, resource: e.target.value as 'food' | 'energy' | 'materials' })}
          >
            <option value="food">Food</option>
            <option value="energy">Energy</option>
            <option value="materials">Materials</option>
          </select>
        </div>
      ) : null}
      {factionSelect(effect.source_faction_id, 'source_faction_id')}
      {effect.kind === 'relationship' ? factionSelect(effect.target_faction_id, 'target_faction_id') : null}
      {effect.kind === 'relationship' ? (
        <div>
          <label className="label">Score delta</label>
          <input
            type="number"
            className="input w-28 font-mono"
            value={effect.score_delta ?? 0}
            min={-1000}
            max={1000}
            onChange={(e) => onChange({ ...effect, score_delta: Number(e.target.value) })}
          />
        </div>
      ) : (
        <div>
          <label className="label">Amount</label>
          <input
            type="number"
            className="input w-28 font-mono"
            value={effect.amount ?? 0}
            onChange={(e) => onChange({ ...effect, amount: Number(e.target.value) })}
          />
        </div>
      )}
      <button type="button" className="btn-ghost px-2 py-1 text-xs text-rose-600 dark:text-rose-400" onClick={onRemove}>
        Remove
      </button>
    </div>
  );
}
