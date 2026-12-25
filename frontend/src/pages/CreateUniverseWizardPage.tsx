import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowLeft, ArrowRight, Check, Sparkles } from 'lucide-react';
import { api } from '../api/client';
import { FactionEditorPanel } from '../components/FactionEditorPanel';
import { RuleEditorPanel } from '../components/RuleEditorPanel';
import {
  DEFAULT_RULE_SET,
  type FactionState,
  type RelationshipState,
  type RuleSet,
} from '../types/models';

type StarterTemplate = 'triad' | 'reference' | 'blank';

function getTemplateData(tpl: StarterTemplate): {
  factions: FactionState[];
  relationships: RelationshipState[];
} {
  if (tpl === 'reference') {
    return {
      factions: [
        {
          id: 'faction-alpha',
          name: 'Alpha Concord',
          description: 'Reference civilization with balanced initial stockpiles',
          population: 100,
          food: 100,
          energy: 100,
          materials: 100,
          technology: 10,
          stability: 500,
          production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
          consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
        },
      ],
      relationships: [],
    };
  }
  if (tpl === 'blank') {
    return {
      factions: [
        {
          id: 'civ-1',
          name: 'Origin Colony',
          description: '',
          population: 150,
          food: 200,
          energy: 200,
          materials: 100,
          technology: 20,
          stability: 600,
          production_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
          consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
        },
      ],
      relationships: [],
    };
  }
  return {
    factions: [
      {
        id: 'solaris',
        name: 'Solaris Republic',
        description: 'High-technology energy powerhouse with diplomatic ambitions',
        population: 220,
        food: 350,
        energy: 500,
        materials: 180,
        technology: 85,
        stability: 680,
        production_modifiers: { food_bps: 0, energy_bps: 2000, materials_bps: 0 },
        consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      },
      {
        id: 'verdan',
        name: 'Verdan Collective',
        description: 'Fertile agrarian federation with abundant food reserves',
        population: 300,
        food: 700,
        energy: 320,
        materials: 140,
        technology: 45,
        stability: 720,
        production_modifiers: { food_bps: 1500, energy_bps: 0, materials_bps: 0 },
        consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      },
      {
        id: 'kestrel',
        name: 'Kestrel Hegemony',
        description: 'Industrial mining bastion facing tight agricultural margins',
        population: 260,
        food: 240,
        energy: 260,
        materials: 520,
        technology: 60,
        stability: 540,
        production_modifiers: { food_bps: -1500, energy_bps: 0, materials_bps: 4000 },
        consumption_modifiers: { food_bps: 0, energy_bps: 0, materials_bps: 0 },
      },
    ],
    relationships: [
      { source_faction_id: 'solaris', target_faction_id: 'verdan', score: 65, status: 'cooperative' },
      { source_faction_id: 'verdan', target_faction_id: 'solaris', score: 65, status: 'cooperative' },
      { source_faction_id: 'kestrel', target_faction_id: 'solaris', score: -45, status: 'hostile' },
    ],
  };
}

