import { Plus, Trash2 } from 'lucide-react';
import type { FactionInput, RelationshipInput } from '../types/chronos';
import { deriveRelationshipStatus, slugifyKey, statusBadgeClass } from '../utils/format';

interface FactionEditorPanelProps {
  factions: FactionInput[];
  relationships: RelationshipInput[];
  onChangeFactions: (next: FactionInput[]) => void;
  onChangeRelationships: (next: RelationshipInput[]) => void;
  readOnly?: boolean;
}

export function FactionEditorPanel({
  factions,
  relationships,
  onChangeFactions,
  onChangeRelationships,
  readOnly = false,
}: FactionEditorPanelProps) {
  const addFaction = () => {
    const idx = factions.length + 1;
    const key = `faction-${idx}`;
    onChangeFactions([
      ...factions,
      {
        key,
        name: `Civilization ${idx}`,
        description: '',
        population: 100,
        food: 100,
        energy: 100,
        materials: 100,
        technology: 10,
        stability: 500,
        production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
        consumption_modifiers: { food_bps: 0, energy_bps: 0 },
      },
    ]);
  };

  const updateFaction = (idx: number, patch: Partial<FactionInput>) => {
    const prevKey = factions[idx]?.key;
    const next = factions.map((f, i) => (i === idx ? { ...f, ...patch } : f));
    onChangeFactions(next);
    if (patch.key && prevKey && patch.key !== prevKey) {
      onChangeRelationships(
        relationships.map((r) => ({
          ...r,
          source_faction_key: r.source_faction_key === prevKey ? patch.key! : r.source_faction_key,
          target_faction_key: r.target_faction_key === prevKey ? patch.key! : r.target_faction_key,
        }))
      );
    }
  };

  const removeFaction = (idx: number) => {
    const key = factions[idx]?.key;
    onChangeFactions(factions.filter((_, i) => i !== idx));
    if (key) {
      onChangeRelationships(
        relationships.filter((r) => r.source_faction_key !== key && r.target_faction_key !== key)
      );
    }
  };

  const addRelationship = () => {
    if (factions.length < 2) return;
    const first = factions[0]!;
    const second = factions[1]!;
    onChangeRelationships([
      ...relationships,
      {
        source_faction_key: first.key,
        target_faction_key: second.key,
        score: 0,
        status: 'neutral',
      },
    ]);
  };

  return (
    <div className="space-y-6">
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-base font-semibold text-slate-900 dark:text-white">
              Factions &amp; Civilizations ({factions.length})
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Define starting populations, resource pools, technology (0–1000), stability (0–1000), and rate modifiers.
            </p>
          </div>
          {!readOnly && (
            <button
              type="button"
              onClick={addFaction}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white"
            >
              <Plus className="w-4 h-4" />
              Add Faction
            </button>
          )}
        </div>

        {factions.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-300 dark:border-slate-700 p-8 text-center text-sm text-slate-500">
            No factions configured yet. Add at least one faction to simulate resource dynamics.
          </div>
        ) : (
          <div className="space-y-4">
            {factions.map((f, idx) => (
              <div
                key={idx}
                className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-4"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 flex-1">
                    <label className="block space-y-1">
                      <span className="text-xs font-medium text-slate-600 dark:text-slate-300">Name</span>
                      <input
                        type="text"
                        disabled={readOnly}
                        value={f.name}
                        onChange={(e) => updateFaction(idx, { name: e.target.value })}
                        className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="text-xs font-medium text-slate-600 dark:text-slate-300">Stable Key</span>
                      <input
                        type="text"
                        disabled={readOnly}
                        value={f.key}
                        onChange={(e) => updateFaction(idx, { key: slugifyKey(e.target.value) })}
                        className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm font-mono"
                      />
                    </label>
                    <label className="block space-y-1">
                      <span className="text-xs font-medium text-slate-600 dark:text-slate-300">Description</span>
                      <input
                        type="text"
                        disabled={readOnly}
                        value={f.description}
                        onChange={(e) => updateFaction(idx, { description: e.target.value })}
                        placeholder="Optional lore or doctrine"
                        className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-sm"
                      />
                    </label>
                  </div>
                  {!readOnly && (
                    <button
                      type="button"
                      onClick={() => removeFaction(idx)}
                      aria-label={`Remove faction ${f.name}`}
                      className="p-2 rounded-lg text-slate-400 hover:text-rose-500 hover:bg-rose-500/10"
                    >
                      <Trash2 className="w-4 h-4" />
                    </button>
                  )}
                </div>

                <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
                  {(
                    [
                      ['population', 'Population', 0, undefined],
                      ['food', 'Food', 0, undefined],
                      ['energy', 'Energy', 0, undefined],
                      ['materials', 'Materials', 0, undefined],
                      ['technology', 'Tech (0-1000)', 0, 1000],
                      ['stability', 'Stability (0-1000)', 0, 1000],
                    ] as const
                  ).map(([field, label, min, max]) => (
                    <label key={field} className="block space-y-1">
                      <span className="text-xs text-slate-500 dark:text-slate-400">{label}</span>
                      <input
                        type="number"
                        disabled={readOnly}
                        min={min}
                        max={max}
                        value={f[field]}
                        onChange={(e) => {
                          const v = parseInt(e.target.value, 10);
                          updateFaction(idx, { [field]: Number.isNaN(v) ? 0 : v });
                        }}
                        className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-sm font-mono"
                      />
                    </label>
                  ))}
                </div>

                <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 pt-2 border-t border-slate-100 dark:border-slate-800">
                  <label className="block space-y-1">
                    <span className="text-[11px] text-slate-500">Food Prod Mod (bps)</span>
                    <input
                      type="number"
                      disabled={readOnly}
                      value={f.production_modifiers.food_bps}
                      onChange={(e) =>
                        updateFaction(idx, {
                          production_modifiers: {
                            ...f.production_modifiers,
                            food_bps: parseInt(e.target.value, 10) || 0,
                          },
                        })
                      }
                      className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="text-[11px] text-slate-500">Energy Prod Mod (bps)</span>
                    <input
                      type="number"
                      disabled={readOnly}
                      value={f.production_modifiers.energy_bps}
                      onChange={(e) =>
                        updateFaction(idx, {
                          production_modifiers: {
                            ...f.production_modifiers,
                            energy_bps: parseInt(e.target.value, 10) || 0,
                          },
                        })
                      }
                      className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="text-[11px] text-slate-500">Materials Prod Mod (bps)</span>
                    <input
                      type="number"
                      disabled={readOnly}
                      value={f.production_modifiers.materials_bps}
                      onChange={(e) =>
                        updateFaction(idx, {
                          production_modifiers: {
                            ...f.production_modifiers,
                            materials_bps: parseInt(e.target.value, 10) || 0,
                          },
                        })
                      }
                      className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="text-[11px] text-slate-500">Food Cons Mod (bps)</span>
                    <input
                      type="number"
                      disabled={readOnly}
                      value={f.consumption_modifiers.food_bps}
                      onChange={(e) =>
                        updateFaction(idx, {
                          consumption_modifiers: {
                            ...f.consumption_modifiers,
                            food_bps: parseInt(e.target.value, 10) || 0,
                          },
                        })
                      }
                      className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                    />
                  </label>
                  <label className="block space-y-1">
                    <span className="text-[11px] text-slate-500">Energy Cons Mod (bps)</span>
                    <input
                      type="number"
                      disabled={readOnly}
                      value={f.consumption_modifiers.energy_bps}
                      onChange={(e) =>
                        updateFaction(idx, {
                          consumption_modifiers: {
                            ...f.consumption_modifiers,
                            energy_bps: parseInt(e.target.value, 10) || 0,
                          },
                        })
                      }
                      className="w-full rounded-md border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2 py-1 text-xs font-mono"
                    />
                  </label>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <div>
            <h3 className="text-base font-semibold text-slate-900 dark:text-white">
              Diplomatic Relationships ({relationships.length})
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Scores range from -100 (hostile) to +100 (allied).
            </p>
          </div>
          {!readOnly && (
            <button
              type="button"
              disabled={factions.length < 2}
              onClick={addRelationship}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800 disabled:opacity-40"
            >
              <Plus className="w-4 h-4" />
              Add Relationship
            </button>
          )}
        </div>

        {relationships.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-300 dark:border-slate-700 p-6 text-center text-xs text-slate-500">
            No diplomatic links configured. Add at least two factions to define diplomacy.
          </div>
        ) : (
          <div className="space-y-2.5">
            {relationships.map((rel, idx) => (
              <div
                key={idx}
                className="flex flex-wrap items-center gap-3 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-3"
              >
                <select
                  aria-label="Source faction"
                  disabled={readOnly}
                  value={rel.source_faction_key}
                  onChange={(e) =>
                    onChangeRelationships(
                      relationships.map((r, i) => (i === idx ? { ...r, source_faction_key: e.target.value } : r))
                    )
                  }
                  className="rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs font-mono"
                >
                  {factions.map((f) => (
                    <option key={f.key} value={f.key}>
                      {f.name} ({f.key})
                    </option>
                  ))}
                </select>
                <span className="text-xs text-slate-400">→</span>
                <select
                  aria-label="Target faction"
                  disabled={readOnly}
                  value={rel.target_faction_key}
                  onChange={(e) =>
                    onChangeRelationships(
                      relationships.map((r, i) => (i === idx ? { ...r, target_faction_key: e.target.value } : r))
                    )
                  }
                  className="rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-2.5 py-1.5 text-xs font-mono"
                >
                  {factions.map((f) => (
                    <option key={f.key} value={f.key}>
                      {f.name} ({f.key})
                    </option>
                  ))}
                </select>

                <div className="flex items-center gap-2 flex-1 min-w-[180px]">
                  <input
                    type="range"
                    aria-label="Relationship score"
                    disabled={readOnly}
                    min={-100}
                    max={100}
                    value={rel.score}
                    onChange={(e) => {
                      const score = parseInt(e.target.value, 10);
                      onChangeRelationships(
                        relationships.map((r, i) =>
                          i === idx ? { ...r, score, status: deriveRelationshipStatus(score) } : r
                        )
                      );
                    }}
                    className="flex-1 accent-cosmos-600"
                  />
                  <span className="w-10 text-right font-mono text-xs font-semibold">{rel.score}</span>
                </div>

                <span className={`px-2 py-0.5 rounded-full text-xs border font-medium capitalize ${statusBadgeClass(rel.status)}`}>
                  {rel.status}
                </span>

                {!readOnly && (
                  <button
                    type="button"
                    aria-label="Remove relationship"
                    onClick={() => onChangeRelationships(relationships.filter((_, i) => i !== idx))}
                    className="p-1.5 text-slate-400 hover:text-rose-500"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
