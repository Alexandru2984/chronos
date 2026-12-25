import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeft, ArrowRight, Check, Sparkles } from 'lucide-react';
import { api, ApiError } from '../api/client';
import {
  DEFAULT_RULE_CONFIG,
  type FactionInput,
  type RelationshipInput,
  type RuleConfig,
} from '../types/chronos';
import { FactionEditorPanel } from '../components/FactionEditorPanel';
import { RuleConfigEditor } from '../components/RuleConfigEditor';

const STARTER_PRESET: {
  name: string;
  description: string;
  seed: number;
  factions: FactionInput[];
  relationships: RelationshipInput[];
} = {
  name: 'Helios Triumvirate',
  description:
    'Three starfaring civilizations sharing a resource-bounded system—ideal for branching cooperative, isolationist, and scarcity futures.',
  seed: 2026042,
  factions: [
    {
      key: 'aurelia-accord',
      name: 'Aurelia Accord',
      description: 'Agrarian-diplomatic federation with high stability',
      population: 180,
      food: 240,
      energy: 180,
      materials: 120,
      technology: 25,
      stability: 640,
      production_modifiers: { food_bps: 500, energy_bps: 0, materials_bps: 0 },
      consumption_modifiers: { food_bps: 0, energy_bps: 0 },
    },
    {
      key: 'vesper-directorate',
      name: 'Vesper Directorate',
      description: 'High-tech industrial technocracy with heavy energy needs',
      population: 140,
      food: 150,
      energy: 260,
      materials: 220,
      technology: 65,
      stability: 520,
      production_modifiers: { food_bps: 0, energy_bps: 500, materials_bps: 1000 },
      consumption_modifiers: { food_bps: 0, energy_bps: 0 },
    },
    {
      key: 'kestrel-marches',
      name: 'Kestrel Marches',
      description: 'Frontier coalition balancing rapid population growth and scarce reserves',
      population: 110,
      food: 110,
      energy: 110,
      materials: 100,
      technology: 15,
      stability: 460,
      production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      consumption_modifiers: { food_bps: 0, energy_bps: 0 },
    },
  ],
  relationships: [
    { source_faction_key: 'aurelia-accord', target_faction_key: 'vesper-directorate', score: 35, status: 'cooperative' },
    { source_faction_key: 'vesper-directorate', target_faction_key: 'kestrel-marches', score: -25, status: 'tense' },
    { source_faction_key: 'aurelia-accord', target_faction_key: 'kestrel-marches', score: 15, status: 'neutral' },
  ],
};