export function CreateUniverseWizardPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState<1 | 2 | 3 | 4>(1);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState<number>(42);
  const [rootTimelineName, setRootTimelineName] = useState('Prime Timeline');
  const [template, setTemplate] = useState<StarterTemplate>('triad');

  const initialTpl = getTemplateData('triad');
  const [factions, setFactions] = useState<FactionState[]>(initialTpl.factions);
  const [relationships, setRelationships] = useState<RelationshipState[]>(initialTpl.relationships);
  const [rules, setRules] = useState<RuleSet>(() => structuredClone(DEFAULT_RULE_SET));

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const selectTemplate = (tpl: StarterTemplate) => {
    setTemplate(tpl);
    const data = getTemplateData(tpl);
    setFactions(data.factions);
    setRelationships(data.relationships);
  };

  const handleLaunch = async () => {
    setError('');
    if (!name.trim()) {
      setError('Universe name is required.');
      setStep(1);
      return;
    }
    setBusy(true);
    try {
      const created = await api.createUniverse({
        name: name.trim(),
        description: description.trim(),
        seed: Math.trunc(seed),
        root_timeline_name: rootTimelineName.trim() || 'Prime Timeline',
        initial_config: {
          factions,
          relationships,
          rules,
        },
      });
      navigate(`/universes/${created.universe.id}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create universe');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="max-w-5xl mx-auto space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold">Universe Creation Wizard</h1>
          <p className="text-sm text-slate-500 dark:text-slate-400">
            Step {step} of 4 — Configure metadata, civilizations, simulation laws, and launch root timeline at Tick #0.
          </p>
        </div>
        <button
          type="button"
          onClick={() => navigate('/')}
          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-300 dark:border-slate-700"
        >
          <ArrowLeft className="w-3.5 h-3.5" />
          Back to Dashboard
        </button>
      </div>

      {/* Stepper Indicator */}
      <div className="grid grid-cols-4 gap-2">
        {(
          [
            [1, '1. Identity & Seed'],
            [2, '2. Civilizations'],
            [3, '3. Simulation Laws'],
            [4, '4. Review & Launch'],
          ] as const
        ).map(([s, label]) => (
          <button
            key={s}
            type="button"
            onClick={() => setStep(s)}
            className={`py-2 px-3 rounded-lg text-xs font-semibold text-left border transition-colors ${
              step === s
                ? 'border-sky-500 bg-sky-50 text-sky-900 dark:bg-sky-950/60 dark:text-sky-200'
                : step > s
                ? 'border-emerald-500/40 bg-emerald-50/40 text-emerald-800 dark:bg-emerald-950/20 dark:text-emerald-300'
                : 'border-slate-200 dark:border-slate-800 text-slate-500'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {error && (
        <div className="p-3 rounded-lg text-sm bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
          {error}
        </div>
      )}

      {step === 1 && (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-sm space-y-5">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label htmlFor="univ-name" className="block text-xs font-semibold mb-1">
                Universe Name *
              </label>
              <input
                id="univ-name"
                type="text"
                required
                placeholder="e.g. Helion Sector Chronicles"
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              />
            </div>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label htmlFor="univ-seed" className="block text-xs font-semibold mb-1">
                  Deterministic Seed (int64)
                </label>
                <input
                  id="univ-seed"
                  type="number"
                  value={seed}
                  onChange={(e) => setSeed(Number(e.target.value) || 0)}
                  className="w-full px-3 py-2 rounded-lg text-sm font-mono border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
              </div>
              <div>
                <label htmlFor="root-tl-name" className="block text-xs font-semibold mb-1">
                  Root Timeline Name
                </label>
                <input
                  id="root-tl-name"
                  type="text"
                  value={rootTimelineName}
                  onChange={(e) => setRootTimelineName(e.target.value)}
                  className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
                />
              </div>
            </div>
          </div>

          <div>
            <label htmlFor="univ-desc" className="block text-xs font-semibold mb-1">
              Universe Description
            </label>
            <textarea
              id="univ-desc"
              rows={3}
              placeholder="Describe the historical premise, geopolitical tensions, and physical laws of this universe..."
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
          </div>

          <div>
            <label className="block text-xs font-semibold mb-2">Initial World Archetype (Fully Editable Next)</label>
            <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
              {(
                [
                  [
                    'triad',
                    'Three Civilizations Triad',
                    'Solaris, Verdan, and Kestrel with distinct resources, modifiers, and alliances.',
                  ],
                  [
                    'reference',
                    'Reference Single Civilization',
                    'Exact Section 8.3 baseline civilization (Pop 100, Food 100, Energy 100, Tech 10, Stability 500).',
                  ],
                  ['blank', 'Custom Blank World', 'Single customizable starting colony ready for expansion.'],
                ] as const
              ).map(([key, title, desc]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => selectTemplate(key)}
                  className={`p-4 rounded-xl border text-left transition-all ${
                    template === key
                      ? 'border-sky-500 ring-2 ring-sky-500/20 bg-sky-50/50 dark:bg-sky-950/30'
                      : 'border-slate-200 dark:border-slate-800 hover:border-slate-400'
                  }`}
                >
                  <div className="font-semibold text-sm flex items-center gap-1.5">
                    <Sparkles className="w-4 h-4 text-sky-500" />
                    {title}
                  </div>
                  <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">{desc}</p>
                </button>
              ))}
            </div>
          </div>
        </div>
      )}

      {step === 2 && (
        <FactionEditorPanel
          factions={factions}
          relationships={relationships}
          onChange={(nextF, nextR) => {
            setFactions(nextF);
            setRelationships(nextR);
          }}
        />
      )}

      {step === 3 && <RuleEditorPanel rules={rules} factions={factions} onChange={setRules} />}

      {step === 4 && (
        <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-sm space-y-4">
          <h2 className="text-lg font-bold">Review Universe Blueprint</h2>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4 text-sm">
            <div className="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-xs text-slate-500">Universe Name</div>
              <div className="font-bold mt-0.5">{name || '(Unnamed — required)'}</div>
            </div>
            <div className="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-xs text-slate-500">Simulation Seed &amp; Root Timeline</div>
              <div className="font-mono font-semibold mt-0.5">
                Seed #{seed} &bull; {rootTimelineName}
              </div>
            </div>
            <div className="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800">
              <div className="text-xs text-slate-500">Entities &amp; Laws</div>
              <div className="font-semibold mt-0.5">
                {factions.length} Factions &bull; {relationships.length} Stances &bull;{' '}
                {rules.conditional_rules.length} Conditional Rules
              </div>
            </div>
          </div>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            Launching creates the universe, persists all initial entities and laws in PostgreSQL, and commits the
            canonical SHA-256 Tick #0 snapshot on the root timeline.
          </p>
        </div>
      )}

      <div className="flex items-center justify-between pt-2">
        <button
          type="button"
          disabled={step === 1}
          onClick={() => setStep((s) => Math.max(1, s - 1) as 1 | 2 | 3 | 4)}
          className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700 disabled:opacity-40"
        >
          <ArrowLeft className="w-4 h-4" />
          Previous
        </button>

        {step < 4 ? (
          <button
            type="button"
            onClick={() => {
              if (step === 1 && !name.trim()) {
                setError('Please enter a universe name before continuing.');
                return;
              }
              setError('');
              setStep((s) => Math.min(4, s + 1) as 1 | 2 | 3 | 4);
            }}
            data-testid="wizard-next-btn"
            className="inline-flex items-center gap-1.5 px-5 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white"
          >
            Next Step
            <ArrowRight className="w-4 h-4" />
          </button>
        ) : (
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleLaunch()}
            data-testid="wizard-launch-btn"
            className="inline-flex items-center gap-2 px-6 py-2.5 rounded-lg text-sm font-semibold bg-emerald-600 hover:bg-emerald-500 text-white disabled:opacity-50 shadow"
          >
            <Check className="w-4 h-4" />
            {busy ? 'Initializing Universe...' : 'Launch Universe at Tick #0'}
          </button>
        )}
      </div>
    </div>
  );
}
