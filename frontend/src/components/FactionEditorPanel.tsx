import { useState } from 'react';
import { Handshake, Plus, Shield, Trash2, Users } from 'lucide-react';
import {
  deriveRelationshipStatus,
  type FactionState,
  type RelationshipState,
  type RelationshipStatus,
} from '../types/models';

interface FactionEditorPanelProps {
  factions: FactionState[];
  relationships: RelationshipState[];
  readOnly?: boolean;
  onChange: (nextFactions: FactionState[], nextRelationships: RelationshipState[]) => void;
  onSave?: () => Promise<void>;
  saving?: boolean;
}

export function FactionEditorPanel({
  factions,
  relationships,
  readOnly = false,
  onChange,
  onSave,
  saving = false,
}: FactionEditorPanelProps) {
  const [newFactionName, setNewFactionName] = useState('');
  const [relSource, setRelSource] = useState('');
  const [relTarget, setRelTarget] = useState('');
  const [relScore, setRelScore] = useState(50);

  const addFaction = () => {
    const trimmed = newFactionName.trim() || `Civilization ${factions.length + 1}`;
    const baseSlug = trimmed
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 32) || 'faction';
    let slug = baseSlug;
    let counter = 2;
    while (factions.some((f) => f.id === slug)) {
      slug = `${baseSlug}-${counter++}`;
    }

    const created: FactionState = {
      id: slug,
      name: trimmed,
      description: '',
      population: 100,
      food: 100,
      energy: 100,
      materials: 100,
      technology: 10,
      stability: 500,
      production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
    };
    onChange([...factions, created], relationships);
    setNewFactionName('');
  };

  const updateFaction = (idx: number, patch: Partial<FactionState>) => {
    const next = factions.map((f, i) => (i === idx ? { ...f, ...patch } : f));
    onChange(next, relationships);
  };

  const removeFaction = (id: string) => {
    if (factions.length <= 1) return;
    const nextFactions = factions.filter((f) => f.id !== id);
    const nextRels = relationships.filter((r) => r.source_faction_id !== id && r.target_faction_id !== id);
    onChange(nextFactions, nextRels);
  };

  const addOrUpdateRelationship = () => {
    const src = relSource || factions[0]?.id || '';
    const dst = relTarget || factions[1]?.id || '';
    if (!src || !dst || src === dst) return;
    const clampedScore = Math.max(-100, Math.min(100, Math.trunc(relScore)));
    const status: RelationshipStatus = deriveRelationshipStatus(clampedScore);

    const existingIdx = relationships.findIndex(
      (r) => r.source_faction_id === src && r.target_faction_id === dst
    );
    const entry: RelationshipState = {
      source_faction_id: src,
      target_faction_id: dst,
      score: clampedScore,
      status,
    };
    if (existingIdx >= 0) {
      const next = [...relationships];
      next[existingIdx] = entry;
      onChange(factions, next);
    } else {
      onChange(factions, [...relationships, entry]);
    }
  };

  const removeRelationship = (idx: number) => {
    onChange(
      factions,
      relationships.filter((_, i) => i !== idx)
    );
  };

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div>
            <h3 className="text-base font-semibold flex items-center gap-2">
              <Users className="w-4 h-4 text-sky-500" />
              Civilizations &amp; Initial Resource Configuration ({factions.length})
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Configure population, stockpiles, technology (0..1000), stability (0..1000), and basis-point modifiers.
            </p>
          </div>

          {!readOnly && (
            <div className="flex items-center gap-2">
              <input
                type="text"
                placeholder="New faction name..."
                aria-label="New faction name"
                value={newFactionName}
                onChange={(e) => setNewFactionName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter') {
                    e.preventDefault();
                    addFaction();
                  }
                }}
                className="px-3 py-1.5 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              />
              <button
                type="button"
                onClick={addFaction}
                data-testid="add-faction-btn"
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white"
              >
                <Plus className="w-4 h-4" />
                Add Faction
              </button>
            </div>
          )}
        </div>

        <div className="space-y-4">
          {factions.map((f, idx) => (
            <div
              key={f.id}
              data-testid={`faction-card-${f.id}`}
              className="rounded-xl border border-slate-200 dark:border-slate-800 p-4 bg-slate-50/60 dark:bg-slate-950/50 space-y-3"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2 flex-1">
                  <span className="px-2 py-0.5 rounded text-xs font-mono bg-slate-200 dark:bg-slate-800 text-slate-700 dark:text-slate-300">
                    ID: {f.id}
                  </span>
                  <input
                    type="text"
                    disabled={readOnly}
                    aria-label={`Faction ${f.id} name`}
                    value={f.name}
                    onChange={(e) => updateFaction(idx, { name: e.target.value })}
                    className="px-2.5 py-1 rounded-md text-sm font-semibold border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                  />
                  <input
                    type="text"
                    disabled={readOnly}
                    placeholder="Faction description..."
                    aria-label={`Faction ${f.id} description`}
                    value={f.description ?? ''}
                    onChange={(e) => updateFaction(idx, { description: e.target.value })}
                    className="flex-1 min-w-[180px] px-2.5 py-1 rounded-md text-xs border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
                  />
                </div>
                {!readOnly && factions.length > 1 && (
                  <button
                    type="button"
                    aria-label={`Remove faction ${f.name}`}
                    onClick={() => removeFaction(f.id)}
                    className="p-1.5 rounded-lg text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>

              <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
                <NumberField
                  label="Population"
                  min={0}
                  value={f.population}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { population: Math.max(0, v) })}
                />
                <NumberField
                  label="Food"
                  min={0}
                  value={f.food}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { food: Math.max(0, v) })}
                />
                <NumberField
                  label="Energy"
                  min={0}
                  value={f.energy}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { energy: Math.max(0, v) })}
                />
                <NumberField
                  label="Materials"
                  min={0}
                  value={f.materials}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { materials: Math.max(0, v) })}
                />
                <NumberField
                  label="Tech (0-1000)"
                  min={0}
                  max={1000}
                  value={f.technology}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { technology: Math.max(0, Math.min(1000, v)) })}
                />
                <NumberField
                  label="Stability (0-1000)"
                  min={0}
                  max={1000}
                  value={f.stability}
                  disabled={readOnly}
                  onChange={(v) => updateFaction(idx, { stability: Math.max(0, Math.min(1000, v)) })}
                />
              </div>

              <details className="text-xs">
                <summary className="cursor-pointer font-medium text-slate-600 dark:text-slate-400 hover:text-sky-500">
                  Production &amp; Consumption Modifiers (bps: 0 = +0%, 2500 = +25%, -2000 = -20%)
                </summary>
                <div className="mt-2 grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5">
                  <NumberField
                    label="Prod Food bps"
                    min={-10000}
                    max={100000}
                    value={f.production_modifiers.food_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        production_modifiers: { ...f.production_modifiers, food_bps: v },
                      })
                    }
                  />
                  <NumberField
                    label="Prod Energy bps"
                    min={-10000}
                    max={100000}
                    value={f.production_modifiers.energy_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        production_modifiers: { ...f.production_modifiers, energy_bps: v },
                      })
                    }
                  />
                  <NumberField
                    label="Prod Mat bps"
                    min={-10000}
                    max={100000}
                    value={f.production_modifiers.materials_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        production_modifiers: { ...f.production_modifiers, materials_bps: v },
                      })
                    }
                  />
                  <NumberField
                    label="Cons Food bps"
                    min={-10000}
                    max={100000}
                    value={f.consumption_modifiers.food_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        consumption_modifiers: { ...f.consumption_modifiers, food_bps: v },
                      })
                    }
                  />
                  <NumberField
                    label="Cons Energy bps"
                    min={-10000}
                    max={100000}
                    value={f.consumption_modifiers.energy_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        consumption_modifiers: { ...f.consumption_modifiers, energy_bps: v },
                      })
                    }
                  />
                  <NumberField
                    label="Cons Mat bps"
                    min={-10000}
                    max={100000}
                    value={f.consumption_modifiers.materials_bps}
                    disabled={readOnly}
                    onChange={(v) =>
                      updateFaction(idx, {
                        consumption_modifiers: { ...f.consumption_modifiers, materials_bps: v },
                      })
                    }
                  />
                </div>
              </details>
            </div>
          ))}
        </div>
      </div>

      {/* Diplomatic Relationships Section */}
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm">
        <h3 className="text-base font-semibold flex items-center gap-2 mb-1">
          <Handshake className="w-4 h-4 text-indigo-500" />
          Diplomatic Relationships ({relationships.length})
        </h3>
        <p className="text-xs text-slate-500 dark:text-slate-400 mb-4">
          Define diplomatic stances from -100 (Hostile) through 0 (Neutral) to +100 (Cooperative).
        </p>

        {!readOnly && factions.length >= 2 && (
          <div className="grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end mb-4 p-3 rounded-lg bg-slate-50 dark:bg-slate-950/50 border border-slate-200 dark:border-slate-800">
            <div className="sm:col-span-3">
              <label className="block text-xs font-medium mb-1">Source Faction</label>
              <select
                aria-label="Relationship source faction"
                value={relSource || factions[0]?.id || ''}
                onChange={(e) => setRelSource(e.target.value)}
                className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              >
                {factions.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="sm:col-span-3">
              <label className="block text-xs font-medium mb-1">Target Faction</label>
              <select
                aria-label="Relationship target faction"
                value={relTarget || factions[1]?.id || ''}
                onChange={(e) => setRelTarget(e.target.value)}
                className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              >
                {factions.map((f) => (
                  <option key={f.id} value={f.id}>
                    {f.name}
                  </option>
                ))}
              </select>
            </div>
            <div className="sm:col-span-4">
              <label className="block text-xs font-medium mb-1">
                Score: <strong>{relScore}</strong> ({deriveRelationshipStatus(relScore)})
              </label>
              <input
                type="range"
                min={-100}
                max={100}
                aria-label="Relationship score"
                value={relScore}
                onChange={(e) => setRelScore(Number(e.target.value))}
                className="w-full"
              />
            </div>
            <div className="sm:col-span-2">
              <button
                type="button"
                onClick={addOrUpdateRelationship}
                className="w-full px-3 py-1.5 rounded-lg text-sm font-semibold bg-indigo-600 hover:bg-indigo-500 text-white"
              >
                Set Stance
              </button>
            </div>
          </div>
        )}

        {factions.length < 2 ? (
          <div className="text-xs text-slate-500 dark:text-slate-400 italic">
            Add at least two factions to configure diplomatic relationships.
          </div>
        ) : relationships.length === 0 ? (
          <div className="text-xs text-slate-500 dark:text-slate-400 italic">
            No explicit diplomatic relationships configured yet.
          </div>
        ) : (
          <div className="divide-y divide-slate-200 dark:divide-slate-800">
            {relationships.map((r, i) => (
              <div key={`${r.source_faction_id}->${r.target_faction_id}`} className="py-2 flex items-center justify-between text-sm">
                <div className="flex items-center gap-2">
                  <span className="font-medium">{r.source_faction_id}</span>
                  <span className="text-slate-400">&rarr;</span>
                  <span className="font-medium">{r.target_faction_id}</span>
                  <span
                    className={`text-xs px-2 py-0.5 rounded-full font-semibold ${
                      r.status === 'cooperative'
                        ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300'
                        : r.status === 'hostile'
                        ? 'bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-300'
                        : 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300'
                    }`}
                  >
                    {r.status} ({r.score > 0 ? `+${r.score}` : r.score})
                  </span>
                </div>
                {!readOnly && (
                  <button
                    type="button"
                    aria-label="Delete relationship"
                    onClick={() => removeRelationship(i)}
                    className="p-1 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40 rounded"
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {onSave && !readOnly && (
        <div className="flex justify-end">
          <button
            type="button"
            disabled={saving}
            onClick={() => void onSave()}
            data-testid="save-factions-btn"
            className="inline-flex items-center gap-2 px-5 py-2.5 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50 shadow-sm"
          >
            <Shield className="w-4 h-4" />
            {saving ? 'Saving Configuration...' : 'Save Universe Entity Configuration'}
          </button>
        </div>
      )}
    </div>
  );
}

function NumberField({
  label,
  value,
  min,
  max,
  disabled,
  onChange,
}: {
  label: string;
  value: number;
  min?: number;
  max?: number;
  disabled?: boolean;
  onChange: (next: number) => void;
}) {
  return (
    <div>
      <label className="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">{label}</label>
      <input
        type="number"
        aria-label={label}
        min={min}
        max={max}
        disabled={disabled}
        value={value}
        onChange={(e) => onChange(Math.trunc(Number(e.target.value) || 0))}
        className="w-full px-2.5 py-1.5 rounded-md text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900"
      />
    </div>
  );
}
