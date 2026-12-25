import type { Faction } from '../types';
import { defaultFaction } from '../utils/defaults';
import { Field, Panel } from './ui';

interface Props {
  factions: Faction[];
  onChange: (factions: Faction[]) => void;
  disabled?: boolean;
}

const numericFields: Array<{ key: keyof Faction; label: string; max?: number }> = [
  { key: 'population', label: 'Population' },
  { key: 'food', label: 'Food' },
  { key: 'energy', label: 'Energy' },
  { key: 'materials', label: 'Materials' },
  { key: 'technology', label: 'Technology (0–1000)', max: 1000 },
  { key: 'stability', label: 'Stability (0–1000)', max: 1000 },
];

export function FactionEditor({ factions, onChange, disabled }: Props) {
  const update = (index: number, patch: Partial<Faction>) => {
    onChange(factions.map((f, i) => (i === index ? { ...f, ...patch } : f)));
  };
  const updateModifier = (
    index: number,
    kind: 'production_modifiers' | 'consumption_modifiers',
    key: 'food' | 'energy' | 'materials',
    value: number,
  ) => {
    const f = factions[index];
    if (!f) return;
    update(index, { [kind]: { ...f[kind], [key]: value } });
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-bold">Factions</h2>
        {!disabled && (
          <button type="button"
            className="ch-btn ch-btn-primary text-xs"
            onClick={() => onChange([...factions, defaultFaction(factions.length + 1)])}
            disabled={factions.length >= 32}
          >
            + Add faction
          </button>
        )}
      </div>
      {factions.length === 0 && <p className="text-sm" style={{ color: 'var(--muted)' }}>No factions defined yet.</p>}
      {factions.map((f, idx) => (
        <Panel key={idx}>
          <div className="flex flex-wrap items-center justify-between gap-2 mb-4">
            <div className="flex items-center gap-2">
              <span className="ch-tag">ID: {f.id || 'unset'}</span>
              <input
                aria-label={`Faction ${idx + 1} id`}
                className="ch-input w-40"
                value={f.id}
                disabled={disabled}
                onChange={(e) => update(idx, { id: e.target.value })}
              />
            </div>
            {!disabled && (
              <button type="button" className="ch-btn ch-btn-danger text-xs" onClick={() => onChange(factions.filter((_, i) => i !== idx))}>
                Remove
              </button>
            )}
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            <Field label={`Faction ${idx + 1} name`} htmlFor={`fac-name-${idx}`}>
              <input
                id={`fac-name-${idx}`}
                className="ch-input"
                value={f.name}
                disabled={disabled}
                onChange={(e) => update(idx, { name: e.target.value })}
              />
            </Field>
            <Field label={`Faction ${idx + 1} description`} htmlFor={`fac-desc-${idx}`}>
              <input
                id={`fac-desc-${idx}`}
                className="ch-input"
                value={f.description ?? ''}
                disabled={disabled}
                onChange={(e) => update(idx, { description: e.target.value })}
              />
            </Field>
            {numericFields.map(({ key, label, max }) => (
              <Field key={key} label={`Faction ${idx + 1} ${label}`} htmlFor={`fac-${key}-${idx}`}>
                <input
                  id={`fac-${key}-${idx}`}
                  type="number"
                  min={0}
                  max={max}
                  className="ch-input"
                  value={Number(f[key])}
                  disabled={disabled}
                  onChange={(e) => update(idx, { [key]: Math.max(0, Math.trunc(Number(e.target.value) || 0)) })}
                />
              </Field>
            ))}
          </div>
          <div className="grid gap-3 sm:grid-cols-2 mt-4 pt-4 border-t" style={{ borderColor: 'var(--border)' }}>
            {(['production_modifiers', 'consumption_modifiers'] as const).map((kind) => (
              <div key={kind}>
                <div className="text-xs font-semibold uppercase mb-2" style={{ color: 'var(--muted)' }}>
                  {kind === 'production_modifiers' ? 'Production modifiers (bps)' : 'Consumption modifiers (bps)'}
                </div>
                <div className="grid grid-cols-3 gap-2">
                  {(['food', 'energy', 'materials'] as const).map((key) => (
                    <Field key={key} label={`Faction ${idx + 1} ${kind === 'production_modifiers' ? 'production' : 'consumption'} ${key} bps`} htmlFor={`${kind}-${key}-${idx}`}>
                      <input
                        id={`${kind}-${key}-${idx}`}
                        type="number"
                        min={-10000}
                        max={10000}
                        className="ch-input"
                        value={f[kind]?.[key] ?? 0}
                        disabled={disabled}
                        onChange={(e) =>
                          updateModifier(idx, kind, key, Math.max(-10000, Math.min(10000, Math.trunc(Number(e.target.value) || 0))))
                        }
                      />
                    </Field>
                  ))}
                </div>
              </div>
            ))}
          </div>
        </Panel>
      ))}
    </div>
  );
}
