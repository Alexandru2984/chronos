import React, { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeft, ArrowRight, Check, Plus, Sparkles, Trash2 } from 'lucide-react';
import { api, APIClientError } from '../api/client';
import {
  DEFAULT_SIM_CONFIG,
  type Faction,
  type Relationship,
  type SimConfig,
} from '../types/chronos';
import { Button, Card, ErrorBanner, InputField } from '../components/ui';

function makeStarterFaction(key: string, name: string, pop = 100): Faction {
  return {
    stable_key: key,
    name,
    description: '',
    population: pop,
    food: 100,
    energy: 100,
    materials: 100,
    technology: 10,
    stability: 500,
    production_modifiers: { food_bp: 10000, energy_bp: 10000, materials_bp: 10000 },
    consumption_modifiers: { food_bp: 10000, energy_bp: 10000 },
  };
}

export function CreateUniversePage() {
  const navigate = useNavigate();
  const [step, setStep] = useState(1);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(42);
  const [config, setConfig] = useState<SimConfig>({ ...DEFAULT_SIM_CONFIG });
  const [factions, setFactions] = useState<Faction[]>([makeStarterFaction('solaris', 'Solaris Republic', 100)]);
  const [relationships, setRelationships] = useState<Relationship[]>([]);
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const loadThreeCivPreset = () => {
    setName(name || 'Tri-System Nexus');
    setDescription(
      description || 'Three civilizations sharing a contested sector with distinct resource profiles.',
    );
    setFactions([
      {
        ...makeStarterFaction('solaris', 'Solaris Republic', 120),
        description: 'Agrarian republic with fertile orbital habitats.',
        food: 220,
        energy: 140,
        technology: 25,
        stability: 620,
      },
      {
        ...makeStarterFaction('aegis', 'Aegis Technocracy', 95),
        description: 'High-tech industrial enclave.',
        food: 110,
        energy: 240,
        materials: 200,
        technology: 80,
        stability: 550,
      },
      {
        ...makeStarterFaction('vesper', 'Vesper Coalition', 140),
        description: 'Populous frontier federation.',
        food: 150,
        energy: 130,
        materials: 120,
        technology: 15,
        stability: 470,
      },
    ]);
    setRelationships([
      { source_faction_key: 'solaris', target_faction_key: 'aegis', score: 35, status: 'cooperative' },
      { source_faction_key: 'solaris', target_faction_key: 'vesper', score: 10, status: 'neutral' },
      { source_faction_key: 'aegis', target_faction_key: 'vesper', score: -25, status: 'tense' },
    ]);
  };

  const addFaction = () => {
    const idx = factions.length + 1;
    setFactions([...factions, makeStarterFaction(`faction_${idx}`, `Faction ${idx}`, 100)]);
  };

  const updateFaction = (idx: number, patch: Partial<Faction>) => {
    setFactions(factions.map((f, i) => (i === idx ? { ...f, ...patch } : f)));
  };

  const addRelationship = () => {
    if (factions.length < 2) return;
    setRelationships([
      ...relationships,
      {
        source_faction_key: factions[0].stable_key,
        target_faction_key: factions[1].stable_key,
        score: 0,
        status: 'neutral',
      },
    ]);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!name.trim()) {
      setError('Universe name is required');
      setStep(1);
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.createUniverse({
        name: name.trim(),
        description: description.trim(),
        seed,
        initial_config: config,
        factions,
        relationships,
      });
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof APIClientError ? err.message : 'Failed to create universe');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Universe Creation Wizard</h1>
          <p className="text-sm text-slate-600 dark:text-slate-400">
            Configure initial laws, seed, civilizations, and diplomatic relationships.
          </p>
        </div>
        <Button type="button" variant="secondary" size="sm" onClick={loadThreeCivPreset}>
          <Sparkles className="h-4 w-4 text-cyan-500" /> Load 3-Civilization Preset
        </Button>
      </div>

      {/* Stepper */}
      <div className="grid grid-cols-3 gap-2">
        {[
          { num: 1, label: '1. Metadata & Seed' },
          { num: 2, label: '2. Simulation Laws' },
          { num: 3, label: '3. Factions & Diplomacy' },
        ].map((s) => (
          <button
            key={s.num}
            type="button"
            onClick={() => setStep(s.num)}
            className={`rounded-lg border px-3 py-2 text-xs sm:text-sm font-medium text-left transition-colors ${
              step === s.num
                ? 'border-cyan-500 bg-cyan-500/10 text-cyan-700 dark:text-cyan-300'
                : 'border-slate-200 bg-white text-slate-600 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400'
            }`}
          >
            {s.label}
          </button>
        ))}
      </div>

      <ErrorBanner message={error} onDismiss={() => setError('')} />

      <form onSubmit={handleSubmit}>
        {step === 1 && (
          <Card className="p-6 space-y-4">
            <InputField
              label="Universe Name"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="e.g., Solaris Sector"
            />
            <div className="space-y-1">
              <label htmlFor="univ-desc" className="block text-xs font-medium text-slate-700 dark:text-slate-300">
                Description
              </label>
              <textarea
                id="univ-desc"
                rows={3}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Describe the premise and boundary conditions of this universe..."
                className="w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
              />
            </div>
            <InputField
              label="Deterministic Simulation Seed"
              type="number"
              required
              value={seed}
              onChange={(e) => setSeed(Number(e.target.value) || 1)}
            />
            <div className="flex justify-end pt-2">
              <Button type="button" onClick={() => setStep(2)}>
                Next: Simulation Laws <ArrowRight className="h-4 w-4" />
              </Button>
            </div>
          </Card>
        )}

        {step === 2 && (
          <Card className="p-6 space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <InputField
                label="Food Production / Pop"
                type="number"
                min={0}
                value={config.food_prod_per_pop}
                onChange={(e) => setConfig({ ...config, food_prod_per_pop: Number(e.target.value) })}
              />
              <InputField
                label="Food Consumption / Pop"
                type="number"
                min={0}
                value={config.food_cons_per_pop}
                onChange={(e) => setConfig({ ...config, food_cons_per_pop: Number(e.target.value) })}
              />
              <InputField
                label="Energy Production / Pop"
                type="number"
                min={0}
                value={config.energy_prod_per_pop}
                onChange={(e) => setConfig({ ...config, energy_prod_per_pop: Number(e.target.value) })}
              />
              <InputField
                label="Energy Consumption / Pop"
                type="number"
                min={0}
                value={config.energy_cons_per_pop}
                onChange={(e) => setConfig({ ...config, energy_cons_per_pop: Number(e.target.value) })}
              />
              <InputField
                label="Materials Prod (BP, 1000 = 0.1/pop)"
                type="number"
                min={0}
                value={config.materials_prod_bp}
                onChange={(e) => setConfig({ ...config, materials_prod_bp: Number(e.target.value) })}
              />
              <InputField
                label="Population Growth (Basis Points)"
                type="number"
                min={0}
                value={config.pop_growth_bp}
                onChange={(e) => setConfig({ ...config, pop_growth_bp: Number(e.target.value) })}
              />
              <InputField
                label="Shortage Decline (Basis Points)"
                type="number"
                min={0}
                value={config.pop_decline_bp}
                onChange={(e) => setConfig({ ...config, pop_decline_bp: Number(e.target.value) })}
              />
              <InputField
                label="Shortage Stability Penalty"
                type="number"
                min={0}
                max={1000}
                value={config.shortage_stability_penalty}
                onChange={(e) => setConfig({ ...config, shortage_stability_penalty: Number(e.target.value) })}
              />
              <InputField
                label="Normal Stability Recovery"
                type="number"
                min={0}
                max={1000}
                value={config.normal_stability_recovery}
                onChange={(e) => setConfig({ ...config, normal_stability_recovery: Number(e.target.value) })}
              />
              <InputField
                label="Tech Modifier (BP per Tech Level)"
                type="number"
                min={0}
                value={config.tech_modifier_bp}
                onChange={(e) => setConfig({ ...config, tech_modifier_bp: Number(e.target.value) })}
              />
            </div>
            <div className="flex justify-between pt-2">
              <Button type="button" variant="secondary" onClick={() => setStep(1)}>
                <ArrowLeft className="h-4 w-4" /> Back
              </Button>
              <Button type="button" onClick={() => setStep(3)}>
                Next: Factions & Diplomacy <ArrowRight className="h-4 w-4" />
              </Button>
            </div>
          </Card>
        )}

        {step === 3 && (
          <div className="space-y-4">
            <Card className="p-6 space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-lg font-semibold">Initial Factions ({factions.length})</h2>
                <Button type="button" size="sm" variant="secondary" onClick={addFaction}>
                  <Plus className="h-4 w-4" /> Add Faction
                </Button>
              </div>
              <div className="space-y-4">
                {factions.map((f, idx) => (
                  <div
                    key={idx}
                    className="rounded-lg border border-slate-200 p-4 space-y-3 dark:border-slate-800"
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="text-xs font-mono uppercase text-slate-500">Faction #{idx + 1}</span>
                      {factions.length > 1 && (
                        <button
                          type="button"
                          onClick={() => setFactions(factions.filter((_, i) => i !== idx))}
                          className="text-rose-500 hover:underline text-xs inline-flex items-center gap-1"
                        >
                          <Trash2 className="h-3.5 w-3.5" /> Remove
                        </button>
                      )}
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <InputField
                        label="Stable Identifier"
                        required
                        value={f.stable_key}
                        onChange={(e) => updateFaction(idx, { stable_key: e.target.value })}
                      />
                      <InputField
                        label="Faction Name"
                        required
                        value={f.name}
                        onChange={(e) => updateFaction(idx, { name: e.target.value })}
                      />
                    </div>
                    <div className="grid gap-3 grid-cols-2 sm:grid-cols-3 lg:grid-cols-6">
                      <InputField
                        label="Population"
                        type="number"
                        min={0}
                        value={f.population}
                        onChange={(e) => updateFaction(idx, { population: Number(e.target.value) })}
                      />
                      <InputField
                        label="Food"
                        type="number"
                        min={0}
                        value={f.food}
                        onChange={(e) => updateFaction(idx, { food: Number(e.target.value) })}
                      />
                      <InputField
                        label="Energy"
                        type="number"
                        min={0}
                        value={f.energy}
                        onChange={(e) => updateFaction(idx, { energy: Number(e.target.value) })}
                      />
                      <InputField
                        label="Materials"
                        type="number"
                        min={0}
                        value={f.materials}
                        onChange={(e) => updateFaction(idx, { materials: Number(e.target.value) })}
                      />
                      <InputField
                        label="Tech (0-1000)"
                        type="number"
                        min={0}
                        max={1000}
                        value={f.technology}
                        onChange={(e) => updateFaction(idx, { technology: Number(e.target.value) })}
                      />
                      <InputField
                        label="Stability (0-1000)"
                        type="number"
                        min={0}
                        max={1000}
                        value={f.stability}
                        onChange={(e) => updateFaction(idx, { stability: Number(e.target.value) })}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </Card>

            <Card className="p-6 space-y-4">
              <div className="flex items-center justify-between">
                <h2 className="text-lg font-semibold">Diplomatic Relationships ({relationships.length})</h2>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  disabled={factions.length < 2}
                  onClick={addRelationship}
                >
                  <Plus className="h-4 w-4" /> Add Relationship
                </Button>
              </div>
              {relationships.map((rel, idx) => (
                <div key={idx} className="grid gap-3 sm:grid-cols-4 items-end">
                  <div className="space-y-1">
                    <label className="block text-xs font-medium">Source Faction</label>
                    <select
                      value={rel.source_faction_key}
                      onChange={(e) =>
                        setRelationships(
                          relationships.map((r, i) => (i === idx ? { ...r, source_faction_key: e.target.value } : r)),
                        )
                      }
                      className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
                    >
                      {factions.map((f) => (
                        <option key={f.stable_key} value={f.stable_key}>
                          {f.name}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="space-y-1">
                    <label className="block text-xs font-medium">Target Faction</label>
                    <select
                      value={rel.target_faction_key}
                      onChange={(e) =>
                        setRelationships(
                          relationships.map((r, i) => (i === idx ? { ...r, target_faction_key: e.target.value } : r)),
                        )
                      }
                      className="w-full rounded-lg border border-slate-300 bg-white px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-950"
                    >
                      {factions.map((f) => (
                        <option key={f.stable_key} value={f.stable_key}>
                          {f.name}
                        </option>
                      ))}
                    </select>
                  </div>
                  <InputField
                    label="Score (-100..100)"
                    type="number"
                    min={-100}
                    max={100}
                    value={rel.score}
                    onChange={(e) =>
                      setRelationships(
                        relationships.map((r, i) => (i === idx ? { ...r, score: Number(e.target.value) } : r)),
                      )
                    }
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => setRelationships(relationships.filter((_, i) => i !== idx))}
                  >
                    <Trash2 className="h-4 w-4 text-rose-500" /> Remove
                  </Button>
                </div>
              ))}
            </Card>

            <div className="flex justify-between">
              <Button type="button" variant="secondary" onClick={() => setStep(2)}>
                <ArrowLeft className="h-4 w-4" /> Back
              </Button>
              <Button type="submit" disabled={submitting}>
                <Check className="h-4 w-4" /> {submitting ? 'Creating Universe...' : 'Create Universe'}
              </Button>
            </div>
          </div>
        )}
      </form>
    </div>
  );
}
