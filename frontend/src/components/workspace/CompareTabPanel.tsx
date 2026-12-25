import { useEffect, useState } from 'react';
import { GitCompare } from 'lucide-react';
import { api, ApiError } from '../../api/client';
import type { ComparisonResult, MetricDiff, Timeline } from '../../types/chronos';
import { formatInt, formatPercentDiff, formatSignedDiff } from '../../utils/format';
import { ComparisonCharts } from '../MetricsCharts';

function DiffCell({ diff }: { diff: MetricDiff }) {
  const positive = diff.absolute_diff > 0;
  const negative = diff.absolute_diff < 0;
  return (
    <td className="py-2 px-3 text-right font-mono text-xs">
      <div>{formatInt(diff.target)}</div>
      <div
        className={
          positive
            ? 'text-emerald-600 dark:text-emerald-400'
            : negative
            ? 'text-rose-600 dark:text-rose-400'
            : 'text-slate-500'
        }
      >
        {formatSignedDiff(diff.absolute_diff)} ({formatPercentDiff(diff.percent_diff)})
      </div>
    </td>
  );
}

export function CompareTabPanel({ timelines }: { timelines: Timeline[] }) {
  const [selectedIds, setSelectedIds] = useState<string[]>(() => timelines.slice(0, 2).map((t) => t.id));
  const [tickFilter, setTickFilter] = useState<string>('');
  const [result, setResult] = useState<ComparisonResult | null>(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setSelectedIds((prev) => {
      const valid = prev.filter((id) => timelines.some((t) => t.id === id));
      if (valid.length >= 2) return valid;
      return timelines.slice(0, Math.min(2, timelines.length)).map((t) => t.id);
    });
  }, [timelines]);

  const toggleTimeline = (id: string) => {
    setSelectedIds((prev) => {
      if (prev.includes(id)) return prev.filter((x) => x !== id);
      if (prev.length >= 6) return prev;
      return [...prev, id];
    });
  };

  const runCompare = async () => {
    if (selectedIds.length < 2) {
      setError('Select at least 2 timelines to compare.');
      return;
    }
    setError('');
    setBusy(true);
    try {
      const parsedTick = tickFilter.trim() !== '' ? parseInt(tickFilter, 10) : undefined;
      const res = await api.compareTimelines(selectedIds, Number.isNaN(parsedTick) ? undefined : parsedTick);
      setResult(res);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Comparison failed');
    } finally {
      setBusy(false);
    }
  };

  if (timelines.length < 2) {
    return (
      <div className="rounded-xl border border-dashed border-slate-300 dark:border-slate-700 p-10 text-center space-y-2">
        <GitCompare className="w-8 h-8 mx-auto text-cosmos-500" />
        <h3 className="text-base font-semibold">Branch at least one alternative timeline first</h3>
        <p className="text-sm text-slate-500 max-w-md mx-auto">
          Create a child timeline from the Timelines &amp; Simulation tab, evolve it independently, and return here to compare outcomes side-by-side.
        </p>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-semibold">Timeline Comparison Workspace</h3>
            <p className="text-xs text-slate-500">
              Select 2 to 6 timelines. The first selected timeline serves as the baseline for absolute and percentage differences.
            </p>
          </div>
          <div className="flex items-center gap-2">
            <input
              type="number"
              min={0}
              placeholder="Optional tick"
              value={tickFilter}
              onChange={(e) => setTickFilter(e.target.value)}
              className="w-32 rounded-lg border border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 px-3 py-1.5 text-xs font-mono"
            />
            <button
              type="button"
              disabled={busy || selectedIds.length < 2}
              onClick={runCompare}
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-cosmos-600 hover:bg-cosmos-700 text-white disabled:opacity-50"
            >
              <GitCompare className="w-4 h-4" />
              {busy ? 'Comparing…' : 'Compare Selected'}
            </button>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          {timelines.map((tl) => {
            const idx = selectedIds.indexOf(tl.id);
            const active = idx >= 0;
            return (
              <button
                key={tl.id}
                type="button"
                onClick={() => toggleTimeline(tl.id)}
                className={`px-3 py-1.5 rounded-lg text-xs font-medium border transition ${
                  active
                    ? 'border-cosmos-500 bg-cosmos-500/15 text-cosmos-700 dark:text-cosmos-200'
                    : 'border-slate-300 dark:border-slate-700 text-slate-600 dark:text-slate-300'
                }`}
              >
                {idx === 0 ? '[Base] ' : active ? `[#${idx + 1}] ` : ''}
                {tl.name} (t={tl.current_tick})
              </button>
            );
          })}
        </div>

        {error && (
          <div role="alert" className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-600 dark:text-rose-300">
            {error}
          </div>
        )}
      </div>

      {result && (
        <div className="space-y-6">
          <ComparisonCharts timelines={result.timelines} />

          {result.comparisons.map((cmp) => {
            const baseTL = result.timelines.find((t) => t.timeline_id === cmp.base_timeline_id);
            const targetTL = result.timelines.find((t) => t.timeline_id === cmp.target_timeline_id);
            return (
              <div
                key={`${cmp.base_timeline_id}-${cmp.target_timeline_id}`}
                className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 space-y-4"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h4 className="text-sm font-bold">
                    {baseTL?.name} vs {targetTL?.name}
                  </h4>
                  <span className="px-2.5 py-1 rounded-full text-xs font-mono bg-amber-500/15 text-amber-700 dark:text-amber-300">
                    {cmp.divergence_tick !== null
                      ? `First Divergence: Tick ${cmp.divergence_tick}`
                      : 'Identical across shared ticks'}
                  </span>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-xs text-left">
                    <thead>
                      <tr className="border-b border-slate-200 dark:border-slate-800 uppercase text-slate-500">
                        <th className="py-2 pr-3">Metric</th>
                        <th className="py-2 px-3 text-right">{baseTL?.name} (Base)</th>
                        <th className="py-2 px-3 text-right">{targetTL?.name} (Diff)</th>
                      </tr>
                    </thead>
                    <tbody>
                      {(
                        [
                          ['Population', cmp.population],
                          ['Food', cmp.food],
                          ['Energy', cmp.energy],
                          ['Materials', cmp.materials],
                          ['Avg Technology', cmp.avg_technology],
                          ['Avg Stability', cmp.avg_stability],
                          ['Current Tick', cmp.current_tick],
                          ['Executed Events', cmp.executed_events],
                        ] as Array<[string, MetricDiff]>
                      ).map(([label, diff]) => (
                        <tr key={label} className="border-b border-slate-100 dark:border-slate-800/60">
                          <td className="py-2 pr-3 font-medium">{label}</td>
                          <td className="py-2 px-3 text-right font-mono">{formatInt(diff.base)}</td>
                          <DiffCell diff={diff} />
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                <div>
                  <h5 className="text-xs font-semibold uppercase tracking-wider text-slate-500 mb-2">
                    Side-by-Side Faction Outcomes
                  </h5>
                  <div className="overflow-x-auto">
                    <table className="w-full text-xs text-left">
                      <thead>
                        <tr className="border-b border-slate-200 dark:border-slate-800 text-slate-500">
                          <th className="py-2 pr-3">Faction</th>
                          <th className="py-2 px-3 text-right">Population</th>
                          <th className="py-2 px-3 text-right">Food</th>
                          <th className="py-2 px-3 text-right">Energy</th>
                          <th className="py-2 px-3 text-right">Materials</th>
                          <th className="py-2 px-3 text-right">Tech</th>
                          <th className="py-2 px-3 text-right">Stability</th>
                        </tr>
                      </thead>
                      <tbody>
                        {cmp.factions.map((fc) => (
                          <tr key={fc.key} className="border-b border-slate-100 dark:border-slate-800/50">
                            <td className="py-2 pr-3 font-medium">{fc.name}</td>
                            <DiffCell diff={fc.population} />
                            <DiffCell diff={fc.food} />
                            <DiffCell diff={fc.energy} />
                            <DiffCell diff={fc.materials} />
                            <DiffCell diff={fc.technology} />
                            <DiffCell diff={fc.stability} />
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              </div>
            );
          })}

          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {result.timelines.map((tl) => (
              <div
                key={tl.timeline_id}
                className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 space-y-2"
              >
                <h4 className="text-sm font-semibold">
                  Executed Events — {tl.name} ({tl.executed_events.length})
                </h4>
                {tl.executed_events.length === 0 ? (
                  <p className="text-xs text-slate-500">No events executed up to tick {tl.compared_tick}.</p>
                ) : (
                  <ul className="space-y-1.5 text-xs">
                    {tl.executed_events.map((ex) => (
                      <li key={ex.id} className="flex items-center justify-between border-b border-slate-100 dark:border-slate-800/50 pb-1">
                        <span>{ex.event_name}</span>
                        <span className="font-mono text-cosmos-500">t={ex.tick}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
