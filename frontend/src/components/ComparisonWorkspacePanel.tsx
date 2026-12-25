import { useEffect, useState } from 'react';
import { GitCompare, Play, Split } from 'lucide-react';
import {
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { api } from '../api/client';
import type { ComparisonResult, MetricDelta, Timeline } from '../types/models';

interface ComparisonWorkspacePanelProps {
  timelines: Timeline[];
}

type ChartMetric = 'population' | 'food' | 'energy' | 'materials' | 'technology' | 'stability';

const CHART_COLORS = ['#0284c7', '#10b981', '#f59e0b', '#ec4899', '#8b5cf6', '#14b8a6', '#ef4444', '#6366f1'];

export function formatMetricDelta(d: MetricDelta, isBaseline: boolean): string {
  if (isBaseline) return 'Baseline';
  const sign = d.absolute_diff > 0 ? '+' : '';
  const absStr = `${sign}${d.absolute_diff.toLocaleString()}`;
  if (!d.percentage_defined || d.percentage_diff === null || !Number.isFinite(d.percentage_diff)) {
    return `${absStr} (N/A %)`;
  }
  const pctSign = d.percentage_diff > 0 ? '+' : '';
  return `${absStr} (${pctSign}${d.percentage_diff.toFixed(2)}%)`;
}

export function ComparisonWorkspacePanel({ timelines }: ComparisonWorkspacePanelProps) {
  const [selectedIds, setSelectedIds] = useState<string[]>(() =>
    timelines.slice(0, Math.min(3, timelines.length)).map((t) => t.id)
  );
  const [atTickInput, setAtTickInput] = useState<string>('');
  const [chartMetric, setChartMetric] = useState<ChartMetric>('population');
  const [result, setResult] = useState<ComparisonResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (selectedIds.length < 2 && timelines.length >= 2) {
      setSelectedIds(timelines.slice(0, Math.min(3, timelines.length)).map((t) => t.id));
    }
  }, [timelines, selectedIds.length]);

  const toggleTimeline = (id: string) => {
    setSelectedIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    );
  };

  const runComparison = async () => {
    if (selectedIds.length < 2) {
      setError('Select at least two timelines to compare.');
      return;
    }
    setError('');
    setLoading(true);
    try {
      const parsedTick = atTickInput.trim() !== '' ? Math.max(0, Math.trunc(Number(atTickInput))) : undefined;
      const cmp = await api.compareTimelines(selectedIds, parsedTick);
      setResult(cmp);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Comparison failed');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (timelines.length >= 2 && selectedIds.length >= 2 && !result) {
      void runComparison();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [timelines.length]);

  if (timelines.length < 2) {
    return (
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-8 text-center space-y-2">
        <GitCompare className="w-8 h-8 text-sky-500 mx-auto" />
        <h3 className="text-base font-semibold">Branch Another Timeline to Compare Outcomes</h3>
        <p className="text-sm text-slate-500 dark:text-slate-400 max-w-md mx-auto">
          This universe currently has only one timeline. Branch an alternative timeline from any historical tick to
          compare statistical trajectories, divergence points, and side-by-side faction states.
        </p>
      </div>
    );
  }

  const chartData =
    result?.series.map((pt) => {
      const row: Record<string, number> = { tick: pt.tick };
      const bucket = pt[chartMetric];
      Object.entries(bucket).forEach(([tid, val]) => {
        row[tid] = val;
      });
      return row;
    }) ?? [];

  return (
    <div className="space-y-6" data-testid="comparison-workspace">
      <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-base font-semibold flex items-center gap-2">
              <GitCompare className="w-4 h-4 text-sky-500" />
              Multi-Timeline Divergence &amp; Statistical Comparison
            </h3>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              First selected timeline acts as the baseline for absolute and percentage differences.
            </p>
          </div>

          <div className="flex items-center gap-2">
            <input
              type="number"
              min={0}
              placeholder="Latest tick"
              aria-label="Compare at specific tick"
              value={atTickInput}
              onChange={(e) => setAtTickInput(e.target.value)}
              className="w-32 px-2.5 py-1.5 rounded-lg text-xs border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800"
            />
            <button
              type="button"
              disabled={loading || selectedIds.length < 2}
              onClick={() => void runComparison()}
              data-testid="run-comparison-btn"
              className="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg text-xs font-semibold bg-sky-600 hover:bg-sky-500 text-white disabled:opacity-50"
            >
              <Play className="w-3.5 h-3.5" />
              {loading ? 'Comparing...' : 'Compare Timelines'}
            </button>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          {timelines.map((tl) => {
            const idx = selectedIds.indexOf(tl.id);
            const checked = idx >= 0;
            return (
              <label
                key={tl.id}
                className={`inline-flex items-center gap-2 px-3 py-1.5 rounded-lg text-xs font-medium border cursor-pointer transition-colors ${
                  checked
                    ? 'border-sky-500 bg-sky-50 text-sky-900 dark:bg-sky-950/60 dark:text-sky-200'
                    : 'border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800/60'
                }`}
              >
                <input
                  type="checkbox"
                  checked={checked}
                  onChange={() => toggleTimeline(tl.id)}
                />
                <span>{tl.name}</span>
                <span className="font-mono opacity-70">(Tick #{tl.current_tick})</span>
                {idx === 0 && (
                  <span className="px-1.5 py-0.5 rounded bg-sky-600 text-white text-[10px] font-bold">
                    BASELINE
                  </span>
                )}
              </label>
            );
          })}
        </div>

        {error && (
          <div className="p-3 rounded-lg text-xs bg-rose-50 text-rose-700 dark:bg-rose-950/60 dark:text-rose-300 border border-rose-200 dark:border-rose-800">
            {error}
          </div>
        )}
      </div>

      {result && (
        <>
          {/* Divergence Point Summary Cards */}
          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
            {result.timelines.map((entry, idx) => {
              const isBaseline = idx === 0;
              return (
                <div
                  key={entry.timeline_id}
                  data-testid={`comparison-card-${entry.timeline_id}`}
                  className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 shadow-sm space-y-3"
                >
                  <div className="flex items-center justify-between">
                    <div>
                      <div className="font-bold text-sm">{entry.timeline_name}</div>
                      <div className="text-xs text-slate-500">
                        Inspected Tick #{entry.inspected_tick} (Current #{entry.current_tick})
                      </div>
                    </div>
                    <span
                      className="w-3 h-3 rounded-full"
                      style={{ backgroundColor: CHART_COLORS[idx % CHART_COLORS.length] }}
                    />
                  </div>

                  {!isBaseline && (
                    <div className="p-2.5 rounded-lg bg-amber-50/80 dark:bg-amber-950/30 border border-amber-200 dark:border-amber-900 text-xs flex items-start gap-2">
                      <Split className="w-4 h-4 text-amber-600 dark:text-amber-400 shrink-0 mt-0.5" />
                      <div>
                        <div className="font-semibold text-amber-900 dark:text-amber-300">
                          Divergence Tick:{' '}
                          {entry.divergence_tick !== null ? `#${entry.divergence_tick}` : 'Initial'}
                        </div>
                        <div className="text-amber-800/90 dark:text-amber-300/80 text-[11px]">
                          {entry.divergence_reason}
                        </div>
                      </div>
                    </div>
                  )}

                  <dl className="grid grid-cols-2 gap-2 text-xs">
                    <DeltaCell label="Population" delta={entry.population} isBaseline={isBaseline} />
                    <DeltaCell label="Food" delta={entry.food} isBaseline={isBaseline} />
                    <DeltaCell label="Energy" delta={entry.energy} isBaseline={isBaseline} />
                    <DeltaCell label="Materials" delta={entry.materials} isBaseline={isBaseline} />
                    <DeltaCell label="Avg Tech" delta={entry.technology} isBaseline={isBaseline} />
                    <DeltaCell label="Avg Stability" delta={entry.stability} isBaseline={isBaseline} />
                    <DeltaCell label="Executed Events" delta={entry.executed_events} isBaseline={isBaseline} />
                    <DeltaCell label="Current Tick" delta={entry.current_tick_delta} isBaseline={isBaseline} />
                  </dl>
                </div>
              );
            })}
          </div>

          {/* Historical Overlaid Comparison Chart */}
          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold">Historical Trajectory Overlay</h4>
              <div className="flex flex-wrap gap-1">
                {(['population', 'food', 'energy', 'materials', 'technology', 'stability'] as ChartMetric[]).map(
                  (m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setChartMetric(m)}
                      className={`px-2.5 py-1 rounded-md text-xs font-medium capitalize ${
                        chartMetric === m
                          ? 'bg-sky-600 text-white'
                          : 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300'
                      }`}
                    >
                      {m}
                    </button>
                  )
                )}
              </div>
            </div>

            <div className="h-72 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={chartData}>
                  <CartesianGrid strokeDasharray="3 3" opacity={0.2} />
                  <XAxis dataKey="tick" tick={{ fontSize: 11 }} />
                  <YAxis tick={{ fontSize: 11 }} />
                  <Tooltip />
                  <Legend wrapperStyle={{ fontSize: 11 }} />
                  {result.timelines.map((tl, idx) => (
                    <Line
                      key={tl.timeline_id}
                      type="monotone"
                      dataKey={tl.timeline_id}
                      name={tl.timeline_name}
                      stroke={CHART_COLORS[idx % CHART_COLORS.length]}
                      strokeWidth={2.2}
                      dot={false}
                    />
                  ))}
                </LineChart>
              </ResponsiveContainer>
            </div>
          </div>

          {/* Side-by-Side Entity (Faction) State Matrix */}
          <div className="rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-5 shadow-sm overflow-x-auto">
            <h4 className="text-sm font-semibold mb-3">Side-by-Side Faction State Comparison</h4>
            <table className="w-full text-xs text-left">
              <thead className="uppercase text-slate-500 border-b border-slate-200 dark:border-slate-800">
                <tr>
                  <th className="py-2 pr-4">Civilization</th>
                  <th className="py-2 pr-4">Metric</th>
                  {result.timelines.map((tl) => (
                    <th key={tl.timeline_id} className="py-2 pr-4">
                      {tl.timeline_name} (#{tl.inspected_tick})
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200 dark:divide-slate-800">
                {result.faction_comparisons.map((fc) =>
                  (['population', 'food', 'energy', 'materials', 'technology', 'stability'] as const).map(
                    (metricKey, mIdx) => (
                      <tr key={`${fc.faction_id}-${metricKey}`}>
                        <td className="py-2 pr-4 font-semibold">
                          {mIdx === 0 ? `${fc.faction_name} (${fc.faction_id})` : ''}
                        </td>
                        <td className="py-2 pr-4 capitalize text-slate-500">{metricKey}</td>
                        {fc.per_timeline.map((pt, tIdx) => {
                          const d = pt[metricKey];
                          return (
                            <td key={pt.timeline_id} className="py-2 pr-4 font-mono">
                              <span className="font-semibold">{d.value.toLocaleString()}</span>{' '}
                              {tIdx > 0 && (
                                <span
                                  className={`text-[11px] ${
                                    d.absolute_diff > 0
                                      ? 'text-emerald-600 dark:text-emerald-400'
                                      : d.absolute_diff < 0
                                      ? 'text-rose-600 dark:text-rose-400'
                                      : 'text-slate-400'
                                  }`}
                                >
                                  {formatMetricDelta(d, false)}
                                </span>
                              )}
                            </td>
                          );
                        })}
                      </tr>
                    )
                  )
                )}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  );
}

function DeltaCell({
  label,
  delta,
  isBaseline,
}: {
  label: string;
  delta: MetricDelta;
  isBaseline: boolean;
}) {
  return (
    <div className="p-2 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200/70 dark:border-slate-800">
      <dt className="text-[10px] text-slate-500">{label}</dt>
      <dd className="font-mono font-bold text-xs mt-0.5">{delta.value.toLocaleString()}</dd>
      <dd
        className={`text-[10px] font-mono ${
          isBaseline
            ? 'text-slate-400'
            : delta.absolute_diff > 0
            ? 'text-emerald-600 dark:text-emerald-400'
            : delta.absolute_diff < 0
            ? 'text-rose-600 dark:text-rose-400'
            : 'text-slate-400'
        }`}
      >
        {formatMetricDelta(delta, isBaseline)}
      </dd>
    </div>
  );
}
