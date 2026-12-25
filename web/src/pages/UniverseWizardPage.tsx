import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { api, ApiError } from '../api/client';
import { FactionListEditor } from '../components/FactionListEditor';
import { defaultConfig, type SimulationConfig } from '../api/types';

const steps = ['Basics', 'Factions', 'Rules', 'Review'] as const;

export function UniverseWizardPage() {
  const navigate = useNavigate();
  const [step, setStep] = useState(0);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [seed, setSeed] = useState(() => Math.floor(Math.random() * 1_000_000));
  const [config, setConfig] = useState<SimulationConfig>(defaultConfig(seed));
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  type NumericRuleKey = Exclude<keyof SimulationConfig['rules'], 'conditional_rules'>;
  const ruleFields = useMemo(
    () =>
      [
        ['food_production_per_population', 'Food production / population'],
        ['food_consumption_per_population', 'Food consumption / population'],
        ['energy_production_per_population', 'Energy production / population'],
        ['energy_consumption_per_population', 'Energy consumption / population'],
        ['materials_production_divisor', 'Materials divisor'],
        ['population_growth_basis_points', 'Growth (basis points)'],
        ['population_decline_basis_points', 'Decline (basis points)'],
        ['shortage_stability_penalty', 'Shortage stability penalty'],
        ['stability_recovery', 'Stability recovery'],
        ['technology_growth_basis_points', 'Technology growth (bp)'],
      ] as Array<[NumericRuleKey, string]>,
    [],
  );

  const submit = async () => {
    setError('');
    if (!name.trim()) {
      setError('A universe name is required.');
      setStep(0);
      return;
    }
    const ids = config.factions.map((f) => f.id);
    if (new Set(ids).size !== ids.length || ids.some((id) => !id)) {
      setError('Faction identifiers must be non-empty and unique.');
      setStep(1);
      return;
    }
    setBusy(true);
    try {
      const res = await api.createUniverse({ name: name.trim(), description, seed, config });
      navigate(`/universes/${res.universe.id}`, { replace: true });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Failed to create universe');
      setBusy(false);
    }
  };

  return (
    <div className="mx-auto flex max-w-4xl flex-col gap-5">
      <div>
        <h1 className="text-xl font-semibold text-slate-900 dark:text-white">Create universe</h1>
        <p className="text-sm text-slate-500 dark:text-slate-400">Define the world, its starting entities and its physical laws.</p>
      </div>

      <ol className="flex flex-wrap gap-2 text-xs">
        {steps.map((label, index) => (
          <li
            key={label}
            className={`rounded-full px-3 py-1 ${
              index === step
                ? 'bg-accent-600 text-white'
                : index < step
                  ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300'
                  : 'bg-slate-100 text-slate-500 dark:bg-ink-800 dark:text-slate-400'
            }`}
          >
            {index + 1}. {label}
          </li>
        ))}
      </ol>

      <div className="card flex flex-col gap-4">
        {step === 0 ? (
          <>
            <div>
              <label className="label" htmlFor="u-name">Name</label>
              <input id="u-name" className="input" value={name} onChange={(e) => setName(e.target.value)} maxLength={200} />
            </div>
            <div>
              <label className="label" htmlFor="u-desc">Description</label>
              <textarea id="u-desc" className="input min-h-[90px]" value={description} onChange={(e) => setDescription(e.target.value)} maxLength={5000} />
            </div>
            <div>
              <label className="label" htmlFor="u-seed">Simulation seed</label>
              <input
                id="u-seed"
                type="number"
                className="input font-mono"
                value={seed}
                onChange={(e) => {
                  const v = Number(e.target.value);
                  setSeed(v);
                  setConfig((c) => ({ ...c, seed: v }));
                }}
              />
              <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">The same seed, state and rules always reproduce the same history.</p>
            </div>
          </>
        ) : null}

        {step === 1 ? (
          <FactionListEditor factions={config.factions} onChange={(factions) => setConfig((c) => ({ ...c, factions }))} />
        ) : null}

        {step === 2 ? (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {ruleFields.map(([key, label]) => (
              <div key={key}>
                <label className="label">{label}</label>
                <input
                  type="number"
                  aria-label={label}
                  className="input font-mono"
                  value={config.rules[key]}
                  min={0}
                  onChange={(e) =>
                    setConfig((c) => ({
                      ...c,
                      rules: { ...c.rules, [key]: Number.isFinite(Number(e.target.value)) ? Number(e.target.value) : 0 },
                    }))
                  }
                />
              </div>
            ))}
            <div>
              <label className="label">Maximum ticks per job</label>
              <input
                type="number"
                aria-label="Maximum ticks per job"
                className="input font-mono"
                value={config.settings.max_ticks_per_job}
                min={1}
                max={1000}
                onChange={(e) =>
                  setConfig((c) => ({
                    ...c,
                    settings: { max_ticks_per_job: Math.max(1, Math.min(1000, Number(e.target.value) || 1)) },
                  }))
                }
              />
            </div>
          </div>
        ) : null}

        {step === 3 ? (
          <dl className="grid grid-cols-1 gap-2 text-sm sm:grid-cols-2">
            <div><dt className="label">Name</dt><dd>{name || '—'}</dd></div>
            <div><dt className="label">Seed</dt><dd className="font-mono">{seed}</dd></div>
            <div><dt className="label">Factions</dt><dd>{config.factions.length}</dd></div>
            <div><dt className="label">Rules</dt><dd>{ruleFields.length} configurable fields</dd></div>
          </dl>
        ) : null}

        {error ? <p className="text-sm text-rose-600 dark:text-rose-400" role="alert">{error}</p> : null}

        <div className="flex items-center justify-between border-t border-slate-200 pt-4 dark:border-ink-800">
          <button className="btn-secondary" disabled={step === 0 || busy} onClick={() => setStep((s) => Math.max(0, s - 1))}>
            Back
          </button>
          {step < steps.length - 1 ? (
            <button className="btn-primary" onClick={() => setStep((s) => Math.min(steps.length - 1, s + 1))}>Next</button>
          ) : (
            <button className="btn-primary" onClick={() => void submit()} disabled={busy}>
              {busy ? 'Creating…' : 'Create universe'}
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