export function UniverseWizardPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(42);
  const [rootTimelineName, setRootTimelineName] = useState('Prime Timeline');
  const [factions, setFactions] = useState<FactionInput[]>([
    {
      key: 'alpha',
      name: 'Alpha Civilization',
      description: 'Founding civilization',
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
  const [relationships, setRelationships] = useState<RelationshipInput[]>([]);
  const [config, setConfig] = useState<RuleConfig>({ ...DEFAULT_RULE_CONFIG });
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const loadStarter = () => {
    setName(STARTER_PRESET.name);
    setDescription(STARTER_PRESET.description);
    setSeed(STARTER_PRESET.seed);
    setFactions(STARTER_PRESET.factions.map((f) => ({ ...f })));
    setRelationships(STARTER_PRESET.relationships.map((r) => ({ ...r })));
  };

  const handleCreate = async () => {
    setError('');
    if (!name.trim()) {
      setError('Universe name is required.');
      setStep(1);
      return;
    }
    setBusy(true);
    try {
      const res = await api.createUniverse({
        name: name.trim(),
        description: description.trim(),
        seed,
        root_timeline_name: rootTimelineName.trim() || 'Prime Timeline',
        initial_config: config,
        factions,
        relationships,
      });
      navigate(`/universes/${res.universe.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to create universe');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="max-w-4xl mx-auto space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold text-slate-900 dark:text-white">
            Create New Universe
          </h1>
          <p className="text-sm text-slate-600 dark:text-slate-400">
            Configure deterministic initial conditions, civilizations, and simulation laws.
          </p>
        </div>
        <button
          type="button"
          onClick={loadStarter}
          className="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-semibold border border-cosmos-500/40 bg-cosmos-500/10 text-cosmos-600 dark:text-cosmos-300 hover:bg-cosmos-500/20"
        >
          <Sparkles className="w-4 h-4" />
          Load Three-Civilization Template
        </button>
      </div>

      {/* Stepper */}
      <ol className="grid grid-cols-3 gap-3">
        {[
          { num: 1, title: '1. Identity & Seed' },
          { num: 2, title: '2. Factions & Diplomacy' },
          { num: 3, title: '3. Laws & Launch' },
        ].map((s) => (
          <li key={s.num}>
            <button
              type="button"
              onClick={() => setStep(s.num as 1 | 2 | 3)}
              className={`w-full text-left px-4 py-3 rounded-xl border text-sm font-semibold transition ${
                step === s.num
                  ? 'border-cosmos-500 bg-cosmos-500/15 text-cosmos-700 dark:text-cosmos-200'
                  : 'border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-400'
              }`}
            >
              {s.title}
            </button>
          </li>
        ))}
      </ol>

      {error && (
        <div
          role="alert"
          className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-700 dark:text-rose-300"
        >
          {error}
        </div>
      )}

      <div className="rounded-2xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-sm">
        {step === 1 && (
          <div className="space-y-4">
            <label className="block space-y-1.5">
              <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
                Universe Name *
              </span>
              <input
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="e.g. Orion Frontier"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3.5 py-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-cosmos-500"
              />
            </label>

            <label className="block space-y-1.5">
              <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
                Description
              </span>
              <textarea
                rows={3}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
                placeholder="Describe the setting, initial balance of power, or historical hypothesis…"
                className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3.5 py-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-cosmos-500"
              />
            </label>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
              <label className="block space-y-1.5">
                <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
                  Deterministic Seed (64-bit integer)
                </span>
                <input
                  type="number"
                  value={seed}
                  onChange={(e) => setSeed(parseInt(e.target.value, 10) || 0)}
                  className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3.5 py-2.5 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-cosmos-500"
                />
              </label>

              <label className="block space-y-1.5">
                <span className="text-sm font-medium text-slate-700 dark:text-slate-200">
                  Root Timeline Name
                </span>
                <input
                  type="text"
                  value={rootTimelineName}
                  onChange={(e) => setRootTimelineName(e.target.value)}
                  className="w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3.5 py-2.5 text-sm focus:outline-none focus:ring-2 focus:ring-cosmos-500"
                />
              </label>
            </div>
          </div>
        )}

        {step === 2 && (
          <FactionEditorPanel
            factions={factions}
            relationships={relationships}
            onChangeFactions={setFactions}
            onChangeRelationships={setRelationships}
          />
        )}

        {step === 3 && <RuleConfigEditor value={config} onChange={setConfig} />}

        <div className="mt-8 pt-4 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between">
          <button
            type="button"
            disabled={step === 1}
            onClick={() => setStep((s) => (s > 1 ? ((s - 1) as 1 | 2 | 3) : s))}
            className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700 disabled:opacity-40"
          >
            <ArrowLeft className="w-4 h-4" />
            Back
          </button>

          {step < 3 ? (
            <button
              type="button"
              onClick={() => setStep((s) => ((s + 1) as 1 | 2 | 3))}
              className="inline-flex items-center gap-1.5 px-5 py-2 rounded-lg text-sm font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white"
            >
              Continue
              <ArrowRight className="w-4 h-4" />
            </button>
          ) : (
            <button
              type="button"
              disabled={busy}
              onClick={handleCreate}
              className="inline-flex items-center gap-2 px-5 py-2 rounded-lg text-sm font-semibold bg-emerald-600 hover:bg-emerald-700 text-white disabled:opacity-60"
            >
              <Check className="w-4 h-4" />
              {busy ? 'Creating Universe…' : 'Create Universe'}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
