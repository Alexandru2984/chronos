import React, { useEffect, useState } from 'react';
import { GitBranch, X } from 'lucide-react';
import type { RuleSet, Timeline } from '../types/models';

interface ForkTimelineModalProps {
  open: boolean;
  parentTimeline: Timeline | null;
  defaultForkTick?: number;
  onClose: () => void;
  onSubmit: (input: {
    name: string;
    description: string;
    fork_tick: number;
    rules_override?: RuleSet;
  }) => Promise<void>;
}

type PresetProfile = 'inherit' | 'cooperative' | 'isolationist' | 'scarcity';

export function ForkTimelineModal({
  open,
  parentTimeline,
  defaultForkTick,
  onClose,
  onSubmit,
}: ForkTimelineModalProps) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [forkTick, setForkTick] = useState(0);
  const [preset, setPreset] = useState<PresetProfile>('inherit');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (open && parentTimeline) {
      setForkTick(defaultForkTick !== undefined ? defaultForkTick : parentTimeline.current_tick);
      setName('');
      setDescription('');
      setPreset('inherit');
      setError('');
    }
  }, [open, parentTimeline, defaultForkTick]);

  if (!open || !parentTimeline) return null;

  const buildRulesOverride = (): RuleSet | undefined => {
    if (preset === 'inherit') return undefined;
    const base = { ...parentTimeline.rules.base_rules };
    if (preset === 'cooperative') {
      base.food_production_bps = Math.round(base.food_production_bps * 1.25);
      base.population_growth_bps = base.population_growth_bps + 80;
      base.normal_stability_recovery = base.normal_stability_recovery + 5;
      base.tech_production_modifier_bps = 15;
    } else if (preset === 'isolationist') {
      base.materials_production_bps = Math.round(base.materials_production_bps * 1.5);
      base.population_growth_bps = Math.max(20, Math.round(base.population_growth_bps * 0.6));
      base.normal_stability_recovery = base.normal_stability_recovery + 2;
    } else if (preset === 'scarcity') {
      base.food_production_bps = Math.max(2000, Math.round(base.food_production_bps * 0.4));
      base.energy_production_bps = Math.max(2000, Math.round(base.energy_production_bps * 0.5));
      base.shortage_stability_penalty = base.shortage_stability_penalty + 10;
    }
    return {
      base_rules: base,
      conditional_rules: [...parentTimeline.rules.conditional_rules],
    };
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    const trimmed = name.trim();
    if (!trimmed) {
      setError('Branch name is required.');
      return;
    }
    if (forkTick < 0 || forkTick > parentTimeline.current_tick) {
      setError(`Fork tick must be between 0 and ${parentTimeline.current_tick}.`);
      return;
    }
    setBusy(true);
    try {
      await onSubmit({
        name: trimmed,
        description: description.trim(),
        fork_tick: Math.trunc(forkTick),
        rules_override: buildRulesOverride(),
      });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to branch timeline');
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-slate-950/70 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-labelledby="fork-modal-title"
    >
      <div className="w-full max-w-lg rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-6 shadow-2xl">
        <div className="flex items-center justify-between mb-4">
          <h2 id="fork-modal-title" className="text-lg font-bold flex items-center gap-2">
            <GitBranch className="w-5 h-5 text-sky-500" />
            Branch Alternative Timeline
          </h2>
          <button
            type="button"
            aria-label="Close modal"
            onClick={onClose}
            className="p-1.5 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X className="w-4 h-4" />
          </button>
        </div>

        <p className="text-xs text-slate-500 dark:text-slate-400 mb-4">
          Forking from <strong>{parentTimeline.name}</strong> (committed ticks: 0..{parentTimeline.current_tick}).
          The child inherits the exact SHA-256 snapshot state at the chosen fork tick without ever mutating its parent.
        </p>

        {error && (
          <div className="mb-4 p-3 rounded-lg text-sm bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
            {error}
          </div>
        )}

        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
          <div>
            <label htmlFor="fork-timeline-name" className="block text-xs font-semibold mb-1">
              Alternative Timeline Name
            </label>
            <input
              id="fork-timeline-name"
              type="text"
              required
              placeholder="e.g. Cooperative Future or Resource Scarcity Branch"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
          </div>

          <div>
            <label htmlFor="fork-tick-number" className="block text-xs font-semibold mb-1">
              Historical Fork Tick (0 .. {parentTimeline.current_tick})
            </label>
            <div className="flex items-center gap-3">
              <input
                type="range"
                aria-label="Fork tick slider"
                min={0}
                max={parentTimeline.current_tick}
                value={forkTick}
                onChange={(e) => setForkTick(Number(e.target.value))}
                className="flex-1"
              />
              <input
                id="fork-tick-number"
                type="number"
                min={0}
                max={parentTimeline.current_tick}
                aria-label="Fork tick"
                value={forkTick}
                onChange={(e) => setForkTick(Number(e.target.value) || 0)}
                className="w-24 px-2.5 py-1.5 rounded-lg text-sm font-mono border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
              />
            </div>
          </div>

          <div>
            <label htmlFor="fork-law-profile" className="block text-xs font-semibold mb-1">
              Divergence Law Profile
            </label>
            <select
              id="fork-law-profile"
              value={preset}
              onChange={(e) => setPreset(e.target.value as PresetProfile)}
              className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            >
              <option value="inherit">Inherit Parent Rules Unchanged (configure custom rules/events later)</option>
              <option value="cooperative">Cooperative Future (+25% Food Prod, +0.8% Growth, Tech Synergy)</option>
              <option value="isolationist">Isolationist Future (+50% Materials, Slower Growth, Autarky)</option>
              <option value="scarcity">Resource Scarcity Crisis (-60% Food Prod, -50% Energy Prod)</option>
            </select>
          </div>

          <div>
            <label htmlFor="fork-description" className="block text-xs font-semibold mb-1">
              Description (Optional)
            </label>
            <textarea
              id="fork-description"
              rows={2}
              placeholder="Describe what diverges in this timeline..."
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full px-3 py-2 rounded-lg text-sm border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
          </div>

          <div className="flex justify-end gap-2.5 pt-2">
            <button
              type="button"
              disabled={busy}
              onClick={onClose}
              className="px-4 py-2 rounded-lg text-sm font-medium border border-slate-300 dark:border-slate-700 hover:bg-slate-100 dark:hover:bg-slate-800"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={busy}
              data-testid="submit-fork-btn"
              className="px-4 py-2 rounded-lg text-sm font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50"
            >
              {busy ? 'Branching...' : `Create Branch @ Tick #${forkTick}`}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
